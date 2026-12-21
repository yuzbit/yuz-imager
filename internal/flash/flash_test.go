package flash

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func image(t *testing.T, size int) (*os.File, string) {
	t.Helper()
	b := make([]byte, size)
	rand.Read(b)
	p := filepath.Join(t.TempDir(), "src.img")
	if err := os.WriteFile(p, b, 0o644); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(p)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { f.Close() })
	s := sha256.Sum256(b)
	return f, hex.EncodeToString(s[:])
}

func TestWriteVerify(t *testing.T) {
	// not a multiple of the block or the sector, to cover padding
	size := Block*2 + 12345
	src, sum := image(t, size)
	dst, err := os.Create(filepath.Join(t.TempDir(), "dst"))
	if err != nil {
		t.Fatal(err)
	}
	defer dst.Close()
	var last int64
	got, err := Write(context.Background(), src, dst, int64(size), sum, func(d, _ int64) { last = d })
	if err != nil || got != sum || last != int64(size) {
		t.Fatalf("write: %v %s %d", err, got, last)
	}
	if err := Verify(context.Background(), dst, int64(size), sum, nil); err != nil {
		t.Fatalf("verify: %v", err)
	}
	// a flipped byte must be caught
	if _, err := dst.WriteAt([]byte{0}, Block+7); err != nil {
		t.Fatal(err)
	}
	if err := Verify(context.Background(), dst, int64(size), sum, nil); !errors.Is(err, ErrVerify) {
		t.Fatalf("want ErrVerify, got %v", err)
	}
}

func TestSourceChanged(t *testing.T) {
	src, _ := image(t, 10000)
	dst, _ := os.Create(filepath.Join(t.TempDir(), "dst"))
	defer dst.Close()
	if _, err := Write(context.Background(), src, dst, 10000, "00", nil); !errors.Is(err, ErrSourceChanged) {
		t.Fatalf("want ErrSourceChanged, got %v", err)
	}
}

func TestCancel(t *testing.T) {
	src, sum := image(t, Block*3)
	dst, _ := os.Create(filepath.Join(t.TempDir(), "dst"))
	defer dst.Close()
	ctx, cancel := context.WithCancel(context.Background())
	_, err := Write(ctx, src, dst, Block*3, sum, func(d, _ int64) { cancel() })
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("want canceled, got %v", err)
	}
}
