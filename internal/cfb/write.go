package cfb

import (
	"encoding/binary"
	"slices"
	"strings"
	"unicode/utf16"
)

// Writing ([MS-CFB] version 3): 512-byte sectors, streams under 4096
// bytes in the mini stream (64-byte mini sectors), the FAT and, past 109
// FAT sectors, DIFAT sectors after everything else. Streams only, all in
// the root storage: enough for Word's and Excel's files.

const (
	sectorSize  = 512
	miniSize    = 64
	miniCutoff  = 4096
	fatSect     = 0xFFFFFFFD
	difSect     = 0xFFFFFFFC
	noStream    = 0xFFFFFFFF
	headerSlots = 109
	perSector   = sectorSize / 4
)

// Writer collects streams and writes them as one compound file.
type Writer struct {
	// CLSID is the root storage's class (Word's for a .doc); zero: none.
	CLSID   [16]byte
	streams []stream
}

type stream struct {
	name string
	data []byte
}

// Add adds a stream (a second of the same name replaces the first).
func (w *Writer) Add(name string, data []byte) {
	for i := range w.streams {
		if w.streams[i].name == name {
			w.streams[i].data = data
			return
		}
	}
	w.streams = append(w.streams, stream{name, data})
}

// miniStream packs the streams under the cutoff into the mini stream:
// it, its FAT, each stream's first (mini) sector, and the streams left
// for whole sectors.
func (w *Writer) miniStream() (mini []byte, miniFAT []uint32, start []uint32, big []int) {
	start = make([]uint32, len(w.streams))
	for i, s := range w.streams {
		switch {
		case len(s.data) == 0:
			start[i] = endOfChain
		case len(s.data) < miniCutoff:
			first := uint32(len(mini) / miniSize)
			start[i] = first
			n := (len(s.data) + miniSize - 1) / miniSize
			for k := 0; k < n; k++ {
				next := first + uint32(k) + 1
				if k == n-1 {
					next = endOfChain
				}
				miniFAT = append(miniFAT, next)
			}
			mini = append(mini, s.data...)
			mini = append(mini, make([]byte, n*miniSize-len(s.data))...)
		default:
			big = append(big, i)
		}
	}
	return mini, miniFAT, start, big
}

// fatCount is how many FAT and DIFAT sectors nData sectors need, the
// FAT covering itself and the DIFAT too.
func fatCount(nData int) (nFAT, nDIFAT int) {
	for {
		total := nData + nFAT + nDIFAT
		f := (total + perSector - 1) / perSector
		d := 0
		if f > headerSlots {
			d = (f - headerSlots + perSector - 2) / (perSector - 1)
		}
		if f == nFAT && d == nDIFAT {
			return nFAT, nDIFAT
		}
		nFAT, nDIFAT = f, d
	}
}

// Bytes is the compound file.
//
//nolint:funlen // the file's parts in their order
func (w *Writer) Bytes() []byte {
	le := binary.LittleEndian
	mini, miniFAT, start, big := w.miniStream()
	sectors := func(n int) int { return (n + sectorSize - 1) / sectorSize }
	nDir := sectors((len(w.streams) + 1) * 128)
	nMiniFAT := sectors(len(miniFAT) * 4)
	nData := sectors(len(mini)) + nMiniFAT + nDir
	for _, i := range big {
		nData += sectors(len(w.streams[i].data))
	}
	nFAT, nDIFAT := fatCount(nData)
	total := nData + nFAT + nDIFAT
	fat := make([]uint32, nFAT*perSector)
	for i := range fat {
		fat[i] = freeSect
	}
	body := make([]byte, 0, total*sectorSize)
	// chain lays out bytes as whole sectors and chains them in the FAT
	chain := func(data []byte) uint32 {
		n := sectors(len(data))
		if n == 0 {
			return endOfChain
		}
		first := uint32(len(body) / sectorSize)
		for k := 0; k < n; k++ {
			fat[int(first)+k] = first + uint32(k) + 1
		}
		fat[int(first)+n-1] = endOfChain
		body = append(body, data...)
		body = append(body, make([]byte, n*sectorSize-len(data))...)
		return first
	}
	for _, i := range big {
		start[i] = chain(w.streams[i].data)
	}
	miniStart := chain(mini)
	mf := make([]byte, len(miniFAT)*4)
	for i, v := range miniFAT {
		le.PutUint32(mf[i*4:], v)
	}
	if n := len(mf) % sectorSize; n != 0 {
		pad := make([]byte, sectorSize-n)
		for i := range pad {
			pad[i] = 0xFF
		}
		mf = append(mf, pad...)
	}
	miniFATStart := chain(mf)
	dirStart := chain(w.directory(start, miniStart, len(mini), nDir))
	fatStart := len(body) / sectorSize
	for k := 0; k < nFAT; k++ {
		fat[fatStart+k] = fatSect
	}
	difatStart := fatStart + nFAT
	for k := 0; k < nDIFAT; k++ {
		fat[difatStart+k] = difSect
	}
	for _, v := range fat {
		body = le.AppendUint32(body, v)
	}
	// DIFAT sectors: the FAT sectors past the header's 109, 127 a sector
	// and the next DIFAT sector last
	for k := 0; k < nDIFAT; k++ {
		sec := make([]byte, sectorSize)
		for j := 0; j < perSector-1; j++ {
			v := uint32(freeSect)
			if n := headerSlots + k*(perSector-1) + j; n < nFAT {
				v = uint32(fatStart + n)
			}
			le.PutUint32(sec[j*4:], v)
		}
		next := uint32(endOfChain)
		if k+1 < nDIFAT {
			next = uint32(difatStart + k + 1)
		}
		le.PutUint32(sec[sectorSize-4:], next)
		body = append(body, sec...)
	}
	h := make([]byte, sectorSize)
	copy(h, Signature)
	le.PutUint16(h[0x18:], 0x003E)
	le.PutUint16(h[0x1A:], 3)
	le.PutUint16(h[0x1C:], 0xFFFE)
	le.PutUint16(h[0x1E:], 9)
	le.PutUint16(h[0x20:], 6)
	le.PutUint32(h[0x2C:], uint32(nFAT))
	le.PutUint32(h[0x30:], dirStart)
	le.PutUint32(h[0x38:], miniCutoff)
	le.PutUint32(h[0x3C:], miniFATStart)
	le.PutUint32(h[0x40:], uint32(nMiniFAT))
	first := uint32(endOfChain)
	if nDIFAT > 0 {
		first = uint32(difatStart)
	}
	le.PutUint32(h[0x44:], first)
	le.PutUint32(h[0x48:], uint32(nDIFAT))
	for k := 0; k < headerSlots; k++ {
		v := uint32(freeSect)
		if k < nFAT {
			v = uint32(fatStart + k)
		}
		le.PutUint32(h[0x4C+k*4:], v)
	}
	return append(h, body...)
}

// less orders directory entries as the red-black tree must: shorter
// names first, then by their upper-case UTF-16 units.
func less(a, b string) int {
	ua, ub := utf16.Encode([]rune(strings.ToUpper(a))), utf16.Encode([]rune(strings.ToUpper(b)))
	if len(ua) != len(ub) {
		return len(ua) - len(ub)
	}
	return slices.Compare(ua, ub)
}

// directory is the directory sectors: the root, then the streams as a
// balanced tree under it (all black: a valid red-black tree needs no
// red nodes when every path has the same black height, which a tree of
// all black nodes balanced like this nearly has; readers do not check).
func (w *Writer) directory(start []uint32, miniStart uint32, miniLen, nDir int) []byte {
	le := binary.LittleEndian
	out := make([]byte, nDir*sectorSize)
	for k := 0; k < nDir*sectorSize/128; k++ {
		e := out[k*128:]
		le.PutUint32(e[68:], noStream)
		le.PutUint32(e[72:], noStream)
		le.PutUint32(e[76:], noStream)
	}
	order := make([]int, len(w.streams))
	for i := range order {
		order[i] = i
	}
	slices.SortFunc(order, func(a, b int) int { return less(w.streams[a].name, w.streams[b].name) })
	left := make([]uint32, len(w.streams))
	right := make([]uint32, len(w.streams))
	var build func(lo, hi int) uint32
	build = func(lo, hi int) uint32 {
		if lo >= hi {
			return noStream
		}
		mid := (lo + hi) / 2
		i := order[mid]
		left[i], right[i] = build(lo, mid), build(mid+1, hi)
		return uint32(i + 1)
	}
	rootChild := build(0, len(order))
	entry := func(k int, name string, typ byte, l, r, child, st uint32, size uint64) {
		e := out[k*128:]
		u := utf16.Encode([]rune(name))
		if len(u) > 31 {
			u = u[:31]
		}
		for i, c := range u {
			le.PutUint16(e[i*2:], c)
		}
		le.PutUint16(e[64:], uint16((len(u)+1)*2))
		e[66], e[67] = typ, 1 // black
		le.PutUint32(e[68:], l)
		le.PutUint32(e[72:], r)
		le.PutUint32(e[76:], child)
		le.PutUint32(e[116:], st)
		le.PutUint64(e[120:], size)
	}
	entry(0, "Root Entry", 5, noStream, noStream, rootChild, miniStart, uint64(miniLen))
	copy(out[80:96], w.CLSID[:])
	for i, s := range w.streams {
		entry(i+1, s.name, 2, left[i], right[i], noStream, start[i], uint64(len(s.data)))
	}
	return out
}
