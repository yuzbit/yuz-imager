package udf

import (
	"bytes"
	"crypto/rand"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
)

// makeISO builds a UDF image of dir with macOS's hdiutil.
func makeISO(t *testing.T, dir string) string {
	t.Helper()
	if _, err := exec.LookPath("hdiutil"); err != nil {
		t.Skip("needs hdiutil")
	}
	iso := filepath.Join(t.TempDir(), "test.iso")
	if out, err := exec.Command("hdiutil", "makehybrid", "-quiet", "-udf", "-udf-version", "1.02", "-udf-volume-name", "TEST",
		"-o", iso, dir).CombinedOutput(); err != nil {
		t.Fatalf("makehybrid: %v %s", err, out)
	}
	return iso
}

func TestTree(t *testing.T) {
	src := t.TempDir()
	files := map[string][]byte{
		"README.txt":                 []byte("hello"),
		"efi/boot/bootx64.efi":       random(70000),
		"sources/install.wim":        random(3 << 20),
		"sources/Ünïcode 文件.txt":     []byte("unicode name"),
		"deep/a/b/c/d/e/f/empty.txt": {},
		"sources/sxs/many/0.dat":     random(10),
	}
	for i := 1; i < 120; i++ { // a directory longer than one block
		files[filepath.Join("sources/sxs/many", strings.Repeat("x", 40)+string(rune('a'+i%26))+string(rune('a'+i/26)))] = []byte{byte(i)}
	}
	for name, b := range files {
		p := filepath.Join(src, name)
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	f, err := os.Open(makeISO(t, src))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	u, err := Open(f)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for name := range files {
		names = append(names, filepath.ToSlash(name))
	}
	if err := fstest.TestFS(u, names...); err != nil {
		t.Fatal(err)
	}
	for name, want := range files {
		got, err := fs.ReadFile(u, filepath.ToSlash(name))
		if err != nil || !bytes.Equal(got, want) {
			t.Fatalf("%s: %v (%d bytes, want %d)", name, err, len(got), len(want))
		}
	}
}

func TestNotUDF(t *testing.T) {
	p := filepath.Join(t.TempDir(), "x.img")
	os.WriteFile(p, random(1<<20), 0o644)
	f, _ := os.Open(p)
	defer f.Close()
	if _, err := Open(f); err != ErrNotUDF {
		t.Fatalf("got %v", err)
	}
}

// TestRealISO compares every file read here with the same ISO mounted by macOS:
//
//	YUZ_UDF_ISO=Win11.iso go test -run RealISO -v ./internal/udf
func TestRealISO(t *testing.T) {
	iso := os.Getenv("YUZ_UDF_ISO")
	if iso == "" {
		t.Skip("set YUZ_UDF_ISO")
	}
	mnt := t.TempDir()
	if out, err := exec.Command("hdiutil", "attach", "-readonly", "-nobrowse", "-mountpoint", mnt, iso).CombinedOutput(); err != nil {
		t.Fatalf("attach: %v %s", err, out)
	}
	defer exec.Command("hdiutil", "detach", "-force", mnt).Run()
	f, err := os.Open(iso)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	u, err := Open(f)
	if err != nil {
		t.Fatal(err)
	}
	var files, bytesRead int64
	err = fs.WalkDir(u, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		a, err := u.Open(p)
		if err != nil {
			return err
		}
		defer a.Close()
		b, err := os.Open(filepath.Join(mnt, filepath.FromSlash(p)))
		if err != nil {
			return err
		}
		defer b.Close()
		n, err := equal(a, b)
		if err != nil {
			return err
		}
		files++
		bytesRead += n
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	// and nothing the system sees is missing
	var sys int64
	filepath.WalkDir(mnt, func(p string, d fs.DirEntry, err error) error {
		if err == nil && d.Type().IsRegular() {
			sys++
		}
		return nil
	})
	if sys != files {
		t.Fatalf("read %d files, the system sees %d", files, sys)
	}
	t.Logf("%d files, %d bytes identical", files, bytesRead)
}

func equal(a, b io.Reader) (int64, error) {
	ba, bb := make([]byte, 1<<20), make([]byte, 1<<20)
	var total int64
	for {
		na, ea := io.ReadFull(a, ba)
		nb, eb := io.ReadFull(b, bb)
		if na != nb || !bytes.Equal(ba[:na], bb[:nb]) {
			return total, io.ErrUnexpectedEOF
		}
		total += int64(na)
		if ea != nil || eb != nil {
			if (ea == io.EOF || ea == io.ErrUnexpectedEOF) && (eb == io.EOF || eb == io.ErrUnexpectedEOF) {
				return total, nil
			}
			return total, io.ErrUnexpectedEOF
		}
	}
}

func random(n int) []byte {
	b := make([]byte, n)
	rand.Read(b)
	return b
}
