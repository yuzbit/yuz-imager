package flash

import (
	"context"
	"errors"
	"fmt"
	"io"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"

	"yuzimager/internal/disk"
)

// Open opens \\.\PhysicalDriveN for raw reads and writes. It needs administrator rights, which the app's elevated
// helper has. Every volume on the drive is first locked and dismounted, and stays so until the device is closed:
// Windows refuses writes to sectors of a mounted volume, and would otherwise mount the new partitions as soon as
// it notices them.
//
// Writes must be whole sectors at sector offsets, which flash.Write keeps to. The first megabyte, which holds the
// partition table, is written last (on Sync), so that Windows can't find and mount a half-written partition.
func Open(ctx context.Context, device string) (Device, error) {
	num, ok := strings.CutPrefix(device, `\\.\PhysicalDrive`)
	n, err := strconv.ParseUint(num, 10, 32)
	if !ok || err != nil {
		return nil, fmt.Errorf("not a physical drive: %s", device)
	}
	lock, err := disk.LockVolumes(ctx, uint32(n))
	if err != nil {
		if errors.Is(err, windows.ERROR_ACCESS_DENIED) {
			return nil, errors.Join(ErrAuth, err)
		}
		return nil, err
	}
	h, err := disk.OpenDisk(uint32(n), windows.GENERIC_READ|windows.GENERIC_WRITE)
	if err != nil {
		lock.Release()
		if errors.Is(err, windows.ERROR_ACCESS_DENIED) {
			return nil, errors.Join(ErrAuth, err)
		}
		return nil, err
	}
	g, err := disk.Geometry(h)
	if err != nil {
		windows.CloseHandle(h)
		lock.Release()
		return nil, err
	}
	return &Raw{h: h, lock: lock, sector: int64(g.SectorSize), size: g.Size}, nil
}

// headSize is how much of the start of the drive is held back until Sync.
const headSize = 1 << 20

// Raw is a whole drive opened by Open. Its methods may be used from one goroutine at a time.
type Raw struct {
	h      windows.Handle
	lock   *disk.Lock
	sector int64
	size   int64
	head   []byte // the first headSize bytes, written on Sync
	bounce []byte // a sector-aligned buffer for callers' buffers that aren't
	once   sync.Once
}

// SectorSize is the drive's logical sector size.
func (r *Raw) SectorSize() int64 { return r.sector }

// Size is the drive's size in bytes.
func (r *Raw) Size() int64 { return r.size }

// Handle is the open drive, for IOCTLs.
func (r *Raw) Handle() windows.Handle { return r.h }

func (r *Raw) check(n int, off int64) error {
	if off%r.sector != 0 || int64(n)%r.sector != 0 {
		return fmt.Errorf("unaligned I/O: %d bytes at %d (sector %d)", n, off, r.sector)
	}
	return nil
}

// WriteAt writes whole sectors. Bytes for the first megabyte are kept and written by Sync.
func (r *Raw) WriteAt(p []byte, off int64) (int, error) {
	if err := r.check(len(p), off); err != nil {
		return 0, err
	}
	total := len(p)
	if off < headSize {
		if r.head == nil {
			r.head = make([]byte, headSize)
		}
		k := copy(r.head[off:], p)
		p, off = p[k:], off+int64(k)
	}
	if len(p) > 0 {
		if err := r.rw(true, p, off); err != nil {
			return 0, err
		}
	}
	return total, nil
}

// WriteNow writes whole sectors at once, the first megabyte included; for formatting, where order doesn't matter.
func (r *Raw) WriteNow(p []byte, off int64) error {
	if err := r.check(len(p), off); err != nil {
		return err
	}
	return r.rw(true, p, off)
}

// ReadAt reads whole sectors; a read past the end returns what there was and io.EOF.
func (r *Raw) ReadAt(p []byte, off int64) (int, error) {
	if err := r.check(len(p), off); err != nil {
		return 0, err
	}
	if off >= r.size {
		return 0, io.EOF
	}
	want := len(p)
	if off+int64(want) > r.size {
		want = int(r.size - off)
	}
	if err := r.rw(false, p[:want], off); err != nil {
		return 0, err
	}
	if want < len(p) {
		return want, io.EOF
	}
	return want, nil
}

// rw does one transfer in chunks of at most 4 MiB, through an aligned buffer when p isn't aligned.
func (r *Raw) rw(write bool, p []byte, off int64) error {
	for len(p) > 0 {
		n := len(p)
		if n > Block {
			n = Block
		}
		buf := p[:n]
		aligned := uintptr(unsafe.Pointer(&buf[0]))%uintptr(r.sector) == 0
		if !aligned {
			buf = r.alignedBuf(n)
			if write {
				copy(buf, p[:n])
			}
		}
		ov := windows.Overlapped{Offset: uint32(off), OffsetHigh: uint32(off >> 32)}
		var done uint32
		var err error
		if write {
			err = windows.WriteFile(r.h, buf, &done, &ov)
		} else {
			err = windows.ReadFile(r.h, buf, &done, &ov)
		}
		runtime.KeepAlive(&ov)
		if err != nil {
			return err
		}
		if int(done) != n {
			return io.ErrShortWrite
		}
		if !write && !aligned {
			copy(p[:n], buf)
		}
		p, off = p[n:], off+int64(n)
	}
	return nil
}

func (r *Raw) alignedBuf(n int) []byte {
	if len(r.bounce) < n {
		b := make([]byte, Block+int(r.sector))
		pad := int(r.sector) - int(uintptr(unsafe.Pointer(&b[0]))%uintptr(r.sector))
		if pad == int(r.sector) {
			pad = 0
		}
		r.bounce = b[pad : pad+Block]
	}
	return r.bounce[:n]
}

const ioctlDiskUpdateProperties = 0x70140

// Sync writes the held-back start of the drive, flushes the drive's cache and has Windows read the new partition
// table, so the partitions appear once the device is closed.
func (r *Raw) Sync() error {
	if r.head != nil {
		if err := r.rw(true, r.head, 0); err != nil {
			return err
		}
		r.head = nil
	}
	if err := windows.FlushFileBuffers(r.h); err != nil {
		return err
	}
	var n uint32
	_ = windows.DeviceIoControl(r.h, ioctlDiskUpdateProperties, nil, 0, nil, 0, &n, nil)
	return nil
}

// Close closes the drive and unlocks its volumes. A start held back and never synced is not written.
func (r *Raw) Close() error {
	var err error
	r.once.Do(func() {
		err = windows.CloseHandle(r.h)
		r.lock.Release()
	})
	return err
}

var (
	kernel32                    = windows.NewLazySystemDLL("kernel32.dll")
	procSetThreadExecutionState = kernel32.NewProc("SetThreadExecutionState")
)

// KeepAwake stops the computer from sleeping until the returned function is called. The request belongs to a
// thread, so one is kept for it.
func KeepAwake() func() {
	const esContinuous, esSystemRequired = 0x80000000, 0x00000001
	stop, stopped := make(chan struct{}), make(chan struct{})
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		procSetThreadExecutionState.Call(esContinuous | esSystemRequired)
		<-stop
		procSetThreadExecutionState.Call(esContinuous)
		close(stopped)
	}()
	var once sync.Once
	return func() { once.Do(func() { close(stop); <-stopped }) }
}
