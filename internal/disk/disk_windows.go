package disk

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Drives are read with storage IOCTLs on \\.\PhysicalDriveN. Opening a drive with no access rights is enough to
// ask what it is, so listing works without administrator rights; only writing (in the elevated helper) needs them.

const (
	ioctlStorageQueryProperty       = 0x2D1400
	ioctlStorageGetDeviceNumber     = 0x2D1080
	ioctlDiskGetDriveGeometryEx     = 0x700A0
	ioctlVolumeGetVolumeDiskExtents = 0x560000
	fsctlLockVolume                 = 0x90018
	fsctlDismountVolume             = 0x90020

	busUSB               = 7
	busSD                = 0x0C
	busMMC               = 0x0D
	busFileBackedVirtual = 0x0F // an attached VHD, offered only in imagetest builds
)

// allowImages lets attached VHDs be listed, for tests; it is only true in builds with the imagetest tag.
var allowImages = false

// maxDisks is how many PhysicalDrive numbers are tried. Windows reuses the lowest free number, so gaps are rare.
const maxDisks = 64

// List returns the drives that can be written to, smallest first. avoid holds paths (the source image) whose disk
// must not be offered. The disk Windows runs from is never offered; if it can't be found, nothing is.
func List(ctx context.Context, avoid ...string) ([]Drive, error) {
	sys, err := windows.GetSystemWindowsDirectory()
	if err != nil {
		return nil, err
	}
	protected, err := disksOf(sys)
	if err != nil || len(protected) == 0 {
		return nil, fmt.Errorf("find the system disk: %v", err)
	}
	for _, p := range avoid {
		if p == "" {
			continue
		}
		if ds, err := disksOf(p); err == nil {
			for n := range ds {
				protected[n] = true
			}
		}
	}
	var out []Drive
	for n := uint32(0); n < maxDisks; n++ {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if d, ok := probe(n); ok && !protected[n] {
			out = append(out, d)
		}
	}
	sort.Slice(out, func(a, b int) bool { return out[a].Size < out[b].Size })
	return out, nil
}

// probe reads what disk n is and whether it may be offered.
func probe(n uint32) (Drive, bool) {
	h, err := OpenDisk(n, 0)
	if err != nil {
		return Drive{}, false
	}
	defer windows.CloseHandle(h)
	desc, err := deviceDescriptor(h)
	if err != nil {
		return Drive{}, false
	}
	var bus string
	switch desc.bus {
	case busUSB:
		bus = "USB"
	case busSD, busMMC:
		bus = "SD"
	case busFileBackedVirtual:
		if !allowImages {
			return Drive{}, false
		}
		bus = "Image"
	default:
		return Drive{}, false
	}
	g, err := Geometry(h)
	if err != nil || g.Size <= 0 { // a card reader with no card
		return Drive{}, false
	}
	name := strings.TrimSpace(strings.TrimSpace(desc.vendor) + " " + strings.TrimSpace(desc.product))
	if name == "" {
		name = fmt.Sprintf("Disk %d", n)
	}
	id := "PhysicalDrive" + strconv.Itoa(int(n))
	return Drive{ID: id, Device: `\\.\` + id, Name: name, Size: g.Size, Bus: bus}, true
}

// Number is the disk number of a drive listed here.
func Number(d Drive) (uint32, error) {
	n, err := strconv.ParseUint(strings.TrimPrefix(d.ID, "PhysicalDrive"), 10, 32)
	if err != nil || !strings.HasPrefix(d.ID, "PhysicalDrive") || d.Device != `\\.\`+d.ID {
		return 0, fmt.Errorf("not a physical drive: %s", d.ID)
	}
	return uint32(n), nil
}

// OpenDisk opens \\.\PhysicalDriveN. access 0 only allows asking about it; writing needs administrator rights.
func OpenDisk(n uint32, access uint32) (windows.Handle, error) {
	return open(fmt.Sprintf(`\\.\PhysicalDrive%d`, n), access, 0)
}

func open(path string, access, flags uint32) (windows.Handle, error) {
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return windows.InvalidHandle, err
	}
	return windows.CreateFile(p, access, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, nil, windows.OPEN_EXISTING, flags, 0)
}

func ioctl(h windows.Handle, code uint32, in []byte, out []byte) (int, error) {
	var inp, outp *byte
	if len(in) > 0 {
		inp = &in[0]
	}
	if len(out) > 0 {
		outp = &out[0]
	}
	var n uint32
	err := windows.DeviceIoControl(h, code, inp, uint32(len(in)), outp, uint32(len(out)), &n, nil)
	return int(n), err
}

type descriptor struct {
	bus             uint32
	removable       bool
	vendor, product string
}

// deviceDescriptor asks for STORAGE_DEVICE_DESCRIPTOR: the bus and the model strings.
func deviceDescriptor(h windows.Handle) (descriptor, error) {
	query := make([]byte, 12) // STORAGE_PROPERTY_QUERY: StorageDeviceProperty, PropertyStandardQuery
	out := make([]byte, 1024)
	n, err := ioctl(h, ioctlStorageQueryProperty, query, out)
	if err != nil {
		return descriptor{}, err
	}
	if n < 36 {
		return descriptor{}, errors.New("short device descriptor")
	}
	out = out[:n]
	str := func(off uint32) string {
		if off == 0 || int(off) >= len(out) {
			return ""
		}
		s := out[off:]
		if i := indexByte(s, 0); i >= 0 {
			s = s[:i]
		}
		return string(s)
	}
	le := binary.LittleEndian
	return descriptor{
		removable: out[10] != 0,
		vendor:    str(le.Uint32(out[12:])),
		product:   str(le.Uint32(out[16:])),
		bus:       le.Uint32(out[28:]),
	}, nil
}

func indexByte(b []byte, c byte) int {
	for i, x := range b {
		if x == c {
			return i
		}
	}
	return -1
}

// DiskGeometry is the part of DISK_GEOMETRY_EX used here.
type DiskGeometry struct {
	Size        int64
	SectorSize  uint32
	SectorTrack uint32
	Heads       uint32
}

// Geometry asks a disk handle for its size and logical sector size; it needs no access rights.
func Geometry(h windows.Handle) (DiskGeometry, error) {
	out := make([]byte, 256)
	n, err := ioctl(h, ioctlDiskGetDriveGeometryEx, nil, out)
	if err != nil {
		return DiskGeometry{}, err
	}
	if n < 32 {
		return DiskGeometry{}, errors.New("short geometry")
	}
	le := binary.LittleEndian
	g := DiskGeometry{
		Heads:       le.Uint32(out[12:]),
		SectorTrack: le.Uint32(out[16:]),
		SectorSize:  le.Uint32(out[20:]),
		Size:        int64(le.Uint64(out[24:])),
	}
	if g.SectorSize == 0 || g.SectorSize%512 != 0 {
		return DiskGeometry{}, fmt.Errorf("odd sector size %d", g.SectorSize)
	}
	return g, nil
}

// disksOf returns the disks holding the volume that path is on; a volume may span several disks.
func disksOf(path string) (map[uint32]bool, error) {
	vol, err := volumeOf(path)
	if err != nil {
		return nil, err
	}
	ext, err := extents(vol)
	if err != nil {
		return nil, err
	}
	out := map[uint32]bool{}
	for _, e := range ext {
		out[e] = true
	}
	return out, nil
}

// volumeOf returns the volume name (\\?\Volume{guid}, no trailing slash) that path is on. For a path that exists
// the name comes from the open file, which follows links, junctions and subst drives.
func volumeOf(path string) (string, error) {
	if h, err := open(path, 0, windows.FILE_FLAG_BACKUP_SEMANTICS); err == nil {
		defer windows.CloseHandle(h)
		buf := make([]uint16, windows.MAX_LONG_PATH)
		const volumeNameGUID = 0x1
		if n, err := windows.GetFinalPathNameByHandle(h, &buf[0], uint32(len(buf)), volumeNameGUID); err == nil && int(n) < len(buf) {
			s := windows.UTF16ToString(buf[:n])
			if i := strings.Index(s, `}\`); strings.HasPrefix(s, `\\?\Volume{`) && i > 0 {
				return s[:i+1], nil
			}
		}
	}
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return "", err
	}
	mount := make([]uint16, windows.MAX_LONG_PATH)
	if err := windows.GetVolumePathName(p, &mount[0], uint32(len(mount))); err != nil {
		return "", err
	}
	name := make([]uint16, 64)
	if err := windows.GetVolumeNameForVolumeMountPoint(&mount[0], &name[0], uint32(len(name))); err != nil {
		return "", err
	}
	return strings.TrimSuffix(windows.UTF16ToString(name), `\`), nil
}

// extents returns the disk numbers a volume lies on.
func extents(volume string) ([]uint32, error) {
	h, err := open(volume, 0, 0)
	if err != nil {
		return nil, err
	}
	defer windows.CloseHandle(h)
	out := make([]byte, 8+24*16)
	n, err := ioctl(h, ioctlVolumeGetVolumeDiskExtents, nil, out)
	if err != nil {
		return nil, err
	}
	count := int(binary.LittleEndian.Uint32(out))
	var disks []uint32
	for i := 0; i < count && 8+24*(i+1) <= n; i++ {
		disks = append(disks, binary.LittleEndian.Uint32(out[8+24*i:]))
	}
	return disks, nil
}

// Volumes returns the volumes (\\?\Volume{guid}, no trailing slash) on disk n.
func Volumes(n uint32) []string {
	var out []string
	for _, vol := range AllVolumes() {
		if ds, err := extents(vol); err == nil {
			for _, d := range ds {
				if d == n {
					out = append(out, vol)
					break
				}
			}
		}
	}
	return out
}

// MountPaths returns where a volume is mounted, such as E:\.
func MountPaths(volume string) []string {
	p, err := windows.UTF16PtrFromString(volume + `\`)
	if err != nil {
		return nil
	}
	buf := make([]uint16, 1024)
	var n uint32
	if err := windows.GetVolumePathNamesForVolumeName(p, &buf[0], uint32(len(buf)), &n); err != nil {
		return nil
	}
	// a list of NUL-terminated strings, ended by an empty one
	var out []string
	start := 0
	for i := 0; i < int(n) && i < len(buf); i++ {
		if buf[i] == 0 {
			if i > start {
				out = append(out, windows.UTF16ToString(buf[start:i]))
			}
			start = i + 1
		}
	}
	return out
}

// Lock holds volumes locked and dismounted; nothing else can mount or write them until it is released.
type Lock struct{ handles []windows.Handle }

// Release unlocks the volumes; Windows mounts them again when they are next used.
func (l *Lock) Release() {
	if l == nil {
		return
	}
	for _, h := range l.handles {
		windows.CloseHandle(h)
	}
	l.handles = nil
}

// LockVolumes locks and dismounts every volume on disk n, waiting up to ten seconds for programs to let go of them.
// It needs administrator rights. A volume still in use is ErrBusy.
func LockVolumes(ctx context.Context, n uint32) (*Lock, error) {
	l := &Lock{}
	for _, vol := range Volumes(n) {
		h, err := open(vol, windows.GENERIC_READ|windows.GENERIC_WRITE, 0)
		if err != nil {
			l.Release()
			return nil, err
		}
		l.handles = append(l.handles, h)
		deadline := time.Now().Add(10 * time.Second)
		for {
			if _, err = ioctl(h, fsctlLockVolume, nil, nil); err == nil {
				break
			}
			if time.Now().After(deadline) {
				l.Release()
				return nil, fmt.Errorf("%w: lock %s: %v", ErrBusy, vol, err)
			}
			select {
			case <-ctx.Done():
				l.Release()
				return nil, ctx.Err()
			case <-time.After(250 * time.Millisecond):
			}
		}
		if _, err := ioctl(h, fsctlDismountVolume, nil, nil); err != nil {
			l.Release()
			return nil, fmt.Errorf("%w: dismount %s: %v", ErrBusy, vol, err)
		}
	}
	return l, nil
}

// Recheck reads the drive again just before writing: it must still be the same drive, still offered, and not hold
// any of the avoid paths.
func Recheck(ctx context.Context, want Drive, avoid ...string) error {
	l, err := List(ctx, avoid...)
	if err != nil {
		return err
	}
	for _, d := range l {
		if d.ID == want.ID {
			if !d.Same(want) {
				return ErrChanged
			}
			return nil
		}
	}
	if !Exists(ctx, want) {
		return ErrGone
	}
	return ErrChanged
}

// Unmount dismounts every volume on the drive, failing with ErrBusy if a program keeps files open on it. Windows
// mounts them again on next use, so writing takes its own locks as well (see flash.Open).
func Unmount(ctx context.Context, d Drive) error {
	n, err := Number(d)
	if err != nil {
		return err
	}
	l, err := LockVolumes(ctx, n)
	if err != nil {
		if errors.Is(err, windows.ERROR_ACCESS_DENIED) {
			return fmt.Errorf("%w: %v", ErrBusy, err)
		}
		return err
	}
	l.Release()
	return nil
}

// Exists says whether a drive is still attached at that number.
func Exists(ctx context.Context, d Drive) bool {
	n, err := Number(d)
	if err != nil {
		return false
	}
	_, ok := probe(n)
	return ok
}

var (
	cfgmgr                   = windows.NewLazySystemDLL("cfgmgr32.dll")
	procLocateDevNode        = cfgmgr.NewProc("CM_Locate_DevNodeW")
	procGetParent            = cfgmgr.NewProc("CM_Get_Parent")
	procRequestDeviceEject   = cfgmgr.NewProc("CM_Request_Device_EjectW")
	procGetInterfaceProperty = cfgmgr.NewProc("CM_Get_Device_Interface_PropertyW")

	guidDiskInterface = windows.GUID{Data1: 0x53F56307, Data2: 0xB6BF, Data3: 0x11D0, Data4: [8]byte{0x94, 0xF2, 0x00, 0xA0, 0xC9, 0x1E, 0xFB, 0x8B}}
	// DEVPKEY_Device_InstanceId
	keyInstanceID = struct {
		fmtid windows.GUID
		pid   uint32
	}{windows.GUID{Data1: 0x78C34FC8, Data2: 0x104A, Data3: 0x4ACA, Data4: [8]byte{0x9E, 0xA4, 0x52, 0x4D, 0x52, 0x99, 0x6E, 0x57}}, 256}
)

// Eject asks Windows to prepare the drive for removal, as "Safely Remove Hardware" does. Right after writing,
// Windows and Explorer are still looking at the new volumes and may refuse for a moment, so this retries.
func Eject(ctx context.Context, d Drive) error {
	n, err := Number(d)
	if err != nil {
		return err
	}
	deadline := time.Now().Add(45 * time.Second)
	for {
		err := eject(n)
		if err == nil {
			return nil
		}
		if time.Now().After(deadline) {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(1500 * time.Millisecond):
		}
	}
}

func eject(n uint32) error {
	inst, err := instanceOf(n)
	if err != nil {
		return err
	}
	p, _ := windows.UTF16PtrFromString(inst)
	var node uint32
	if r, _, _ := procLocateDevNode.Call(uintptr(unsafe.Pointer(&node)), uintptr(unsafe.Pointer(p)), 0); r != 0 {
		return fmt.Errorf("locate %s: CONFIGRET %d", inst, r)
	}
	// the disk's parent is the USB device or card reader that can be removed
	var parent uint32
	if r, _, _ := procGetParent.Call(uintptr(unsafe.Pointer(&parent)), uintptr(node), 0); r == 0 {
		if requestEject(parent) == nil {
			return nil
		}
	}
	return requestEject(node)
}

func requestEject(node uint32) error {
	var veto uint32
	name := make([]uint16, windows.MAX_PATH)
	r, _, _ := procRequestDeviceEject.Call(uintptr(node), uintptr(unsafe.Pointer(&veto)), uintptr(unsafe.Pointer(&name[0])), uintptr(len(name)), 0)
	if r != 0 || veto != 0 {
		return fmt.Errorf("eject refused (CONFIGRET %d, veto %d by %s)", r, veto, windows.UTF16ToString(name))
	}
	return nil
}

// instanceOf finds the device instance id of disk n among the disk interfaces.
func instanceOf(n uint32) (string, error) {
	paths, err := windows.CM_Get_Device_Interface_List("", &guidDiskInterface, windows.CM_GET_DEVICE_INTERFACE_LIST_PRESENT)
	if err != nil {
		return "", err
	}
	for _, path := range paths {
		h, err := open(path, 0, 0)
		if err != nil {
			continue
		}
		_, num, err := DeviceNumber(h)
		windows.CloseHandle(h)
		if err != nil || num != n {
			continue
		}
		p, _ := windows.UTF16PtrFromString(path)
		buf := make([]uint16, 512)
		size := uint32(len(buf) * 2)
		var typ uint32
		r, _, _ := procGetInterfaceProperty.Call(uintptr(unsafe.Pointer(p)), uintptr(unsafe.Pointer(&keyInstanceID)),
			uintptr(unsafe.Pointer(&typ)), uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&size)), 0)
		if r != 0 {
			return "", fmt.Errorf("instance id: CONFIGRET %d", r)
		}
		return windows.UTF16ToString(buf), nil
	}
	return "", os.ErrNotExist
}

// OpenPath opens a device or volume path, such as \\?\Volume{guid}, with the given access and flags.
func OpenPath(path string, access, flags uint32) (windows.Handle, error) {
	return open(path, access, flags)
}

// Ioctl sends a control code to a handle and returns how many bytes came back.
func Ioctl(h windows.Handle, code uint32, in, out []byte) (int, error) {
	return ioctl(h, code, in, out)
}

// DeviceNumber asks a disk, volume or CD handle for its device type and number (2 is a CD, 7 a disk).
func DeviceNumber(h windows.Handle) (typ, num uint32, err error) {
	out := make([]byte, 12)
	if _, err := ioctl(h, ioctlStorageGetDeviceNumber, nil, out); err != nil {
		return 0, 0, err
	}
	return binary.LittleEndian.Uint32(out), binary.LittleEndian.Uint32(out[4:]), nil
}

// AllVolumes lists every volume (\\?\Volume{guid}, no trailing slash).
func AllVolumes() []string {
	buf := make([]uint16, 64)
	find, err := windows.FindFirstVolume(&buf[0], uint32(len(buf)))
	if err != nil {
		return nil
	}
	defer windows.FindVolumeClose(find)
	var out []string
	for {
		out = append(out, strings.TrimSuffix(windows.UTF16ToString(buf), `\`))
		if err := windows.FindNextVolume(find, &buf[0], uint32(len(buf))); err != nil {
			return out
		}
	}
}

// Dismount dismounts every volume on disk n so that the next read comes from the drive, not from memory. A volume
// still held open by another program (Explorer looking at a new drive) is dismounted anyway.
func Dismount(ctx context.Context, n uint32) error {
	if l, err := LockVolumes(ctx, n); err == nil {
		l.Release()
		return nil
	} else if !errors.Is(err, ErrBusy) {
		return err
	}
	for _, vol := range Volumes(n) {
		h, err := open(vol, windows.GENERIC_READ|windows.GENERIC_WRITE, 0)
		if err != nil {
			return err
		}
		_, err = ioctl(h, fsctlDismountVolume, nil, nil)
		windows.CloseHandle(h)
		if err != nil {
			return err
		}
	}
	return nil
}
