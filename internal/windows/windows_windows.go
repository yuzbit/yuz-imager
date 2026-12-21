package windows

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"yuzimager/internal/disk"
	"yuzimager/internal/fat32"
	"yuzimager/internal/flash"
	"yuzimager/internal/udf"
)

// Inspect reads the ISO's UDF file system directly, without mounting it (which may need administrator rights), and
// says whether it is a Windows installer.
func Inspect(ctx context.Context, iso string) (*Image, error) {
	f, err := os.Open(iso)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	u, err := udf.Open(f)
	if err != nil {
		return nil, ErrNotWindows
	}
	return inspectFS(u)
}

// Write erases the drive (wholeDisk is its ID, such as PhysicalDrive3) as one FAT32 partition and copies the
// installer onto it, splitting the install image when it is too large, then reads everything back to check it.
// It needs administrator rights: the app runs it in its elevated helper.
func Write(ctx context.Context, iso string, im *Image, wholeDisk, wimlib string, progress Progress) (volume string, err error) {
	if progress == nil {
		progress = func(string, int64, int64) {}
	}
	if im.Split {
		if fi, err := os.Stat(wimlib); err != nil || fi.IsDir() {
			return "", ErrNoWimlib
		}
	}
	num, err := strconv.ParseUint(strings.TrimPrefix(wholeDisk, "PhysicalDrive"), 10, 32)
	if err != nil || !strings.HasPrefix(wholeDisk, "PhysicalDrive") {
		return "", fmt.Errorf("not a physical drive: %s", wholeDisk)
	}
	n := uint32(num)
	root, detach, err := mountISO(ctx, iso)
	if err != nil {
		return "", err
	}
	defer detach()

	progress("format", 0, 1)
	vol, err := format(ctx, n)
	if err != nil {
		return "", fmt.Errorf("format: %w", err)
	}
	if volume, err = mountPath(ctx, vol); err != nil {
		return "", err
	}
	progress("format", 1, 1)

	if err := copyTree(ctx, root, volume, im, wimlib, progress); err != nil {
		return volume, err
	}
	// dismount, so what is checked is read from the drive and not from memory; Windows mounts it again on first use
	if err := disk.Dismount(ctx, n); err != nil {
		return volume, fmt.Errorf("dismount: %w", err)
	}
	if err := verify(ctx, root, volume, im, wimlib, progress); err != nil {
		return volume, err
	}
	return volume, nil
}

const (
	ioctlDiskCreateDisk       = 0x7C058
	ioctlDiskSetDriveLayoutEx = 0x7C054
	partitionFAT32LBA         = 0x0C
	partitionStart            = 1 << 20 // aligned for flash memory, as Windows and Rufus place it
	maxMBRSectors             = 0xFFFFFFFF
	layoutHeader, layoutEntry = 48, 144 // sizes of DRIVE_LAYOUT_INFORMATION_EX's header and PARTITION_INFORMATION_EX
)

// format writes a new MBR partition table with one FAT32 partition over the whole drive and returns the new
// volume's name once Windows has mounted it. Windows' own format refuses FAT32 over 32 GB, so the file system is
// written here (see package fat32), before the partition is created, so that Windows finds it complete.
func format(ctx context.Context, n uint32) (string, error) {
	dev, err := flash.Open(ctx, fmt.Sprintf(`\\.\PhysicalDrive%d`, n))
	if err != nil {
		return "", err
	}
	raw := dev.(*flash.Raw)
	defer raw.Close()
	ss, size := raw.SectorSize(), raw.Size()
	if size < 2*partitionStart+64<<20 {
		return "", errors.New("drive too small")
	}
	// clear old partition tables, including a GPT's backup at the end that firmware could still find
	z := make([]byte, partitionStart)
	if err := raw.WriteNow(z, 0); err != nil {
		return "", err
	}
	if err := raw.WriteNow(z, (size-partitionStart)/ss*ss); err != nil {
		return "", err
	}
	var sig [4]byte
	rand.Read(sig[:])
	create := make([]byte, 24) // CREATE_DISK: PARTITION_STYLE_MBR and its signature
	copy(create[4:], sig[:])
	if _, err := disk.Ioctl(raw.Handle(), ioctlDiskCreateDisk, create, nil); err != nil {
		return "", fmt.Errorf("create disk: %w", err)
	}
	length := (size - partitionStart) &^ (partitionStart - 1)
	if max := (maxMBRSectors*ss - partitionStart) &^ (partitionStart - 1); length > max {
		length = max // MBR counts sectors in 32 bits: 2 TiB with 512-byte sectors
	}
	var id [4]byte
	rand.Read(id[:])
	if _, err := fat32.Format(&at{raw, partitionStart}, length, int(ss), uint32(partitionStart/ss), Label, binary.LittleEndian.Uint32(id[:])); err != nil {
		return "", err
	}
	layout := make([]byte, layoutHeader+4*layoutEntry)
	le := binary.LittleEndian
	le.PutUint32(layout[0:], 0) // PARTITION_STYLE_MBR
	le.PutUint32(layout[4:], 4) // an MBR always has four entries
	copy(layout[8:], sig[:])
	for i := 0; i < 4; i++ {
		e := layout[layoutHeader+i*layoutEntry:]
		le.PutUint32(e[24:], uint32(i+1))
		e[28] = 1 // RewritePartition
	}
	e := layout[layoutHeader:]
	le.PutUint64(e[8:], partitionStart)
	le.PutUint64(e[16:], uint64(length))
	e[32] = partitionFAT32LBA
	e[33] = 1 // active, for firmware that only looks at active partitions
	e[34] = 1 // recognized
	le.PutUint32(e[36:], uint32(partitionStart/ss))
	if _, err := disk.Ioctl(raw.Handle(), ioctlDiskSetDriveLayoutEx, layout, nil); err != nil {
		return "", fmt.Errorf("set layout: %w", err)
	}
	if err := raw.Sync(); err != nil {
		return "", err
	}
	raw.Close() // unlocks the drive; Windows now finds the partition and mounts it
	return waitVolume(ctx, func() string {
		for _, v := range disk.Volumes(n) {
			if fsName(v) == "FAT32" {
				return v
			}
		}
		return ""
	})
}

// at writes to the drive from a partition's start.
type at struct {
	r   *flash.Raw
	off int64
}

func (a *at) WriteAt(p []byte, off int64) (int, error) {
	if err := a.r.WriteNow(p, a.off+off); err != nil {
		return 0, err
	}
	return len(p), nil
}

var _ io.WriterAt = (*at)(nil)

func fsName(vol string) string {
	root, _ := windows.UTF16PtrFromString(vol + `\`)
	name := make([]uint16, 32)
	if err := windows.GetVolumeInformation(root, nil, 0, nil, nil, nil, &name[0], uint32(len(name))); err != nil {
		return ""
	}
	return windows.UTF16ToString(name)
}

// waitVolume waits up to 30 seconds for find to name a volume.
func waitVolume(ctx context.Context, find func() string) (string, error) {
	deadline := time.Now().Add(30 * time.Second)
	for {
		if v := find(); v != "" {
			return v, nil
		}
		if time.Now().After(deadline) {
			return "", errors.New("the new volume did not appear")
		}
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(300 * time.Millisecond):
		}
	}
}

// mountPath returns the volume's drive letter, such as F:\, giving it one if Windows hasn't: wimlib and the file
// copy want an ordinary path.
func mountPath(ctx context.Context, vol string) (string, error) {
	deadline := time.Now().Add(5 * time.Second)
	for {
		for _, p := range disk.MountPaths(vol) {
			if len(p) == 3 && p[1] == ':' {
				return p, nil
			}
		}
		if time.Now().After(deadline) {
			break
		}
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(300 * time.Millisecond):
		}
	}
	used, err := windows.GetLogicalDrives()
	if err != nil {
		return "", err
	}
	target, _ := windows.UTF16PtrFromString(vol + `\`)
	for l := 'Z'; l >= 'D'; l-- {
		if used&(1<<(l-'A')) != 0 {
			continue
		}
		p := string(l) + `:\`
		mp, _ := windows.UTF16PtrFromString(p)
		if err := windows.SetVolumeMountPoint(mp, target); err == nil {
			return p, nil
		}
	}
	return "", errors.New("no free drive letter")
}

var (
	virtdisk                   = windows.NewLazySystemDLL("virtdisk.dll")
	procOpenVirtualDisk        = virtdisk.NewProc("OpenVirtualDisk")
	procAttachVirtualDisk      = virtdisk.NewProc("AttachVirtualDisk")
	procDetachVirtualDisk      = virtdisk.NewProc("DetachVirtualDisk")
	procGetVirtualDiskPhysPath = virtdisk.NewProc("GetVirtualDiskPhysicalPath")

	vendorMicrosoft = windows.GUID{Data1: 0xEC984AEC, Data2: 0xA0F9, Data3: 0x47E9, Data4: [8]byte{0x90, 0x1F, 0x71, 0x41, 0x5A, 0x66, 0x34, 0x5B}}
)

// mountISO attaches the ISO read-only, as Explorer's Mount does, and returns its drive's root, such as E:\.
func mountISO(ctx context.Context, iso string) (string, func(), error) {
	const (
		deviceISO       = 1
		accessRead      = 0x000D0000
		attachReadOnly  = 0x1
		fileDeviceCDROM = 2
	)
	typ := struct {
		device uint32
		vendor windows.GUID
	}{deviceISO, vendorMicrosoft}
	p, err := windows.UTF16PtrFromString(iso)
	if err != nil {
		return "", nil, err
	}
	var h windows.Handle
	if r, _, _ := procOpenVirtualDisk.Call(uintptr(unsafe.Pointer(&typ)), uintptr(unsafe.Pointer(p)), accessRead, 0, 0, uintptr(unsafe.Pointer(&h))); r != 0 {
		return "", nil, fmt.Errorf("open iso: %w", syscall.Errno(r))
	}
	params := [2]uint32{1, 0} // ATTACH_VIRTUAL_DISK_PARAMETERS, version 1
	if r, _, _ := procAttachVirtualDisk.Call(uintptr(h), 0, attachReadOnly, 0, uintptr(unsafe.Pointer(&params[0])), 0); r != 0 {
		windows.CloseHandle(h)
		return "", nil, fmt.Errorf("mount iso: %w", syscall.Errno(r))
	}
	detach := func() {
		procDetachVirtualDisk.Call(uintptr(h), 0, 0)
		windows.CloseHandle(h)
	}
	buf := make([]uint16, 260)
	size := uint32(len(buf) * 2)
	if r, _, _ := procGetVirtualDiskPhysPath.Call(uintptr(h), uintptr(unsafe.Pointer(&size)), uintptr(unsafe.Pointer(&buf[0]))); r != 0 {
		detach()
		return "", nil, fmt.Errorf("iso path: %w", syscall.Errno(r))
	}
	phys := windows.UTF16ToString(buf) // \\.\CDROM1
	cd, err := strconv.ParseUint(strings.TrimPrefix(strings.ToUpper(phys), `\\.\CDROM`), 10, 32)
	if err != nil {
		detach()
		return "", nil, fmt.Errorf("iso path %q", phys)
	}
	vol, err := waitVolume(ctx, func() string {
		for _, v := range disk.AllVolumes() {
			h, err := disk.OpenPath(v, 0, 0)
			if err != nil {
				continue
			}
			t, num, err := disk.DeviceNumber(h)
			windows.CloseHandle(h)
			if err == nil && t == fileDeviceCDROM && num == uint32(cd) {
				return v
			}
		}
		return ""
	})
	if err != nil {
		detach()
		return "", nil, err
	}
	root, err := mountPath(ctx, vol)
	if err != nil {
		detach()
		return "", nil, err
	}
	return root, detach, nil
}

func hideWindow(cmd *exec.Cmd) {
	const createNoWindow = 0x08000000
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
}
