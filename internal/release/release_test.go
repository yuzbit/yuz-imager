package release

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"testing"
)

func TestBadSignature(t *testing.T) {
	s := Signed{Manifest: `{"app":"yuz-imager"}`, Signature: "AAAA"}
	if _, err := s.Verify(Self); !errors.Is(err, ErrBadSignature) {
		t.Fatalf("got %v, want bad signature", err)
	}
}

func TestSafeName(t *testing.T) {
	for n, want := range map[string]bool{"a.iso": true, "../a.iso": false, "a/b.iso": false, "": false, "..": false, `a\b`: false} {
		if safeName(n) != want {
			t.Errorf("safeName(%q) != %v", n, want)
		}
	}
}

func TestBuildOf(t *testing.T) {
	for v, want := range map[string]int64{"0.7.1": 7001, "0.1.0": 1000, "1.2.3": 1002003, "1.0": 0, "x": 0} {
		if got := BuildOf(v); got != want {
			t.Errorf("BuildOf(%q) = %d, want %d", v, got, want)
		}
	}
}

const sampleCatalog = `{"systems":[
 {"id":"a","name":"A","images":[
   {"id":"a1","title":"A 1","url":"https://x/a1.iso","name":"a1.iso","size":10,"sha256":"%[1]s"},
   {"id":"a1","title":"duplicate","url":"https://x/b.iso","name":"b.iso","size":10,"sha256":"%[1]s"},
   {"id":"a2","title":"plain http","url":"http://x/a2.iso","name":"a2.iso","size":10,"sha256":"%[1]s"},
   {"id":"a3","title":"bad name","url":"https://x/a3.iso","name":"../a3.iso","size":10,"sha256":"%[1]s"}]},
 {"id":"b","name":"B","images":[]}]}`

func TestParseCatalog(t *testing.T) {
	h := hex.EncodeToString(make([]byte, 32))
	data := []byte(fmt.Sprintf(sampleCatalog, h))
	sum := sha256.Sum256(data)
	f := File{Size: int64(len(data)), SHA256: hex.EncodeToString(sum[:])}
	c, err := parseCatalog(data, f)
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Systems) != 1 || len(c.Systems[0].Images) != 1 || c.Systems[0].Images[0].ID != "a1" {
		t.Fatalf("clean kept the wrong things: %+v", c.Systems)
	}
	if _, ok := c.Find("a1"); !ok {
		t.Fatal("Find a1")
	}
	f.Size++
	if _, err := parseCatalog(data, f); !errors.Is(err, ErrChecksum) {
		t.Fatalf("a list that isn't the signed file must be refused, got %v", err)
	}
}

// With IMAGER_ONLINE=1: the published list loads and verifies.
func TestLiveCatalog(t *testing.T) {
	if os.Getenv("IMAGER_ONLINE") == "" {
		t.Skip("set IMAGER_ONLINE=1")
	}
	c, offline, err := LoadCatalog(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("offline=%v systems=%d", offline, len(c.Systems))
}
