package fat32

import (
	"encoding/binary"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestPlan(t *testing.T) {
	if _, err := Plan(100<<20, 512); err != nil {
		t.Fatal(err)
	}
	for _, size := range []int64{7 << 30, 31 << 30, 64 << 30, 256 << 30, 2000 << 30} {
		for _, ss := range []int{512, 4096} {
			l, err := Plan(size, ss)
			if err != nil {
				t.Fatalf("%d/%d: %v", size, ss, err)
			}
			if l.DataStart()%l.SectorsPerCluster != 0 {
				t.Errorf("%d/%d: data area not cluster-aligned: %+v", size, ss, l)
			}
			if int64(l.DataStart())+int64(l.Clusters)*int64(l.SectorsPerCluster) > int64(l.Sectors) {
				t.Errorf("%d/%d: clusters run past the end: %+v", size, ss, l)
			}
			if uint64(l.Clusters+2)*4 > uint64(l.FATSize)*uint64(ss) {
				t.Errorf("%d/%d: FAT too small: %+v", size, ss, l)
			}
		}
	}
	if _, err := Plan(10<<20, 512); err == nil {
		t.Error("10 MB should be too small for FAT32")
	}
	if _, err := Plan(3<<40, 512); err == nil {
		t.Error("3 TiB should be too large with 512-byte sectors")
	}
}

// TestFormat formats sparse files larger than Windows would format as FAT32, and has macOS's fsck_msdos check them.
func TestFormat(t *testing.T) {
	for _, size := range []int64{1 << 30, 64 << 30, 300 << 30} {
		p := filepath.Join(t.TempDir(), "fat.img")
		f, err := os.Create(p)
		if err != nil {
			t.Fatal(err)
		}
		if err := f.Truncate(size); err != nil {
			t.Fatal(err)
		}
		l, err := Format(f, size, 512, 2048, "WININSTALL", 0x1234ABCD)
		f.Close()
		if err != nil {
			t.Fatal(err)
		}
		b := make([]byte, 512)
		f, _ = os.Open(p)
		f.ReadAt(b, 0)
		f.Close()
		if string(b[71:82]) != "WININSTALL " || string(b[82:90]) != "FAT32   " || binary.LittleEndian.Uint32(b[32:]) != l.Sectors {
			t.Fatalf("bad boot sector % x", b[:90])
		}
		fsck, err := exec.LookPath("fsck_msdos")
		if err != nil {
			continue
		}
		out, err := exec.Command(fsck, "-n", p).CombinedOutput()
		if err != nil || !strings.Contains(string(out), "free") {
			t.Fatalf("fsck %d GB: %v\n%s", size>>30, err, out)
		}
		t.Logf("%d GB: %d clusters of %d KiB\n%s", size>>30, l.Clusters, int(l.SectorsPerCluster)*512>>10, out)
	}
}
