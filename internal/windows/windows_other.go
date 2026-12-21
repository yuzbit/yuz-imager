//go:build !darwin

package windows

import (
	"context"
	"errors"
)

var errUnsupported = errors.New("unsupported")

// Inspect is only implemented on macOS.
func Inspect(ctx context.Context, iso string) (*Image, error) { return nil, ErrNotWindows }

// Write is only implemented on macOS.
func Write(ctx context.Context, iso string, im *Image, wholeDisk, wimlib string, progress Progress) (string, error) {
	return "", errUnsupported
}
