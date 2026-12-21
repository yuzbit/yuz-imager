// Package windows makes a Windows installer USB drive from Microsoft's ISO. That ISO does not boot when written
// to a drive byte for byte, so the drive is erased as FAT32, which every UEFI computer can start from, and the
// ISO's files are copied onto it. install.wim is usually larger than FAT32 allows for one file (4 GiB); it is
// split into .swm parts with wimlib, which Windows Setup reads as one image.
package windows

import "errors"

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
