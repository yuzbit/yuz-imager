// Package windows makes a Windows installer USB drive from Microsoft's ISO. That ISO does not boot when written
// to a drive byte for byte, so the drive is erased as FAT32, which every UEFI computer can start from, and the
// ISO's files are copied onto it. install.wim is usually larger than FAT32 allows for one file (4 GiB); it is
// split into .swm parts with wimlib, which Windows Setup reads as one image.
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
	"path"
	"path/filepath"
	"strings"
	"time"
)

// Image is a Windows installer ISO.
type Image struct {
	Files int    // files copied to the drive
	Size  int64  // bytes the files take, install.wim included
	WIM   string // the install image's path inside the ISO, such as sources/install.wim
	Split bool   // whether the install image must be split to fit FAT32
}

// Progress reports one phase: format, copy, split, verify.
type Progress func(phase string, done, total int64)

var (
	// ErrNotWindows means the ISO is not a Windows installer.
	ErrNotWindows = errors.New("not_windows")
	// ErrTooLarge means a file is larger than FAT32 allows and can't be split (an install.esd over 4 GiB).
	ErrTooLarge = errors.New("too_large")
	// ErrNoWimlib means the bundled wimlib-imagex is missing.
	ErrNoWimlib = errors.New("no_wimlib")
	// ErrVerify means what was read back from the drive differs from the ISO.
	ErrVerify = errors.New("verify")
)

// maxFile is the largest file FAT32 holds; tests built with imagetest may lower it to split a small image.
var maxFile int64 = 1<<32 - 1

// partMiB is the size of each part of a split install image, well below the FAT32 limit.
var partMiB int64 = 3800

// Inspect and Write are in windows_darwin.go and windows_windows.go; what they share is here.

// Label is the name the drive's volume gets; FAT32 allows 11 characters.
const Label = "WININSTALL"

// inspectFS says whether the file tree is a Windows installer: one that boots on UEFI (efi/boot/bootx64.efi) and
// carries an install image (sources/install.wim or install.esd). Paths in the result use forward slashes.
func inspectFS(fsys fs.FS) (*Image, error) {
	if find(fsys, "efi/boot/bootx64.efi") == "" {
		return nil, ErrNotWindows
	}
	wim := find(fsys, "sources/install.wim")
	if wim == "" {
		wim = find(fsys, "sources/install.esd")
	}
	if wim == "" {
		return nil, ErrNotWindows
	}
	im := &Image{WIM: wim}
	err := fs.WalkDir(fsys, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.Type().IsRegular() {
			fi, err := d.Info()
			if err != nil {
				return err
			}
			if fi.Size() > maxFile {
				if p != wim || strings.HasSuffix(strings.ToLower(wim), ".esd") {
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

// find returns the path that matches rel ignoring case (ISO and FAT32 names differ in case), or "".
func find(fsys fs.FS, rel string) string {
	dir := "."
	for _, part := range strings.Split(rel, "/") {
		entries, err := fs.ReadDir(fsys, dir)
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
		dir = path.Join(dir, found)
	}
	return dir
}

// isWIM says whether rel, a path below the ISO's root as filepath gives it, is the install image.
func isWIM(im *Image, rel string) bool { return filepath.ToSlash(rel) == im.WIM }

// swmPath is where the first part of the split install image goes on the volume.
func swmPath(volume string, im *Image) string {
	return filepath.Join(volume, filepath.FromSlash(strings.TrimSuffix(im.WIM, path.Ext(im.WIM))+".swm"))
}

// copyTree copies every file of the mounted ISO at root to volume, splitting the install image when it must be.
func copyTree(ctx context.Context, root, volume string, im *Image, wimlib string, progress Progress) error {
	var copied int64
	total := im.Size
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, p)
		dst := filepath.Join(volume, rel)
		switch {
		case d.IsDir():
			return os.MkdirAll(dst, 0o755)
		case !d.Type().IsRegular() || (im.Split && isWIM(im, rel)):
			return nil
		}
		return copyFile(ctx, p, dst, func(n int64) {
			copied += n
			progress("copy", copied, total)
		})
	})
	if err != nil {
		return err
	}
	if im.Split {
		return split(ctx, wimlib, filepath.Join(root, filepath.FromSlash(im.WIM)), swmPath(volume, im), func(n int64) { progress("copy", copied+n, total) })
	}
	return nil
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
		if !d.Type().IsRegular() || (im.Split && isWIM(im, rel)) {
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
		swm := swmPath(volume, im)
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

func run(ctx context.Context, limit time.Duration, name string, args ...string) (string, error) {
	c, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	cmd := exec.CommandContext(c, name, args...)
	hideWindow(cmd)
	out, err := cmd.CombinedOutput()
	if err != nil && ctx.Err() != nil {
		return string(out), ctx.Err()
	}
	return strings.TrimSpace(string(out)), err
}
