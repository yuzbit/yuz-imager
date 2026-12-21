//go:build !darwin

package flash

import (
	"context"
	"errors"
	"os"
)

// Windows and Linux come later.

func Open(ctx context.Context, device string) (*os.File, error) {
	return nil, errors.New("unsupported")
}

func KeepAwake() func() { return func() {} }
