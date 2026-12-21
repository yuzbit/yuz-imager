package release

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// A gzipped image followed by a signature (as OpenWrt publishes it) unpacks to exactly the image.
func TestGunzip(t *testing.T) {
	img := bytes.Repeat([]byte("yuz imager "), 5000)
	var b bytes.Buffer
	zw := gzip.NewWriter(&b)
	zw.Write(img)
	zw.Close()
	b.WriteString("trailing signature bytes")
	gz := filepath.Join(t.TempDir(), "x.img.gz")
	if err := os.WriteFile(gz, b.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	path, sum, err := decompress(context.Background(), gz, "gzip", int64(len(img)), nil)
	if err != nil {
		t.Fatal(err)
	}
	want := sha256.Sum256(img)
	if sum != hex.EncodeToString(want[:]) || filepath.Base(path) != "x.img" {
		t.Fatalf("got %s %s", path, sum)
	}
	// a size that doesn't match the catalog is refused
	os.Remove(path)
	if _, _, err := decompress(context.Background(), gz, "gzip", int64(len(img))-1, nil); !errors.Is(err, ErrChecksum) {
		t.Fatalf("want checksum error, got %v", err)
	}
}

func TestBunzip(t *testing.T) {
	// "hello\n" compressed with bzip2 -9
	data := []byte{0x42, 0x5a, 0x68, 0x39, 0x31, 0x41, 0x59, 0x26, 0x53, 0x59, 0xc1, 0xc0, 0x80, 0xe2, 0x00, 0x00,
		0x01, 0x41, 0x00, 0x00, 0x10, 0x02, 0x44, 0xa0, 0x00, 0x30, 0xcd, 0x00, 0xc3, 0x46, 0x29, 0x97, 0x17, 0x72,
		0x45, 0x38, 0x50, 0x90, 0xc1, 0xc0, 0x80, 0xe2}
	bz := filepath.Join(t.TempDir(), "x.img.bz2")
	if err := os.WriteFile(bz, data, 0o644); err != nil {
		t.Fatal(err)
	}
	path, sum, err := decompress(context.Background(), bz, "bzip2", 6, nil)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(path)
	want := sha256.Sum256([]byte("hello\n"))
	if string(b) != "hello\n" || sum != hex.EncodeToString(want[:]) {
		t.Fatalf("got %q %s", b, sum)
	}
}
