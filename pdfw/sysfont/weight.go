//go:build !js

package sysfont

import (
	"encoding/binary"
	"io"
	"os"
	"runtime"
	"strings"

	"golang.org/x/image/font/sfnt"
)

// Face is the computer's face of a family at a weight (100–900; 0:
// what the name says, "Lato Light", else 400) and slant: a face of the
// family itself, else of the family its name names with its style words
// split off ("Lato Regular" is Lato at 400), else of its
// metric-compatible stand-in (StandIns). ok is false when the computer
// has none of them.
func Face(name string, weight int, italic bool) (Found, bool) {
	sys.mu.Lock()
	defer sys.mu.Unlock()
	if sys.walk == nil {
		sys.walk = folderFonts(fontDirs(runtime.GOOS, "", homeDir(), os.Getenv))
	}
	base, w, it := SplitStyle(name)
	if weight == 0 {
		weight = w
	}
	if weight == 0 {
		weight = 400
	}
	italic = italic || it
	try := []string{name}
	if base != name {
		try = append(try, base)
	}
	for i, fam := range append(try, StandIns(base)...) {
		descs := familyFaces(sys.walk, fam)
		if f, ok := Choose(descs, weight, italic); ok {
			return Found{Face: f.Face, Family: f.Family, Sub: f.Sub, Weight: f.Weight, Italic: f.Italic,
				StandIn: i >= len(try)}, true
		}
	}
	return Found{}, false
}

// familyFaces are the faces whose family (typographic, or Windows's) is
// fam, with their weights and slants (sys.mu held).
func familyFaces(faces []string, fam string) []FaceDesc {
	want := strings.ToLower(strings.TrimSpace(fam))
	if want == "" {
		return nil
	}
	var out []FaceDesc
	var buf sfnt.Buffer
	for _, face := range faces {
		path, index := SplitFace(face)
		fams := families(path)
		if index >= len(fams) {
			continue
		}
		if !strings.EqualFold(fams[index], want) && !strings.EqualFold(winFamily(face, &buf), want) {
			continue
		}
		f := openFont(face)
		if f == nil {
			continue
		}
		sub, err := f.Name(&buf, sfnt.NameIDTypographicSubfamily)
		if err != nil || sub == "" {
			sub, _ = f.Name(&buf, sfnt.NameIDSubfamily)
		}
		w, it, ok := os2(path, index)
		if !ok { // no OS/2 table: by the style's name
			b, i := subStyle(sub)
			w, it = 400, i
			if b {
				w = 700
			}
			if _, sw, _ := SplitStyle("x " + sub); sw > 0 {
				w = sw
			}
		}
		it = it || strings.Contains(strings.ToLower(sub), "italic") || strings.Contains(strings.ToLower(sub), "oblique")
		out = append(out, FaceDesc{Face: face, Family: fams[index], Sub: sub, Weight: w, Italic: it})
	}
	return out
}

// os2 reads a face's weight class and italic bit from its OS/2 table.
func os2(path string, index int) (weight int, italic, ok bool) {
	fh, err := os.Open(path)
	if err != nil {
		return 0, false, false
	}
	defer fh.Close()
	read := func(off int64, n int) []byte {
		b := make([]byte, n)
		if _, err := fh.ReadAt(b, off); err != nil && err != io.EOF {
			return nil
		}
		return b
	}
	hdr := read(0, 12)
	if hdr == nil {
		return 0, false, false
	}
	var start int64
	if string(hdr[:4]) == "ttcf" {
		offs := read(12+4*int64(index), 4)
		if offs == nil {
			return 0, false, false
		}
		start = int64(binary.BigEndian.Uint32(offs))
		if hdr = read(start, 12); hdr == nil {
			return 0, false, false
		}
	}
	n := int(binary.BigEndian.Uint16(hdr[4:]))
	dir := read(start+12, 16*n)
	if dir == nil {
		return 0, false, false
	}
	for i := range n {
		e := dir[16*i:]
		if string(e[:4]) != "OS/2" {
			continue
		}
		t := read(int64(binary.BigEndian.Uint32(e[8:])), 64)
		if len(t) < 64 {
			return 0, false, false
		}
		w := int(binary.BigEndian.Uint16(t[4:]))
		sel := binary.BigEndian.Uint16(t[62:])
		if w < 1 || w > 1000 {
			return 0, false, false
		}
		if w < 10 { // some old fonts give 1–9 for 100–900
			w *= 100
		}
		return w, sel&1 != 0 || sel&(1<<9) != 0, true
	}
	return 0, false, false
}
