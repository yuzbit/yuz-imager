//go:build !darwin && !windows

package windows

import (
	"context"
	"errors"
	"os/exec"
)

var errUnsupported = errors.New("unsupported")

// Inspect is only implemented on macOS and Windows.
func Inspect(ctx context.Context, iso string) (*Image, error) { return nil, ErrNotWindows }

// Write is only implemented on macOS and Windows.
func Write(ctx context.Context, iso string, im *Image, wholeDisk, wimlib string, progress Progress) (string, error) {
	return "", errUnsupported
}

func hideWindow(*exec.Cmd) {}
