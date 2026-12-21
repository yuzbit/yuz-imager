package windows

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestWriteToRAMDisk writes a Windows-like ISO to a RAM disk. It runs only when asked, and only on a disk image:
//
//	YUZ_WIN_TEST_ISO=test.iso YUZ_WIN_TEST_DISK=disk17 YUZ_WIN_SPLIT_MB=200 go test -tags imagetest ./internal/windows
func TestWriteToRAMDisk(t *testing.T) {
	iso, dev := os.Getenv("YUZ_WIN_TEST_ISO"), os.Getenv("YUZ_WIN_TEST_DISK")
	if iso == "" || dev == "" {
		t.Skip("set YUZ_WIN_TEST_ISO and YUZ_WIN_TEST_DISK")
	}
	info, err := exec.Command("/usr/sbin/diskutil", "info", dev).Output()
	if err != nil || !strings.Contains(string(info), "Disk Image") {
		t.Fatalf("%s is not a disk image; refusing to erase it", dev)
	}
	wimlib, _ := filepath.Abs("../../build/wimlib/wimlib-imagex")
	ctx := context.Background()
	im, err := Inspect(ctx, iso)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("%d files, %d bytes, image %s, split %v", im.Files, im.Size, im.WIM, im.Split)
	last := ""
	vol, err := Write(ctx, iso, im, dev, wimlib, func(phase string, done, total int64) {
		if phase != last {
			t.Logf("phase %s", phase)
			last = phase
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	parts, _ := filepath.Glob(filepath.Join(vol, "sources", "install*.swm"))
	t.Logf("volume %s, parts %v", vol, parts)
	if im.Split && len(parts) < 2 {
		t.Fatalf("expected the image split into parts, got %v", parts)
	}
	if _, err := os.Stat(filepath.Join(vol, "efi", "boot", "bootx64.efi")); err != nil {
		t.Fatal("boot loader missing")
	}
}

func TestNotWindows(t *testing.T) {
	root := t.TempDir()
	if _, err := inspectFS(os.DirFS(root)); err != ErrNotWindows {
		t.Fatalf("got %v", err)
	}
	os.MkdirAll(filepath.Join(root, "EFI", "Boot"), 0o755)
	os.WriteFile(filepath.Join(root, "EFI", "Boot", "BOOTX64.EFI"), []byte("x"), 0o644)
	os.MkdirAll(filepath.Join(root, "Sources"), 0o755)
	os.WriteFile(filepath.Join(root, "Sources", "Install.wim"), []byte("wim"), 0o644)
	im, err := inspectFS(os.DirFS(root))
	if err != nil || im.WIM != "Sources/Install.wim" || im.Files != 2 || im.Split {
		t.Fatalf("got %+v %v", im, err)
	}
}
