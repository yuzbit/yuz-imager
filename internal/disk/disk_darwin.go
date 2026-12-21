package disk

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"sort"
	"strings"
	"syscall"
	"time"

	"howett.net/plist"
)

// info is the part of `diskutil info -plist` used here.
type info struct {
	DeviceIdentifier    string
	DeviceNode          string
	ParentWholeDisk     string
	WholeDisk           bool
	Internal            bool
	Removable           bool
	RemovableMedia      bool
	Ejectable           bool
	WritableMedia       bool
	VirtualOrPhysical   string
	BusProtocol         string
	MediaName           string
	IORegistryEntryName string
	TotalSize           int64
	Size                int64
	APFSPhysicalStores  []struct{ APFSPhysicalStore string }
}

func diskutil(ctx context.Context, v any, args ...string) error {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "/usr/sbin/diskutil", args...).Output()
	if err != nil {
		return fmt.Errorf("diskutil %s: %w", strings.Join(args, " "), err)
	}
	_, err = plist.Unmarshal(out, v)
	return err
}

func diskInfo(ctx context.Context, id string) (info, error) {
	var i info
	err := diskutil(ctx, &i, "info", "-plist", id)
	return i, err
}

// allowImages lets disk images (hdiutil attach) be listed, for tests; it is only true in builds with the imagetest tag.
var allowImages = false

// buses maps the protocols that are offered to the names shown.
var buses = map[string]string{"USB": "USB", "Secure Digital": "SD", "SD": "SD"}

// List returns the drives that can be written to, smallest first. avoid holds paths (the source image) whose disk
// must not be offered.
func List(ctx context.Context, avoid ...string) ([]Drive, error) {
	var l struct{ WholeDisks []string }
	args := []string{"list", "-plist", "external", "physical"}
	if allowImages {
		args = args[:3]
	}
	if err := diskutil(ctx, &l, args...); err != nil {
		return nil, err
	}
	protected := protectedDisks(ctx, append([]string{"/"}, avoid...))
	var out []Drive
	for _, id := range l.WholeDisks {
		i, err := diskInfo(ctx, id)
		if err != nil {
			continue
		}
		if d, ok := usable(i); ok && !protected[d.ID] {
			out = append(out, d)
		}
	}
	sort.Slice(out, func(a, b int) bool { return out[a].Size < out[b].Size })
	return out, nil
}

func usable(i info) (Drive, bool) {
	bus, ok := buses[i.BusProtocol]
	if !ok && allowImages && i.BusProtocol == "Disk Image" {
		bus, ok = "Image", true
	}
	if !ok || !i.WholeDisk || i.Internal || !i.WritableMedia || !(i.Removable || i.RemovableMedia || i.Ejectable) {
		return Drive{}, false
	}
	if !allowImages && i.VirtualOrPhysical == "Virtual" {
		return Drive{}, false
	}
	size := i.TotalSize
	if size == 0 {
		size = i.Size
	}
	name := strings.TrimSpace(i.MediaName)
	if name == "" {
		name = strings.TrimSpace(i.IORegistryEntryName)
	}
	name = strings.TrimSuffix(name, " Media")
	if size <= 0 || !strings.HasPrefix(i.DeviceIdentifier, "disk") {
		return Drive{}, false
	}
	return Drive{ID: i.DeviceIdentifier, Device: "/dev/r" + i.DeviceIdentifier, Name: name, Size: size, Bus: bus}, true
}

// protectedDisks finds the physical whole disks behind the given paths, following APFS containers to their stores.
func protectedDisks(ctx context.Context, paths []string) map[string]bool {
	out := map[string]bool{}
	for _, p := range paths {
		if p == "" {
			continue
		}
		var st syscall.Statfs_t
		if err := syscall.Statfs(p, &st); err != nil {
			continue
		}
		from := string(bytes.TrimRight(int8s(st.Mntfromname[:]), "\x00"))
		markWhole(ctx, strings.TrimPrefix(from, "/dev/"), out, 0)
	}
	return out
}

func markWhole(ctx context.Context, id string, out map[string]bool, depth int) {
	if id == "" || depth > 4 {
		return
	}
	i, err := diskInfo(ctx, id)
	if err != nil {
		return
	}
	whole := i.ParentWholeDisk
	if whole == "" {
		whole = i.DeviceIdentifier
	}
	out[whole] = true
	if w, err := diskInfo(ctx, whole); err == nil {
		for _, s := range w.APFSPhysicalStores {
			markWhole(ctx, s.APFSPhysicalStore, out, depth+1)
		}
	}
	for _, s := range i.APFSPhysicalStores {
		markWhole(ctx, s.APFSPhysicalStore, out, depth+1)
	}
}

func int8s(a []int8) []byte {
	b := make([]byte, len(a))
	for i, c := range a {
		b[i] = byte(c)
	}
	return b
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
	if _, err := diskInfo(ctx, want.ID); err != nil {
		return ErrGone
	}
	return ErrChanged
}

// Unmount unmounts every volume on the drive so nothing else writes to it.
func Unmount(ctx context.Context, d Drive) error {
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	if out, err := exec.CommandContext(ctx, "/usr/sbin/diskutil", "unmountDisk", "/dev/"+d.ID).CombinedOutput(); err != nil {
		return fmt.Errorf("%w: %s", ErrBusy, strings.TrimSpace(string(out)))
	}
	return nil
}

// Eject ejects the drive so it can be pulled out. Right after writing, macOS is still reading the new partition
// table and checking the volumes it found, and refuses to eject until it is done, so this retries for a while.
func Eject(ctx context.Context, d Drive) error {
	deadline := time.Now().Add(45 * time.Second)
	for {
		c, cancel := context.WithTimeout(ctx, 30*time.Second)
		out, err := exec.CommandContext(c, "/usr/sbin/diskutil", "eject", "/dev/"+d.ID).CombinedOutput()
		cancel()
		if err == nil {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("%w: %s", err, strings.TrimSpace(string(out)))
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(1500 * time.Millisecond):
		}
	}
}

// Exists says whether the drive is still attached.
func Exists(ctx context.Context, d Drive) bool {
	_, err := diskInfo(ctx, d.ID)
	return err == nil
}
