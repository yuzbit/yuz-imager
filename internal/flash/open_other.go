//go:build !darwin && !windows

package flash

import (
	"context"
	"errors"
)

// Windows and Linux come later.

func Open(ctx context.Context, device string) (Device, error) {
	return nil, errors.New("unsupported")
}

func KeepAwake() func() { return func() {} }
