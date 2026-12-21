// Package flash writes an image to a raw drive and reads it back to verify it.
package flash

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"syscall"
	"time"
)

// Block is the write size: large and a multiple of every sector size in use.
const Block = 4 << 20

// sector is what the last block is padded to; raw devices only take whole sectors.
const sector = 4096

// Error codes the UI translates.
var (
	ErrAuth          = errors.New("auth")
	ErrTooSmall      = errors.New("too_small")
	ErrSourceChanged = errors.New("source_changed")
	ErrVerify        = errors.New("verify")
	ErrIO            = errors.New("io")
)

// Device is an open drive, as Open returns it.
type Device interface {
	io.ReaderAt
	io.WriterAt
	io.Closer
}

// Progress reports bytes done out of total.
type Progress func(done, total int64)

// Write copies src to dst from offset 0 and returns the sha256 of what was read from src.
// The last block is padded with zeros to a whole sector. want, when set, is the checksum src must have;
// if it doesn't match, the write still completes but ErrSourceChanged is returned so the result isn't trusted.
func Write(ctx context.Context, src *os.File, dst io.WriterAt, size int64, want string, progress Progress) (string, error) {
	buf := make([]byte, Block)
	h := sha256.New()
	var off int64
	last := time.Time{}
	for off < size {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		n := int64(Block)
		if size-off < n {
			n = size - off
		}
		if _, err := io.ReadFull(src, buf[:n]); err != nil {
			return "", ErrSourceChanged
		}
		h.Write(buf[:n])
		w := pad(n)
		clear(buf[n:w])
		if _, err := dst.WriteAt(buf[:w], off); err != nil {
			return "", errors.Join(ErrIO, err)
		}
		off += n
		if progress != nil && (time.Since(last) > 100*time.Millisecond || off == size) {
			last = time.Now()
			progress(off, size)
		}
	}
	if s, ok := dst.(interface{ Sync() error }); ok {
		// raw devices are unbuffered and may not support fsync (ENOTTY); that is fine
		if err := s.Sync(); err != nil && !errors.Is(err, syscall.ENOTTY) && !errors.Is(err, syscall.EINVAL) {
			return "", errors.Join(ErrIO, err)
		}
	}
	sum := hex.EncodeToString(h.Sum(nil))
	if want != "" && sum != want {
		return sum, ErrSourceChanged
	}
	return sum, nil
}

// Verify reads size bytes back from dst and checks they hash to want.
func Verify(ctx context.Context, dst io.ReaderAt, size int64, want string, progress Progress) error {
	buf := make([]byte, Block)
	h := sha256.New()
	var off int64
	last := time.Time{}
	for off < size {
		if err := ctx.Err(); err != nil {
			return err
		}
		n := int64(Block)
		if size-off < n {
			n = size - off
		}
		w := pad(n)
		if _, err := dst.ReadAt(buf[:w], off); err != nil && !(errors.Is(err, io.EOF) && off+n == size) {
			return errors.Join(ErrIO, err)
		}
		h.Write(buf[:n])
		off += n
		if progress != nil && (time.Since(last) > 100*time.Millisecond || off == size) {
			last = time.Now()
			progress(off, size)
		}
	}
	if hex.EncodeToString(h.Sum(nil)) != want {
		return ErrVerify
	}
	return nil
}

func pad(n int64) int64 { return (n + sector - 1) / sector * sector }
