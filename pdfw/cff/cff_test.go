package cff

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	gocff "github.com/go-text/typesetting/font/cff"
	"github.com/go-text/typesetting/font/opentype/tables"
)

// cffTable is the 'CFF ' table of the font file at path (in a
// collection, its first font); nil if there is none.
func cffTable(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	off := 0
	if string(b[:4]) == "ttcf" {
		off = int(binary.BigEndian.Uint32(b[12:]))
	}
	n := int(binary.BigEndian.Uint16(b[off+4:]))
	for i := range n {
		r := b[off+12+16*i:]
		if string(r[:4]) == "CFF " {
			o, l := binary.BigEndian.Uint32(r[8:]), binary.BigEndian.Uint32(r[12:])
			return b[o : o+l]
		}
	}
	return nil
}

// readCharset is a CID-keyed CFF's CIDs by glyph.
func readCharset(t *testing.T, b []byte) []int {
	t.Helper()
	f, err := parse(b)
	if err != nil {
		t.Fatal(err)
	}
	if !f.cid {
		t.Fatal("not CID-keyed")
	}
	var off int
	for _, e := range f.top {
		if e.op == opCharset {
			if off, err = lastInt(e); err != nil {
				t.Fatal(err)
			}
		}
	}
	n := len(f.charstrings)
	cids := []int{0}
	switch b[off] {
	case 0:
		for i := 1; i < n; i++ {
			cids = append(cids, int(binary.BigEndian.Uint16(b[off+1+2*(i-1):])))
		}
	case 2:
		p := off + 1
		for len(cids) < n {
			first, left := int(binary.BigEndian.Uint16(b[p:])), int(binary.BigEndian.Uint16(b[p+2:]))
			for c := first; c <= first+left; c++ {
				cids = append(cids, c)
			}
			p += 4
		}
	default:
		t.Fatalf("charset format %d", b[off])
	}
	return cids
}

func firstFont(patterns ...string) string {
	for _, p := range patterns {
		if m, err := filepath.Glob(p); err == nil && len(m) > 0 {
			return m[0]
		}
	}
	return ""
}

func checkSubset(t *testing.T, path string, keep []int) {
	t.Helper()
	for _, flatten := range []bool{true, false} {
		checkSubsetFlat(t, path, keep, flatten)
	}
}

func checkSubsetFlat(t *testing.T, path string, keep []int, flatten bool) {
	t.Helper()
	src := cffTable(t, path)
	if src == nil {
		t.Skipf("no CFF table in %s", path)
	}
	orig, err := gocff.Parse(src)
	if err != nil {
		t.Fatalf("original: %v", err)
	}
	kept := map[int]bool{}
	for _, g := range keep {
		kept[g] = true
	}
	out, err := subset(src, func(g int) bool { return kept[g] }, nil, flatten)
	if err != nil {
		t.Fatal(err)
	}
	sub, err := gocff.Parse(out)
	if err != nil {
		t.Fatalf("subset does not parse: %v", err)
	}
	cids := readCharset(t, out)
	if len(sub.Charstrings) != len(keep)+1 || len(cids) != len(keep)+1 {
		t.Fatalf("glyphs: %d (charset %d), want %d", len(sub.Charstrings), len(cids), len(keep)+1)
	}
	if n, nerr := NumGlyphs(out); nerr != nil || n != len(keep)+1 {
		t.Errorf("NumGlyphs = %d, %v", n, nerr)
	}
	for g, cid := range cids {
		if g > 0 && !kept[cid] {
			t.Errorf("glyph %d is CID %d, not kept", g, cid)
		}
		want, _, werr := orig.LoadGlyph(tables.GlyphID(cid))
		if werr != nil {
			t.Fatalf("original glyph %d: %v", cid, werr)
		}
		got, _, gerr := sub.LoadGlyph(tables.GlyphID(g))
		if gerr != nil {
			t.Fatalf("glyph %d: %v", g, gerr)
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("CID %d: outline changed", cid)
		}
	}
	// the whole font kept: the same outlines
	all, err := subset(src, func(int) bool { return true }, nil, flatten)
	if err != nil {
		t.Fatal(err)
	}
	whole, err := gocff.Parse(all)
	if err != nil {
		t.Fatal(err)
	}
	for g := 0; g < len(orig.Charstrings); g += 97 {
		want, _, werr := orig.LoadGlyph(tables.GlyphID(g))
		got, _, gerr := whole.LoadGlyph(tables.GlyphID(g))
		if (werr == nil) != (gerr == nil) || !reflect.DeepEqual(got, want) {
			t.Errorf("whole font: glyph %d changed", g)
		}
	}
	t.Logf("%s (flattened %v): %d glyphs, %d bytes, subset %d bytes",
		filepath.Base(path), flatten, len(orig.Charstrings), len(src), len(out))
	if len(orig.Charstrings) > 10000 && len(out)*50 > len(src) {
		t.Errorf("subset %d bytes of %d: not much smaller", len(out), len(src))
	}
}

func TestSubsetCIDKeyed(t *testing.T) {
	path := firstFont("/usr/share/fonts/noto-cjk/NotoSansCJK-Regular.ttc", "/usr/share/fonts/*/NotoSansCJK*.ttc")
	if path == "" {
		t.Skip("no CJK CFF font")
	}
	checkSubset(t, path, []int{1, 2, 3, 100, 1000, 20000, 30000})
}

func TestSubsetNameKeyed(t *testing.T) {
	path := firstFont("/usr/share/fonts/adobe-source-code-pro/SourceCodePro-Regular.otf",
		"/usr/share/fonts/gsfonts/NimbusMonoPS-Regular.otf", "/usr/share/fonts/*/*.otf")
	if path == "" {
		t.Skip("no OpenType CFF font")
	}
	checkSubset(t, path, []int{1, 5, 36, 37, 70})
}

func TestBadInput(t *testing.T) {
	for _, b := range [][]byte{nil, {1}, {2, 0, 4, 4}, {1, 0, 4, 4, 0, 0}} {
		if _, err := Subset(b, nil, nil); err == nil {
			t.Errorf("%v: no error", b)
		}
	}
}

// An alias CID is a copy of its glyph, in CID order, past the font's
// glyphs or at a glyph's number not kept; CIDCount holds the largest.
func TestSubsetAliases(t *testing.T) {
	tested := 0
	for _, path := range []string{
		firstFont("/usr/share/fonts/noto-cjk/NotoSansCJK-Regular.ttc", "/usr/share/fonts/*/NotoSansCJK*.ttc"),
		firstFont("/usr/share/fonts/adobe-source-code-pro/SourceCodePro-Regular.otf",
			"/usr/share/fonts/gsfonts/NimbusMonoPS-Regular.otf", "/usr/share/fonts/*/*.otf"),
	} {
		if path == "" {
			continue
		}
		src := cffTable(t, path)
		if src == nil {
			continue
		}
		orig, err := gocff.Parse(src)
		if err != nil {
			t.Fatal(err)
		}
		n := len(orig.Charstrings)
		kept := map[int]bool{5: true, 36: true}
		aliases := map[int]int{3: 0, 4: 36, 40: 5}
		if n < 0xFFFF {
			aliases[n] = 0
			aliases[0xFFFF] = 5
		}
		out, err := Subset(src, func(g int) bool { return kept[g] }, aliases)
		if err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		sub, err := gocff.Parse(out)
		if err != nil {
			t.Fatalf("%s: subset does not parse: %v", path, err)
		}
		cids := readCharset(t, out)
		if len(cids) != 1+len(kept)+len(aliases) || len(sub.Charstrings) != len(cids) {
			t.Fatalf("%s: %d glyphs (charset %d), want %d", path, len(sub.Charstrings), len(cids), 1+len(kept)+len(aliases))
		}
		for g, cid := range cids {
			if g > 0 && cid <= cids[g-1] {
				t.Errorf("%s: CIDs not in order: %v", path, cids)
			}
			src := cid
			if a, ok := aliases[cid]; ok {
				src = a
			} else if cid != 0 && !kept[cid] {
				t.Errorf("%s: glyph %d is CID %d, neither kept nor an alias", path, g, cid)
			}
			want, _, _ := orig.LoadGlyph(tables.GlyphID(src))
			got, _, gerr := sub.LoadGlyph(tables.GlyphID(g))
			if gerr != nil || !reflect.DeepEqual(got, want) {
				t.Errorf("%s: CID %d is not glyph %d's outline (%v)", path, cid, src, gerr)
			}
		}
		if _, err := Subset(src, func(g int) bool { return kept[g] }, map[int]int{5: 36}); err == nil {
			t.Errorf("%s: an alias on a kept glyph's CID: no error", path)
		}
		tested++
		t.Logf("%s: %d glyphs, CIDs %v", filepath.Base(path), n, cids)
	}
	if tested == 0 {
		t.Skip("no OpenType CFF font")
	}
}
