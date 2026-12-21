// Package disk lists the drives an image may be written to. Only removable external USB and SD drives are offered;
// internal disks, the disk the system runs from and the disk holding the source image never appear.
package disk

import "errors"

// Drive is one whole disk that can be written to.
type Drive struct {
	ID     string `json:"id"`     // system name, such as disk4
	Device string `json:"device"` // the node to write, such as /dev/rdisk4
	Name   string `json:"name"`   // model shown to the user
	Size   int64  `json:"size"`   // bytes
	Bus    string `json:"bus"`    // USB, SD
}

// Same says whether two readings describe the same physical drive, used to make sure the drive the user picked
// is still the one at that node when writing starts.
func (d Drive) Same(o Drive) bool {
	return d.ID == o.ID && d.Device == o.Device && d.Name == o.Name && d.Size == o.Size && d.Bus == o.Bus
}

// Error codes the UI translates.
var (
	ErrUnsupported = errors.New("unsupported")
	ErrGone        = errors.New("unplugged")
	ErrChanged     = errors.New("changed")
	ErrBusy        = errors.New("busy")
)
