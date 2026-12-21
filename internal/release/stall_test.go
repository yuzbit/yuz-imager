package release

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"
)

// A server that sends a little and then goes quiet must not freeze the download: it ends as offline.
func TestStalledDownload(t *testing.T) {
	old := stall
	stall = 300 * time.Millisecond
	defer func() { stall = old }()
	done := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", "1000")
		w.Write(make([]byte, 100))
		w.(http.Flusher).Flush()
		<-done
	}))
	defer srv.Close()
	defer close(done) // runs first, so the handler returns before the server closes
	f := File{URL: srv.URL, Name: "x.iso", Size: 1000, SHA256: "00"}
	start := time.Now()
	err := f.fetch(context.Background(), filepath.Join(t.TempDir(), "x.part"), nil)
	if !errors.Is(err, ErrOffline) {
		t.Fatalf("got %v, want offline", err)
	}
	if time.Since(start) > 3*time.Second {
		t.Fatalf("took %v", time.Since(start))
	}
}
