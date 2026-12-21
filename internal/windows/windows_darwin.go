package windows

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"time"

	"howett.net/plist"
)

// Inspect mounts the ISO read-only and says whether it is a Windows installer.
func Inspect(ctx context.Context, iso string) (*Image, error) {
	root, detach, err := mountISO(ctx, iso)
	if err != nil {
		return nil, err
	}
	defer detach()
	return inspectFS(os.DirFS(root))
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

	if err := copyTree(ctx, root, volume, im, wimlib, progress); err != nil {
		return volume, err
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

func hideWindow(*exec.Cmd) {}
