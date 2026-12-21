//go:build imagetest && darwin

package disk

// Development builds (wails build -tags imagetest) also list attached disk images, so writing can be tried without a USB drive:
//
//	hdiutil attach -nomount ram://4194304
func init() { allowImages = true }
