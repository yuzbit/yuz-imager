// Package fat32 writes an empty FAT32 file system of any size up to 2 TiB. Windows' own format refuses FAT32 on
// volumes over 32 GB, but the file system itself has no such limit and every UEFI firmware reads it; this does what
// Ridgecrop's fat32format (which Rufus also uses) does, following Microsoft's FAT specification.
package fat32

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"strings"
)

const (
	reserved    = 32 // sectors before the first FAT, rounded up below so the data area is cluster-aligned
	numFATs     = 2
	minClusters = 65525      // fewer clusters would make it FAT16 by definition
	maxClusters = 0x0FFFFFF5 // above this the entries would be reserved values
)

// Layout is where everything lies, in sectors from the start of the partition.
type Layout struct {
	SectorSize        int
	Sectors           uint32 // in the partition
	SectorsPerCluster uint32
	Reserved          uint32
	FATSize           uint32 // sectors per FAT
	Clusters          uint32
}

// DataStart is the first sector of cluster 2, the root directory.
func (l Layout) DataStart() uint32 { return l.Reserved + numFATs*l.FATSize }

// clusterBytes follows Microsoft's defaults, which keep the FAT small without wasting much space per file.
func clusterBytes(size int64) int {
	switch {
	case size <= 260<<20:
		return 512
	case size <= 8<<30:
		return 4 << 10
	case size <= 16<<30:
		return 8 << 10
	case size <= 32<<30:
		return 16 << 10
	default:
		return 32 << 10
	}
}

// Plan works out the layout for a partition of size bytes.
func Plan(size int64, sectorSize int) (Layout, error) {
	if sectorSize < 512 || sectorSize&(sectorSize-1) != 0 {
		return Layout{}, fmt.Errorf("bad sector size %d", sectorSize)
	}
	ts := uint64(size) / uint64(sectorSize)
	if ts > 0xFFFFFFFF {
		return Layout{}, errors.New("partition too large for FAT32")
	}
	spc := uint64(clusterBytes(size) / sectorSize)
	if spc == 0 {
		spc = 1
	}
	// FAT size from Microsoft's formula (each cluster needs 4 bytes in each FAT), grown until it also covers the two
	// reserved entries; the reserved area is grown so the data area starts on a cluster boundary
	fat := 4*(ts-reserved)/(spc*uint64(sectorSize)+4*numFATs) + 1
	var res, clusters uint64
	for {
		res = reserved
		for (res+numFATs*fat)%spc != 0 {
			res++
		}
		if ts < res+numFATs*fat+spc {
			return Layout{}, errors.New("partition too small for FAT32")
		}
		clusters = (ts - res - numFATs*fat) / spc
		if (clusters+2)*4 <= fat*uint64(sectorSize) {
			break
		}
		fat++
	}
	if clusters < minClusters || clusters >= maxClusters || res > 0xFFFF {
		return Layout{}, fmt.Errorf("no FAT32 layout for %d bytes (%d clusters)", size, clusters)
	}
	return Layout{SectorSize: sectorSize, Sectors: uint32(ts), SectorsPerCluster: uint32(spc), Reserved: uint32(res),
		FATSize: uint32(fat), Clusters: uint32(clusters)}, nil
}

// Format writes the file system to w, the partition (offset 0 is its first sector). hidden is the partition's
// first sector on the disk; label is at most 11 characters. Every write is whole sectors at a sector offset.
func Format(w io.WriterAt, size int64, sectorSize int, hidden uint32, label string, volumeID uint32) (Layout, error) {
	l, err := Plan(size, sectorSize)
	if err != nil {
		return l, err
	}
	ss := int64(sectorSize)
	// clear the reserved area, both FATs and the root directory's cluster
	if err := zero(w, 0, int64(l.DataStart()+l.SectorsPerCluster)*ss); err != nil {
		return l, err
	}
	boot := bootSector(l, hidden, label, volumeID)
	info := fsInfo(l)
	for _, at := range []int64{0, 6} { // the boot sectors and their backup
		if _, err := w.WriteAt(boot, at*ss); err != nil {
			return l, err
		}
		if _, err := w.WriteAt(info, (at+1)*ss); err != nil {
			return l, err
		}
	}
	// the first FAT sector of each FAT: the media byte, the clean-shutdown entry and the root directory's one cluster
	fat := make([]byte, ss)
	binary.LittleEndian.PutUint32(fat[0:], 0x0FFFFFF8)
	binary.LittleEndian.PutUint32(fat[4:], 0x0FFFFFFF)
	binary.LittleEndian.PutUint32(fat[8:], 0x0FFFFFFF)
	for i := uint32(0); i < numFATs; i++ {
		if _, err := w.WriteAt(fat, int64(l.Reserved+i*l.FATSize)*ss); err != nil {
			return l, err
		}
	}
	// the root directory holds the volume label
	root := make([]byte, ss)
	copy(root, padLabel(label))
	root[11] = 0x08
	if _, err := w.WriteAt(root, int64(l.DataStart())*ss); err != nil {
		return l, err
	}
	return l, nil
}

func padLabel(label string) []byte {
	b := []byte(strings.ToUpper(label) + strings.Repeat(" ", 11))
	return b[:11]
}

func bootSector(l Layout, hidden uint32, label string, volumeID uint32) []byte {
	b := make([]byte, l.SectorSize)
	le := binary.LittleEndian
	copy(b, []byte{0xEB, 0x58, 0x90})
	copy(b[3:], "MSWIN4.1")
	le.PutUint16(b[11:], uint16(l.SectorSize))
	b[13] = byte(l.SectorsPerCluster)
	le.PutUint16(b[14:], uint16(l.Reserved))
	b[16] = numFATs
	b[21] = 0xF8             // fixed media
	le.PutUint16(b[24:], 63) // sectors per track and heads: only for BIOS CHS, unused by UEFI
	le.PutUint16(b[26:], 255)
	le.PutUint32(b[28:], hidden)
	le.PutUint32(b[32:], l.Sectors)
	le.PutUint32(b[36:], l.FATSize)
	le.PutUint32(b[44:], 2) // root directory cluster
	le.PutUint16(b[48:], 1) // FSInfo sector
	le.PutUint16(b[50:], 6) // backup boot sector
	b[64] = 0x80
	b[66] = 0x29
	le.PutUint32(b[67:], volumeID)
	copy(b[71:], padLabel(label))
	copy(b[82:], "FAT32   ")
	// this file system isn't meant to start a BIOS computer: the boot code just halts
	copy(b[90:], []byte{0xF4, 0xEB, 0xFD})
	b[510], b[511] = 0x55, 0xAA
	return b
}

func fsInfo(l Layout) []byte {
	b := make([]byte, l.SectorSize)
	le := binary.LittleEndian
	le.PutUint32(b[0:], 0x41615252)
	le.PutUint32(b[484:], 0x61417272)
	le.PutUint32(b[488:], l.Clusters-1) // free: all but the root directory's
	le.PutUint32(b[492:], 3)            // next free cluster
	le.PutUint32(b[508:], 0xAA550000)
	return b
}

// zero writes zeros over [off, off+n) in 1 MiB pieces.
func zero(w io.WriterAt, off, n int64) error {
	buf := make([]byte, 1<<20)
	for n > 0 {
		k := int64(len(buf))
		if n < k {
			k = n
		}
		if _, err := w.WriteAt(buf[:k], off); err != nil {
			return err
		}
		off, n = off+k, n-k
	}
	return nil
}
