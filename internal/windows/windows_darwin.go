package windows

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"howett.net/plist"
)

// Label is the name the drive's volume gets; FAT32 allows 11 characters.
const Label = "WININSTALL"

// Inspect mounts the ISO read-only and says whether it is a Windows installer: one that boots on UEFI
// (efi/boot/bootx64.efi) and carries an install image (sources/install.wim or install.esd).
func Inspect(ctx context.Context, iso string) (*Image, error) {
	root, detach, err := mountISO(ctx, iso)
	if err != nil {
		return nil, err
	}
	defer detach()
	return inspect(root)
}

func inspect(root string) (*Image, error) {
	if find(root, "efi/boot/bootx64.efi") == "" {
		return nil, ErrNotWindows
	}
	wim := find(root, "sources/install.wim")
	if wim == "" {
		wim = find(root, "sources/install.esd")
	}
	if wim == "" {
		return nil, ErrNotWindows
	}
	im := &Image{WIM: wim}
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.Type().IsRegular() {
			fi, err := d.Info()
			if err != nil {
				return err
			}
			rel, _ := filepath.Rel(root, p)
			if fi.Size() > maxFile {
				if rel != wim || strings.HasSuffix(strings.ToLower(wim), ".esd") {
					return ErrTooLarge // only a .wim can be split; an .esd is compressed as one solid block
				}
				im.Split = true
			}
			im.Files++
			im.Size += fi.Size()
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return im, nil
}

// find returns the path below root that matches rel ignoring case (ISO and FAT32 names differ in case), or "".
func find(root, rel string) string {
	dir, out := root, ""
	for _, part := range strings.Split(rel, "/") {
		entries, err := os.ReadDir(dir)
		if err != nil {
			return ""
		}
		found := ""
		for _, e := range entries {
			if strings.EqualFold(e.Name(), part) {
				found = e.Name()
				break
			}
		}
		if found == "" {
			return ""
		}
		dir = filepath.Join(dir, found)
		out = filepath.Join(out, found)
	}
	return out
}

// Write erases the drive (the whole disk, such as disk4) as FAT32 and copies the installer onto it, splitting the
// install image when it is too large, then reads everything back to check it. The drive is left mounted.
func Write(ctx context.Context, iso string, im *Image, wholeDisk, wimlib string, progress Progress) (volume string, err error) {
	if progress == nil {
		progress = func(string, int64, int64) {}
	}
	if im.Split {
		if fi, err := os.Stat(wimlib); err != nil || fi.IsDir() {
			return "", ErrNoWimlib
		}
	}
	root, detach, err := mountISO(ctx, iso)
	if err != nil {
		return "", err
	}
	defer detach()

	progress("format", 0, 1)
	if out, err := run(ctx, 2*time.Minute, "/usr/sbin/diskutil", "eraseDisk", "FAT32", Label, "MBR", "/dev/"+wholeDisk); err != nil {
		return "", fmt.Errorf("erase: %w: %s", err, out)
	}
	part := wholeDisk + "s1"
	volume, err = mountPoint(ctx, part)
	if err != nil {
		return "", err
	}
	progress("format", 1, 1)

	// copy every file but the install image when it must be split
	var copied int64
	total := im.Size
	err = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, p)
		dst := filepath.Join(volume, rel)
		switch {
		case d.IsDir():
			return os.MkdirAll(dst, 0o755)
		case !d.Type().IsRegular() || (im.Split && rel == im.WIM):
			return nil
		}
		return copyFile(ctx, p, dst, func(n int64) {
			copied += n
			progress("copy", copied, total)
		})
	})
	if err != nil {
		return volume, err
	}
	if im.Split {
		swm := filepath.Join(volume, strings.TrimSuffix(im.WIM, filepath.Ext(im.WIM))+".swm")
		if err := split(ctx, wimlib, filepath.Join(root, im.WIM), swm, func(n int64) { progress("copy", copied+n, total) }); err != nil {
			return volume, err
		}
	}

	// unmount and mount again, so what is checked is read from the drive and not from memory
	if _, err := run(ctx, time.Minute, "/usr/sbin/diskutil", "unmount", part); err != nil {
		return volume, fmt.Errorf("unmount: %w", err)
	}
	if _, err := run(ctx, time.Minute, "/usr/sbin/diskutil", "mount", part); err != nil {
		return volume, fmt.Errorf("mount: %w", err)
	}
	if volume, err = mountPoint(ctx, part); err != nil {
		return "", err
	}
	if err := verify(ctx, root, volume, im, wimlib, progress); err != nil {
		return volume, err
	}
	return volume, nil
}

// verify compares every copied file with the ISO byte for byte and, for a split image, has wimlib check every
// resource in the parts against its SHA-1.
func verify(ctx context.Context, root, volume string, im *Image, wimlib string, progress Progress) error {
	var done int64
	total := im.Size
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, p)
		if !d.Type().IsRegular() || (im.Split && rel == im.WIM) {
			return nil
		}
		return same(ctx, p, filepath.Join(volume, rel), func(n int64) {
			done += n
			progress("verify", done, total)
		})
	})
	if err != nil {
		return err
	}
	if im.Split {
		swm := filepath.Join(volume, strings.TrimSuffix(im.WIM, filepath.Ext(im.WIM))+".swm")
		glob := strings.TrimSuffix(swm, ".swm") + "*.swm"
		if out, err := run(ctx, 2*time.Hour, wimlib, "verify", swm, "--ref="+glob); err != nil {
			return fmt.Errorf("%w: %s", ErrVerify, out)
		}
	}
	progress("verify", total, total)
	return nil
}

// split writes the install image as parts of partMiB each, reporting bytes written as the parts grow.
func split(ctx context.Context, wimlib, wim, swm string, written func(int64)) error {
	prefix := strings.TrimSuffix(filepath.Base(swm), ".swm")
	stop := watch(ctx, filepath.Dir(swm), prefix, written)
	defer stop()
	if out, err := run(ctx, 2*time.Hour, wimlib, "split", wim, swm, fmt.Sprint(partMiB)); err != nil {
		return fmt.Errorf("split: %w: %s", err, out)
	}
	return nil
}

// watch reports, twice a second, the total size of the files in dir whose name starts with prefix.
func watch(ctx context.Context, dir, prefix string, report func(int64)) (stop func()) {
	done := make(chan struct{})
	go func() {
		t := time.NewTicker(500 * time.Millisecond)
		defer t.Stop()
		for {
			select {
			case <-done:
				return
			case <-ctx.Done():
				return
			case <-t.C:
				var n int64
				entries, _ := os.ReadDir(dir)
				for _, e := range entries {
					if strings.HasPrefix(strings.ToLower(e.Name()), strings.ToLower(prefix)) {
						if fi, err := e.Info(); err == nil {
							n += fi.Size()
						}
					}
				}
				report(n)
			}
		}
	}()
	return func() { close(done) }
}

func copyFile(ctx context.Context, src, dst string, wrote func(int64)) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	buf := make([]byte, 4<<20)
	for {
		if err := ctx.Err(); err != nil {
			out.Close()
			return err
		}
		n, rerr := in.Read(buf)
		if n > 0 {
			if _, err := out.Write(buf[:n]); err != nil {
				out.Close()
				return err
			}
			wrote(int64(n))
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			out.Close()
			return rerr
		}
	}
	if err := out.Sync(); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

// same compares two files byte for byte.
func same(ctx context.Context, a, b string, read func(int64)) error {
	fa, err := os.Open(a)
	if err != nil {
		return err
	}
	defer fa.Close()
	fb, err := os.Open(b)
	if err != nil {
		return fmt.Errorf("%w: %s missing", ErrVerify, filepath.Base(b))
	}
	defer fb.Close()
	ba, bb := make([]byte, 4<<20), make([]byte, 4<<20)
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		na, ea := io.ReadFull(fa, ba)
		nb, eb := io.ReadFull(fb, bb)
		if na != nb || !bytes.Equal(ba[:na], bb[:nb]) {
			return fmt.Errorf("%w: %s differs", ErrVerify, filepath.Base(b))
		}
		read(int64(na))
		if ea == io.EOF || ea == io.ErrUnexpectedEOF {
			if eb == io.EOF || eb == io.ErrUnexpectedEOF {
				return nil
			}
			return fmt.Errorf("%w: %s is longer", ErrVerify, filepath.Base(b))
		}
		if ea != nil {
			return ea
		}
		if eb != nil {
			return eb
		}
	}
}

// mountISO attaches the ISO read-only without showing it in Finder and returns where it is mounted.
func mountISO(ctx context.Context, iso string) (string, func(), error) {
	dir, err := os.MkdirTemp("", "yuz-iso-")
	if err != nil {
		return "", nil, err
	}
	c, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	out, err := exec.CommandContext(c, "/usr/bin/hdiutil", "attach", "-readonly", "-nobrowse", "-noverify", "-noautofsck",
		"-plist", "-mountroot", dir, iso).Output()
	if err != nil {
		os.Remove(dir)
		return "", nil, fmt.Errorf("mount iso: %w", err)
	}
	var res struct {
		SystemEntities []struct {
			DevEntry   string `plist:"dev-entry"`
			MountPoint string `plist:"mount-point"`
		} `plist:"system-entities"`
	}
	if _, err := plist.Unmarshal(out, &res); err != nil {
		return "", nil, err
	}
	root, dev := "", ""
	for _, e := range res.SystemEntities {
		if e.MountPoint != "" && root == "" {
			root = e.MountPoint
		}
		if dev == "" || len(e.DevEntry) < len(dev) {
			dev = e.DevEntry // the whole image, such as /dev/disk9
		}
	}
	detach := func() {
		c, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		_ = exec.CommandContext(c, "/usr/bin/hdiutil", "detach", "-force", dev).Run()
		os.RemoveAll(dir)
	}
	if root == "" {
		detach()
		return "", nil, ErrNotWindows // nothing mountable: not a Windows ISO
	}
	return root, detach, nil
}

func mountPoint(ctx context.Context, part string) (string, error) {
	out, err := run(ctx, 15*time.Second, "/usr/sbin/diskutil", "info", "-plist", part)
	if err != nil {
		return "", err
	}
	var i struct{ MountPoint string }
	if _, err := plist.Unmarshal([]byte(out), &i); err != nil {
		return "", err
	}
	if i.MountPoint == "" {
		return "", errors.New("the new volume was not mounted")
	}
	return i.MountPoint, nil
}

func run(ctx context.Context, limit time.Duration, name string, args ...string) (string, error) {
	c, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	out, err := exec.CommandContext(c, name, args...).CombinedOutput()
	if err != nil && ctx.Err() != nil {
		return string(out), ctx.Err()
	}
	return strings.TrimSpace(string(out)), err
}
