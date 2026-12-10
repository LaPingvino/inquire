// Package cfb reads a Compound File Binary file ([MS-CFB]), the
// container of the legacy Office formats (Word .doc, Excel .xls, …): a
// little file system of storages and streams in fixed-size sectors.
// Reading only; enough for finding a stream by name.
package cfb

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"unicode/utf16"
)

// Signature is a compound file's first eight bytes.
var Signature = []byte{0xD0, 0xCF, 0x11, 0xE0, 0xA1, 0xB1, 0x1A, 0xE1}

// ErrNotCFB is the error for a file that is no compound file.
var ErrNotCFB = errors.New("not a compound file (no OLE2 signature)")

// special sector numbers
const (
	endOfChain = 0xFFFFFFFE
	freeSect   = 0xFFFFFFFF
	maxSect    = 0xFFFFFFFA
)

// Entry is a directory entry: a storage or a stream.
type Entry struct {
	Name  string
	Type  byte // 1 storage, 2 stream, 5 root
	Start uint32
	Size  uint64
}

// File is an opened compound file.
type File struct {
	data       []byte
	sectorSize int
	fat        []uint32
	miniFAT    []uint32
	miniStream []byte
	miniCutoff uint64
	Entries    []Entry
}

// Open reads a compound file whole.
func Open(r io.ReaderAt, size int64) (*File, error) {
	data, err := io.ReadAll(io.NewSectionReader(r, 0, size))
	if err != nil {
		return nil, err
	}
	return Parse(data)
}

// Parse reads a compound file from its bytes.
func Parse(data []byte) (*File, error) {
	if len(data) < 512 || !bytes.Equal(data[:8], Signature) {
		return nil, ErrNotCFB
	}
	le := binary.LittleEndian
	shift := le.Uint16(data[0x1E:])
	if shift != 9 && shift != 12 {
		return nil, fmt.Errorf("cfb: sector shift %d", shift)
	}
	f := &File{data: data, sectorSize: 1 << shift, miniCutoff: uint64(le.Uint32(data[0x38:]))}
	if err := f.readFAT(); err != nil {
		return nil, err
	}
	dir, err := f.chain(le.Uint32(data[0x30:]), 0)
	if err != nil {
		return nil, fmt.Errorf("cfb: directory: %w", err)
	}
	f.readDir(dir)
	if len(f.Entries) == 0 || f.Entries[0].Type != 5 {
		return nil, errors.New("cfb: no root entry")
	}
	if n := le.Uint32(data[0x40:]); n > 0 {
		mf, merr := f.chain(le.Uint32(data[0x3C:]), 0)
		if merr != nil {
			return nil, fmt.Errorf("cfb: mini FAT: %w", merr)
		}
		f.miniFAT = words(mf)
	}
	root := f.Entries[0]
	if root.Size > 0 {
		if f.miniStream, err = f.chain(root.Start, root.Size); err != nil {
			return nil, fmt.Errorf("cfb: mini stream: %w", err)
		}
	}
	return f, nil
}

func words(b []byte) []uint32 {
	out := make([]uint32, len(b)/4)
	for i := range out {
		out[i] = binary.LittleEndian.Uint32(b[i*4:])
	}
	return out
}

// sector is sector n's bytes (nil when outside the file).
func (f *File) sector(n uint32) []byte {
	off := (int64(n) + 1) * int64(f.sectorSize)
	if n > maxSect || off+int64(f.sectorSize) > int64(len(f.data)) {
		if off < int64(len(f.data)) && n <= maxSect { // a short last sector
			return f.data[off:]
		}
		return nil
	}
	return f.data[off : off+int64(f.sectorSize)]
}

// readFAT gathers the FAT's sectors from the header's DIFAT and the
// DIFAT sectors after it.
func (f *File) readFAT() error {
	le := binary.LittleEndian
	var fatSectors []uint32
	for i := 0; i < 109; i++ {
		if s := le.Uint32(f.data[0x4C+i*4:]); s <= maxSect {
			fatSectors = append(fatSectors, s)
		}
	}
	next, count := le.Uint32(f.data[0x44:]), le.Uint32(f.data[0x48:])
	per := f.sectorSize/4 - 1
	for i := uint32(0); i < count && next <= maxSect; i++ {
		sec := f.sector(next)
		if sec == nil {
			return errors.New("cfb: DIFAT sector outside the file")
		}
		for j := 0; j < per; j++ {
			if s := le.Uint32(sec[j*4:]); s <= maxSect {
				fatSectors = append(fatSectors, s)
			}
		}
		next = le.Uint32(sec[per*4:])
	}
	for _, s := range fatSectors {
		sec := f.sector(s)
		if sec == nil {
			return errors.New("cfb: FAT sector outside the file")
		}
		f.fat = append(f.fat, words(sec)...)
	}
	return nil
}

// chain is the bytes of the sector chain from start, cut to size (0: whole).
func (f *File) chain(start uint32, size uint64) ([]byte, error) {
	var out []byte
	seen := map[uint32]bool{}
	for s := start; s != endOfChain && s != freeSect; {
		if seen[s] || int(s) >= len(f.fat) {
			return nil, errors.New("broken sector chain")
		}
		seen[s] = true
		sec := f.sector(s)
		if sec == nil {
			return nil, errors.New("sector outside the file")
		}
		out = append(out, sec...)
		if size > 0 && uint64(len(out)) >= size {
			break
		}
		s = f.fat[s]
	}
	if size > 0 {
		if uint64(len(out)) < size {
			return nil, errors.New("stream shorter than its size")
		}
		out = out[:size]
	}
	return out, nil
}

// miniChain is a small stream's bytes from the mini stream.
func (f *File) miniChain(start uint32, size uint64) ([]byte, error) {
	out := make([]byte, 0, size)
	seen := map[uint32]bool{}
	for s := start; s != endOfChain && uint64(len(out)) < size; {
		if seen[s] || int(s) >= len(f.miniFAT) {
			return nil, errors.New("broken mini sector chain")
		}
		seen[s] = true
		off := int(s) * 64
		if off+64 > len(f.miniStream) {
			return nil, errors.New("mini sector outside the mini stream")
		}
		out = append(out, f.miniStream[off:off+64]...)
		s = f.miniFAT[s]
	}
	if uint64(len(out)) < size {
		return nil, errors.New("stream shorter than its size")
	}
	return out[:size], nil
}

func (f *File) readDir(dir []byte) {
	le := binary.LittleEndian
	for off := 0; off+128 <= len(dir); off += 128 {
		e := dir[off : off+128]
		n := int(le.Uint16(e[64:]))
		if n < 2 || n > 64 {
			f.Entries = append(f.Entries, Entry{})
			continue
		}
		u := make([]uint16, n/2-1)
		for i := range u {
			u[i] = le.Uint16(e[i*2:])
		}
		size := le.Uint64(e[120:])
		if f.sectorSize == 512 {
			size &= 0xFFFFFFFF
		}
		f.Entries = append(f.Entries, Entry{Name: string(utf16.Decode(u)), Type: e[66], Start: le.Uint32(e[116:]), Size: size})
	}
}

// Stream is the first stream of a name (case as written).
func (f *File) Stream(name string) ([]byte, error) {
	for _, e := range f.Entries {
		if e.Type != 2 || e.Name != name {
			continue
		}
		if e.Size < f.miniCutoff {
			return f.miniChain(e.Start, e.Size)
		}
		return f.chain(e.Start, e.Size)
	}
	return nil, fmt.Errorf("cfb: no stream %q", name)
}

// Has reports whether there is a stream of a name.
func (f *File) Has(name string) bool {
	for _, e := range f.Entries {
		if e.Type == 2 && e.Name == name {
			return true
		}
	}
	return false
}
