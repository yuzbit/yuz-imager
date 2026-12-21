//go:build !darwin && !windows

package disk

import "context"

// Windows and Linux come later; until then no drive is offered.

func List(ctx context.Context, avoid ...string) ([]Drive, error) { return nil, ErrUnsupported }

func Recheck(ctx context.Context, want Drive, avoid ...string) error { return ErrUnsupported }

func Unmount(ctx context.Context, d Drive) error { return ErrUnsupported }

func Eject(ctx context.Context, d Drive) error { return ErrUnsupported }

func Exists(ctx context.Context, d Drive) bool { return false }
