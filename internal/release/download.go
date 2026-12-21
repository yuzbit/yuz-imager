package release

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// retries is how many times a download is tried, each going on from what the last one fetched.
const retries = 5

// Progress reports bytes done out of total.
type Progress func(done, total int64)

// CacheDir is where downloads are kept.
func CacheDir() (string, error) {
	d, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(d, "Yuz Imager"), nil
}

// Path is where a file is kept in the cache: one folder per sha256, so two files never share a place.
func (f File) Path() (string, error) {
	d, err := CacheDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(d, "images", strings.ToLower(f.SHA256)[:16], f.Name), nil
}

// Download makes sure the file is in the cache and matches its sha256, resuming a partial download.
// A file already in the cache is checked again rather than trusted.
func (f File) Download(ctx context.Context, check, fetch Progress) (string, error) {
	if !f.Valid() {
		return "", ErrNotFound
	}
	f.SHA256 = strings.ToLower(f.SHA256)
	path, err := f.Path()
	if err != nil {
		return "", err
	}
	if fi, err := os.Stat(path); err == nil && fi.Size() == f.Size {
		sum, err := HashFile(ctx, path, check)
		if err != nil {
			return "", err
		}
		if sum == f.SHA256 {
			return path, nil
		}
		_ = os.Remove(path)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return "", err
	}
	part := path + ".part"
	// a large download (Windows is 9 GB) may lose its connection on the way: it resumes from where it stopped,
	// a few times, before giving up
	for attempt := 1; ; attempt++ {
		err = f.fetch(ctx, part, fetch)
		if err == nil {
			break
		}
		if ctx.Err() != nil || !(errors.Is(err, ErrDownload) || errors.Is(err, ErrOffline)) || attempt == retries {
			return "", err
		}
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(time.Duration(attempt) * 2 * time.Second):
		}
	}
	return path, os.Rename(part, path)
}

func (f File) fetch(ctx context.Context, part string, progress Progress) error {
	out, err := os.OpenFile(part, os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return err
	}
	defer out.Close()
	have, _ := out.Seek(0, io.SeekEnd)
	if have > f.Size {
		have = 0
	}
	h := sha256.New()
	if have > 0 {
		// hash what is already there, then continue from its end
		if _, err := out.Seek(0, io.SeekStart); err != nil {
			return err
		}
		if _, err := io.CopyN(h, out, have); err != nil {
			return err
		}
	}
	// a connection that stops sending is given up after stall, so the progress never freezes for good
	outer := ctx
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	idle := time.AfterFunc(stall, cancel)
	defer idle.Stop()
	stalled := func(err error) error {
		if outer.Err() != nil {
			return outer.Err()
		}
		if ctx.Err() != nil {
			return ErrOffline
		}
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, f.URL, nil)
	if err != nil {
		return err
	}
	if have > 0 {
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-", have))
	}
	res, err := client.Do(req)
	if err != nil {
		return stalled(ErrOffline)
	}
	defer res.Body.Close()
	switch {
	case have > 0 && res.StatusCode == http.StatusPartialContent:
	case res.StatusCode == http.StatusOK:
		// the server sent the whole file: start over
		have = 0
		h.Reset()
	default:
		return fmt.Errorf("%w: status %d", ErrDownload, res.StatusCode)
	}
	if err := out.Truncate(have); err != nil {
		return err
	}
	if _, err := out.Seek(have, io.SeekStart); err != nil {
		return err
	}
	w := &counter{w: io.MultiWriter(out, h), done: have, total: f.Size, progress: progress}
	body := &resetReader{r: res.Body, t: idle}
	n, err := io.Copy(w, io.LimitReader(body, f.Size-have+1))
	if err != nil {
		return stalled(ErrDownload)
	}
	if have+n != f.Size || hex.EncodeToString(h.Sum(nil)) != f.SHA256 {
		_ = out.Truncate(0)
		return ErrChecksum
	}
	return out.Sync()
}

// HashFile returns the sha256 of a file as lowercase hex.
func HashFile(ctx context.Context, path string, progress Progress) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return "", err
	}
	h := sha256.New()
	w := &counter{w: h, total: fi.Size(), progress: progress}
	if _, err := io.Copy(w, &ctxReader{ctx: ctx, r: f}); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

type counter struct {
	w           io.Writer
	done, total int64
	progress    Progress
	last        time.Time
}

func (c *counter) Write(p []byte) (int, error) {
	n, err := c.w.Write(p)
	c.done += int64(n)
	if c.progress != nil && (time.Since(c.last) > 100*time.Millisecond || c.done == c.total) {
		c.last = time.Now()
		c.progress(c.done, c.total)
	}
	return n, err
}

type ctxReader struct {
	ctx context.Context
	r   io.Reader
}

func (c *ctxReader) Read(p []byte) (int, error) {
	if err := c.ctx.Err(); err != nil {
		return 0, err
	}
	return c.r.Read(p)
}

// stall is how long a download may go without receiving anything.
var stall = 30 * time.Second

// resetReader pushes the stall timer back each time data arrives.
type resetReader struct {
	r io.Reader
	t *time.Timer
}

func (r *resetReader) Read(p []byte) (int, error) {
	n, err := r.r.Read(p)
	if n > 0 {
		r.t.Reset(stall)
	}
	return n, err
}
