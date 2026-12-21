package windows

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"yuzimager/internal/udf"
)

// TestInspectUDF looks into a UDF image without mounting it, as Inspect does on Windows. The image is built with
// macOS's hdiutil, or given in YUZ_UDF_ISO (a real Windows ISO) on any system.
func TestInspectUDF(t *testing.T) {
	iso := os.Getenv("YUZ_UDF_ISO")
	want := ""
	if iso == "" {
		if _, err := exec.LookPath("hdiutil"); err != nil {
			t.Skip("needs hdiutil or YUZ_UDF_ISO")
		}
		src := t.TempDir()
		os.MkdirAll(filepath.Join(src, "EFI", "BOOT"), 0o755)
		os.WriteFile(filepath.Join(src, "EFI", "BOOT", "BOOTX64.EFI"), []byte("efi"), 0o644)
		os.MkdirAll(filepath.Join(src, "sources"), 0o755)
		os.WriteFile(filepath.Join(src, "sources", "install.wim"), make([]byte, 5000), 0o644)
		os.WriteFile(filepath.Join(src, "setup.exe"), []byte("x"), 0o644)
		iso = filepath.Join(t.TempDir(), "win.iso")
		if out, err := exec.Command("hdiutil", "makehybrid", "-quiet", "-udf", "-o", iso, src).CombinedOutput(); err != nil {
			t.Fatalf("makehybrid: %v %s", err, out)
		}
		want = "sources/install.wim"
	}
	f, err := os.Open(iso)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	u, err := udf.Open(f)
	if err != nil {
		t.Fatal(err)
	}
	im, err := inspectFS(u)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("%+v", im)
	if want != "" && (im.WIM != want || im.Files != 3 || im.Size != 5004 || im.Split) {
		t.Fatalf("got %+v", im)
	}
}
