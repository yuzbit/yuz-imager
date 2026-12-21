//go:build imagetest

package windows

import (
	"os"
	"strconv"
)

// YUZ_WIN_SPLIT_MB lowers the FAT32 limit and the part size, so a test image a few hundred MB large is split.
func init() {
	if mb, err := strconv.ParseInt(os.Getenv("YUZ_WIN_SPLIT_MB"), 10, 64); err == nil && mb > 0 {
		maxFile = mb << 20
		partMiB = mb / 2
	}
}
