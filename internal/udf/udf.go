// Package udf reads the file tree of a UDF disc image (ECMA-167, as UDF 1.02 to 2.01 use it), the file system of
// Microsoft's Windows ISOs; their ISO 9660 side holds only a README. It is read-only and needs no mounting, so a
// Windows ISO can be looked into without administrator rights. Metadata partitions (UDF 2.50 and later) and
// virtual or sparable partition maps are not supported: Windows ISOs don't use them.
package udf

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path"
	"sort"
	"strings"
	"time"
	"unicode/utf16"
)

// ErrNotUDF means the image has no UDF file system this package reads.
var ErrNotUDF = errors.New("no UDF file system")

const (
	sector   = 2048 // the anchor is found in 2048-byte sectors, as on every optical disc image
	maxDepth = 64
)

const (
	tagAnchor       = 2
	tagPartition    = 5
	tagLogicalVol   = 6
	tagTerminating  = 8
	tagFileSet      = 256
	tagFileID       = 257
	tagAllocExtent  = 258
	tagFileEntry    = 261
	tagExtFileEntry = 266
)

// FS is a UDF file system; it implements fs.FS, fs.ReadDirFS and fs.StatFS. Names are matched exactly.
type FS struct {
	r         io.ReaderAt
	block     int64
	partStart int64 // in blocks
	root      *node
}

type extent struct {
	off, len int64 // bytes in the image; off < 0 means unrecorded (reads as zeros)
}

type node struct {
	name     string
	dir      bool
	size     int64
	modTime  time.Time
	extents  []extent
	embedded []byte // data stored in the file entry itself
	children []*node
	loaded   bool
	depth    int
	icb      int64 // the file entry's byte offset, for loading a directory's children lazily
}

// Open reads the volume structure of a UDF image.
func Open(r io.ReaderAt) (*FS, error) {
	avdp := make([]byte, sector)
	if _, err := r.ReadAt(avdp, 256*sector); err != nil {
		return nil, ErrNotUDF
	}
	if tagID(avdp) != tagAnchor || !checkTag(avdp) {
		return nil, ErrNotUDF
	}
	le := binary.LittleEndian
	vdsLen, vdsLoc := int64(le.Uint32(avdp[16:])), int64(le.Uint32(avdp[20:]))
	f := &FS{r: r}
	var fsdLBN uint32
	havePart, haveLV := false, false
	for i := int64(0); i*sector < vdsLen && i < 256; i++ {
		d := make([]byte, sector)
		if _, err := r.ReadAt(d, (vdsLoc+i)*sector); err != nil {
			return nil, err
		}
		if !checkTag(d) {
			continue
		}
		switch tagID(d) {
		case tagPartition:
			if !havePart {
				f.partStart, havePart = int64(le.Uint32(d[188:])), true
			}
		case tagLogicalVol:
			if haveLV {
				continue
			}
			f.block = int64(le.Uint32(d[212:]))
			fsdLBN = le.Uint32(d[248+4:]) // LogicalVolumeContentsUse: long_ad of the file set descriptor
			nMaps := le.Uint32(d[268:])
			if nMaps != 1 || d[440] != 1 { // one type 1 (physical) partition map
				return nil, fmt.Errorf("%w: unsupported partition maps", ErrNotUDF)
			}
			haveLV = true
		}
		if tagID(d) == tagTerminating {
			break
		}
	}
	if !havePart || !haveLV || f.block < 512 || f.block > 65536 {
		return nil, ErrNotUDF
	}
	fsd, err := f.readBlock(int64(fsdLBN))
	if err != nil {
		return nil, err
	}
	if tagID(fsd) != tagFileSet || !checkTag(fsd) {
		return nil, fmt.Errorf("%w: no file set descriptor", ErrNotUDF)
	}
	root, err := f.entry(f.lbnOffset(int64(le.Uint32(fsd[400+4:]))), "", 0)
	if err != nil {
		return nil, err
	}
	if !root.dir {
		return nil, fmt.Errorf("%w: root is not a directory", ErrNotUDF)
	}
	f.root = root
	return f, nil
}

func tagID(b []byte) uint16 { return binary.LittleEndian.Uint16(b) }

// checkTag checks a descriptor tag's checksum: the sum of its bytes but the checksum itself.
func checkTag(b []byte) bool {
	var sum byte
	for i := 0; i < 16; i++ {
		if i != 4 {
			sum += b[i]
		}
	}
	return sum == b[4]
}

func (f *FS) lbnOffset(lbn int64) int64 { return (f.partStart + lbn) * f.block }

func (f *FS) readBlock(lbn int64) ([]byte, error) {
	b := make([]byte, f.block)
	_, err := f.r.ReadAt(b, f.lbnOffset(lbn))
	return b, err
}

// entry reads a (extended) file entry at byte offset off.
func (f *FS) entry(off int64, name string, depth int) (*node, error) {
	b := make([]byte, f.block)
	if _, err := f.r.ReadAt(b, off); err != nil {
		return nil, err
	}
	if !checkTag(b) {
		return nil, fmt.Errorf("bad file entry for %q", name)
	}
	le := binary.LittleEndian
	var eaLen, adLen uint32
	var base int
	var mtime []byte
	switch tagID(b) {
	case tagFileEntry:
		eaLen, adLen, base, mtime = le.Uint32(b[168:]), le.Uint32(b[172:]), 176, b[84:96]
	case tagExtFileEntry:
		eaLen, adLen, base, mtime = le.Uint32(b[208:]), le.Uint32(b[212:]), 216, b[92:104]
	default:
		return nil, fmt.Errorf("not a file entry for %q (tag %d)", name, tagID(b))
	}
	if int64(base)+int64(eaLen)+int64(adLen) > f.block {
		return nil, fmt.Errorf("file entry for %q overflows", name)
	}
	fileType := b[27]
	n := &node{name: name, dir: fileType == 4, size: int64(le.Uint64(b[56:])), modTime: timestamp(mtime), depth: depth, icb: off}
	if fileType != 4 && fileType != 5 {
		n.dir = false // anything else (links, devices) is listed as an empty file and skipped by callers
	}
	ads := b[base+int(eaLen) : base+int(eaLen)+int(adLen)]
	switch le.Uint16(b[34:]) & 7 {
	case 0:
		err := f.extents(n, ads, 8)
		if err != nil {
			return nil, err
		}
	case 1:
		if err := f.extents(n, ads, 16); err != nil {
			return nil, err
		}
	case 3:
		n.embedded = append([]byte(nil), ads...)
		n.loaded = !n.dir
	default:
		return nil, fmt.Errorf("unsupported allocation descriptors for %q", name)
	}
	return n, nil
}

// extents reads short (8-byte) or long (16-byte) allocation descriptors, following continuation extents.
func (f *FS) extents(n *node, ads []byte, size int) error {
	le := binary.LittleEndian
	for hops := 0; hops < 1024; hops++ {
		next := int64(-1)
		for i := 0; i+size <= len(ads); i += size {
			l := le.Uint32(ads[i:])
			length, kind := int64(l&0x3FFFFFFF), l>>30
			if length == 0 {
				break
			}
			lbn := int64(le.Uint32(ads[i+4:]))
			if kind == 3 {
				next = lbn
				break
			}
			e := extent{off: f.lbnOffset(lbn), len: length}
			if kind != 0 {
				e.off = -1
			}
			n.extents = append(n.extents, e)
		}
		if next < 0 {
			return nil
		}
		b, err := f.readBlock(next)
		if err != nil {
			return err
		}
		if tagID(b) != tagAllocExtent || !checkTag(b) {
			return fmt.Errorf("bad allocation extent for %q", n.name)
		}
		l := int(le.Uint32(b[20:]))
		if 24+l > len(b) {
			return fmt.Errorf("bad allocation extent for %q", n.name)
		}
		ads = b[24 : 24+l]
	}
	return fmt.Errorf("too many allocation extents for %q", n.name)
}

// reader returns the node's data.
func (f *FS) reader(n *node) io.Reader {
	if n.embedded != nil {
		return strings.NewReader(string(n.embedded[:min(int64(len(n.embedded)), n.size)]))
	}
	var rs []io.Reader
	left := n.size
	for _, e := range n.extents {
		if left <= 0 {
			break
		}
		l := min(e.len, left)
		if e.off < 0 {
			rs = append(rs, io.LimitReader(zeros{}, l))
		} else {
			rs = append(rs, io.NewSectionReader(f.r, e.off, l))
		}
		left -= l
	}
	if left > 0 {
		rs = append(rs, io.LimitReader(zeros{}, left))
	}
	return io.MultiReader(rs...)
}

type zeros struct{}

func (zeros) Read(p []byte) (int, error) {
	clear(p)
	return len(p), nil
}

// load reads a directory's file identifiers.
func (f *FS) load(dir *node) error {
	if dir.loaded {
		return nil
	}
	if dir.depth > maxDepth {
		return errors.New("directories nested too deep")
	}
	if dir.size > 64<<20 {
		return errors.New("directory too large")
	}
	data, err := io.ReadAll(f.reader(dir))
	if err != nil {
		return err
	}
	le := binary.LittleEndian
	seen := map[string]bool{}
	for p := 0; p+38 <= len(data); {
		d := data[p:]
		if tagID(d) != tagFileID || !checkTag(d) {
			return fmt.Errorf("bad directory %q", dir.name)
		}
		chars, idLen, iuLen := d[18], int(d[19]), int(le.Uint16(d[36:]))
		total := (38 + iuLen + idLen + 3) &^ 3
		if 38+iuLen+idLen > len(d) {
			return fmt.Errorf("bad directory %q", dir.name)
		}
		p += total
		if chars&(1<<2|1<<3) != 0 { // deleted, or the parent
			continue
		}
		name := dstring(d[38+iuLen : 38+iuLen+idLen])
		if name == "" || name == "." || name == ".." || strings.ContainsAny(name, "/\x00") || seen[name] {
			continue
		}
		seen[name] = true
		icb := int64(le.Uint32(d[20+4:]))
		child, err := f.entry(f.lbnOffset(icb), name, dir.depth+1)
		if err != nil {
			return err
		}
		dir.children = append(dir.children, child)
	}
	sort.Slice(dir.children, func(a, b int) bool { return dir.children[a].name < dir.children[b].name })
	dir.loaded = true
	return nil
}

// dstring decodes an OSTA compressed unicode name: 8 bits or big-endian 16 bits a character.
func dstring(b []byte) string {
	if len(b) == 0 {
		return ""
	}
	switch b[0] {
	case 8, 254:
		r := make([]rune, len(b)-1)
		for i, c := range b[1:] {
			r[i] = rune(c)
		}
		return string(r)
	case 16, 255:
		u := make([]uint16, (len(b)-1)/2)
		for i := range u {
			u[i] = binary.BigEndian.Uint16(b[1+2*i:])
		}
		return string(utf16.Decode(u))
	}
	return ""
}

// timestamp decodes an ECMA-167 timestamp; only the date and time are used, not the zone.
func timestamp(b []byte) time.Time {
	le := binary.LittleEndian
	y := int(le.Uint16(b[2:]))
	if y == 0 {
		return time.Time{}
	}
	return time.Date(y, time.Month(b[4]), int(b[5]), int(b[6]), int(b[7]), int(b[8]), 0, time.UTC)
}

func (f *FS) lookup(op, name string) (*node, error) {
	if !fs.ValidPath(name) {
		return nil, &fs.PathError{Op: op, Path: name, Err: fs.ErrInvalid}
	}
	n := f.root
	if name == "." {
		return n, nil
	}
	for _, part := range strings.Split(name, "/") {
		if !n.dir {
			return nil, &fs.PathError{Op: op, Path: name, Err: fs.ErrNotExist}
		}
		if err := f.load(n); err != nil {
			return nil, &fs.PathError{Op: op, Path: name, Err: err}
		}
		var next *node
		for _, c := range n.children {
			if c.name == part {
				next = c
				break
			}
		}
		if next == nil {
			return nil, &fs.PathError{Op: op, Path: name, Err: fs.ErrNotExist}
		}
		n = next
	}
	return n, nil
}

// Open opens a file or directory.
func (f *FS) Open(name string) (fs.File, error) {
	n, err := f.lookup("open", name)
	if err != nil {
		return nil, err
	}
	if n.dir {
		if err := f.load(n); err != nil {
			return nil, &fs.PathError{Op: "open", Path: name, Err: err}
		}
		return &dirFile{info: info{n}, entries: entries(n)}, nil
	}
	return &file{info: info{n}, r: f.reader(n)}, nil
}

// ReadDir lists a directory, sorted by name.
func (f *FS) ReadDir(name string) ([]fs.DirEntry, error) {
	n, err := f.lookup("readdir", name)
	if err != nil {
		return nil, err
	}
	if !n.dir {
		return nil, &fs.PathError{Op: "readdir", Path: name, Err: errors.New("not a directory")}
	}
	if err := f.load(n); err != nil {
		return nil, &fs.PathError{Op: "readdir", Path: name, Err: err}
	}
	return entries(n), nil
}

// Stat describes a file or directory.
func (f *FS) Stat(name string) (fs.FileInfo, error) {
	n, err := f.lookup("stat", name)
	if err != nil {
		return nil, err
	}
	return info{n}, nil
}

func entries(n *node) []fs.DirEntry {
	out := make([]fs.DirEntry, len(n.children))
	for i, c := range n.children {
		out[i] = fs.FileInfoToDirEntry(info{c})
	}
	return out
}

type info struct{ n *node }

func (i info) Name() string {
	if i.n.name == "" {
		return "."
	}
	return path.Base(i.n.name)
}
func (i info) Size() int64 {
	if i.n.dir {
		return 0
	}
	return i.n.size
}
func (i info) Mode() fs.FileMode {
	if i.n.dir {
		return fs.ModeDir | 0o555
	}
	return 0o444
}
func (i info) ModTime() time.Time { return i.n.modTime }
func (i info) IsDir() bool        { return i.n.dir }
func (i info) Sys() any           { return nil }

type file struct {
	info
	r io.Reader
}

func (f *file) Stat() (fs.FileInfo, error) { return f.info, nil }
func (f *file) Read(p []byte) (int, error) { return f.r.Read(p) }
func (f *file) Close() error               { return nil }

type dirFile struct {
	info
	entries []fs.DirEntry
}

func (d *dirFile) Stat() (fs.FileInfo, error) { return d.info, nil }
func (d *dirFile) Read([]byte) (int, error)   { return 0, errors.New("is a directory") }
func (d *dirFile) Close() error               { return nil }
func (d *dirFile) ReadDir(n int) ([]fs.DirEntry, error) {
	if n <= 0 {
		out := d.entries
		d.entries = nil
		return out, nil
	}
	if len(d.entries) == 0 {
		return nil, io.EOF
	}
	n = min(n, len(d.entries))
	out := d.entries[:n]
	d.entries = d.entries[n:]
	return out, nil
}
