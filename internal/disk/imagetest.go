//go:build imagetest && (darwin || windows)

package disk

// Development builds (wails build -tags imagetest) also list disk images, so writing can be tried without a USB
// drive. On a Mac, an attached disk image or RAM disk:
//
//	hdiutil attach -nomount ram://4194304
//
// On Windows, an attached VHD (Disk Management → Action → Create VHD, or diskpart create vdisk / attach vdisk).
func init() { allowImages = true }
