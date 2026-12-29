// SPDX-License-Identifier: MIT

// Package pdftree checks a PDF's structure as a strict reader walks it
// (mutool clean, a print service's preflight), for tests: its
// cross-reference table points at the objects it names, every reference
// is to an object written, and the page tree holds pages and page-tree
// nodes only (handover 103: mutool clean failed on "non-page object in
// page tree"), each linked back to its parent and counted; what names a
// page (a link's or an outline entry's destination, a structure
// element's /Pg, an annotation's /P) names one in the tree.
package pdftree

import (
	"bytes"
	"compress/zlib"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strconv"

	"github.com/LaPingvino/inquire/pdfparse"
)

var (
	xrefStart = regexp.MustCompile(`(?m)^xref\n0 (\d+)\n`)
	xrefEntry = regexp.MustCompile(`^(\d{10}) (\d{5}) ([nf]) ?\r?\n`)
	refRE     = regexp.MustCompile(`(\d+) (\d+) R\b`)
	streamRE  = regexp.MustCompile(`(?s)stream\r?\n.*?\r?\nendstream`)
)

// Check walks pdf (one cross-reference table, or an xref stream with
// object streams: as pdfw writes it) and says the first fault it finds.
func Check(pdf []byte) error {
	inUse, packed, err := xrefObjects(pdf)
	if err != nil {
		return err
	}
	// every reference outside the streams' data (and inside the object
	// streams' bodies) names an object written
	scan := append(streamRE.ReplaceAll(pdf, []byte("stream endstream")), packed...)
	for _, m := range refRE.FindAllSubmatch(scan, -1) {
		n, _ := strconv.Atoi(string(m[1]))
		if !inUse[n] {
			return fmt.Errorf("a reference to object %d, which is not written", n)
		}
	}
	r, err := pdfparse.NewReader(bytes.NewReader(pdf), int64(len(pdf)))
	if err != nil {
		return err
	}
	root := r.Trailer().Key("Root")
	if root.Key("Type").Name() != "Catalog" {
		return errors.New("the trailer's /Root is not a catalog")
	}
	pages := map[uint32]bool{}
	pagesRoot := root.Key("Pages")
	n, err := walk(pagesRoot, 0, pages, map[uint32]bool{})
	if err != nil {
		return err
	}
	if n != r.NumPage() || n != len(pages) {
		return fmt.Errorf("the page tree holds %d pages, %d different, the reader counts %d", n, len(pages), r.NumPage())
	}
	if err := names(root, pages); err != nil {
		return err
	}
	return nil
}

// xrefObjects are the objects the cross-reference says are in use,
// each checked to start where it says, and the object streams' bodies
// (for the reference scan).
func xrefObjects(pdf []byte) (map[int]bool, []byte, error) {
	loc := xrefStart.FindAllSubmatchIndex(pdf, -1)
	if len(loc) == 1 {
		inUse, err := xrefTableObjects(pdf, loc[0])
		return inUse, nil, err
	}
	if len(loc) != 0 {
		return nil, nil, fmt.Errorf("%d cross-reference tables, want 1", len(loc))
	}
	return xrefStreamObjects(pdf)
}

func xrefTableObjects(pdf []byte, loc []int) (map[int]bool, error) {
	size, _ := strconv.Atoi(string(pdf[loc[2]:loc[3]]))
	at := loc[1]
	inUse := map[int]bool{}
	for i := 0; i < size; i++ {
		m := xrefEntry.FindSubmatch(pdf[at:])
		if m == nil {
			return nil, fmt.Errorf("cross-reference entry %d unreadable", i)
		}
		at += len(m[0])
		if string(m[3]) != "n" {
			continue
		}
		off, _ := strconv.Atoi(string(m[1]))
		head := fmt.Sprintf("%d %d obj", i, mustAtoi(m[2]))
		if i == 0 || off <= 0 || off+len(head) > len(pdf) || string(pdf[off:off+len(head)]) != head {
			return nil, fmt.Errorf("object %d: the cross-reference table's offset %d is not where it starts", i, off)
		}
		inUse[i] = true
	}
	return inUse, nil
}

var (
	startxrefRE = regexp.MustCompile(`startxref\s+(\d+)\s+%%EOF`)
	objHeadRE   = regexp.MustCompile(`^(\d+) (\d+) obj\n<< (.*?)>>\nstream\n`)
	sizeRE      = regexp.MustCompile(`/Size (\d+)`)
	wRE         = regexp.MustCompile(`/W \[(\d+) (\d+) (\d+)\]`)
)

// xrefStreamObjects reads an xref stream (and the object streams it
// names): kind 1 entries start where they say, kind 2 entries are in
// an object stream that is itself written.
func xrefStreamObjects(pdf []byte) (map[int]bool, []byte, error) {
	m := startxrefRE.FindSubmatch(pdf)
	if m == nil {
		return nil, nil, errors.New("no cross-reference table and no startxref")
	}
	at, _ := strconv.Atoi(string(m[1]))
	head := objHeadRE.FindSubmatch(pdf[at:])
	if head == nil || !bytes.Contains(head[3], []byte("/Type /XRef")) {
		return nil, nil, fmt.Errorf("startxref %d is not an xref stream", at)
	}
	sizeM, wM := sizeRE.FindSubmatch(head[3]), wRE.FindSubmatch(head[3])
	if sizeM == nil || wM == nil {
		return nil, nil, errors.New("xref stream lacks /Size or /W")
	}
	size, _ := strconv.Atoi(string(sizeM[1]))
	var w [3]int
	for i := range w {
		w[i], _ = strconv.Atoi(string(wM[i+1]))
	}
	data, err := streamData(head[3], pdf[at+len(head[0]):])
	if err != nil {
		return nil, nil, fmt.Errorf("xref stream: %w", err)
	}
	entry := w[0] + w[1] + w[2]
	if len(data) < size*entry {
		return nil, nil, fmt.Errorf("xref stream holds %d bytes for %d entries", len(data), size)
	}
	field := func(row []byte, i int) int {
		v, off := 0, 0
		for j := 0; j < i; j++ {
			off += w[j]
		}
		for _, c := range row[off : off+w[i]] {
			v = v<<8 | int(c)
		}
		return v
	}
	inUse := map[int]bool{}
	type packedRef struct{ obj, in, index int }
	var packedRefs []packedRef
	for i := 0; i < size; i++ {
		row := data[i*entry : (i+1)*entry]
		switch kind := field(row, 0); kind {
		case 0:
		case 1:
			off := field(row, 1)
			h := fmt.Sprintf("%d 0 obj", i)
			if i == 0 || off <= 0 || off+len(h) > len(pdf) || string(pdf[off:off+len(h)]) != h {
				return nil, nil, fmt.Errorf("object %d: the xref stream's offset %d is not where it starts", i, off)
			}
			inUse[i] = true
		case 2:
			packedRefs = append(packedRefs, packedRef{i, field(row, 1), field(row, 2)})
			inUse[i] = true
		default:
			return nil, nil, fmt.Errorf("object %d: xref entry kind %d", i, kind)
		}
	}
	var packed []byte
	seen := map[int]bool{}
	for _, pr := range packedRefs {
		if !inUse[pr.in] {
			return nil, nil, fmt.Errorf("object %d is in object stream %d, which is not written", pr.obj, pr.in)
		}
		if seen[pr.in] {
			continue
		}
		seen[pr.in] = true
		// the object stream's body, for the reference scan
		loc := bytes.Index(pdf, []byte(fmt.Sprintf("\n%d 0 obj\n", pr.in)))
		if loc < 0 {
			return nil, nil, fmt.Errorf("object stream %d not found", pr.in)
		}
		h := objHeadRE.FindSubmatch(pdf[loc+1:])
		if h == nil || !bytes.Contains(h[3], []byte("/Type /ObjStm")) {
			return nil, nil, fmt.Errorf("object %d is not an object stream", pr.in)
		}
		body, err := streamData(h[3], pdf[loc+1+len(h[0]):])
		if err != nil {
			return nil, nil, fmt.Errorf("object stream %d: %w", pr.in, err)
		}
		packed = append(packed, body...)
	}
	return inUse, packed, nil
}

// streamData is a stream's data: inflated when its dictionary says
// FlateDecode, else the /Length bytes as written.
func streamData(dict, data []byte) ([]byte, error) {
	if !bytes.Contains(dict, []byte("/FlateDecode")) {
		m := lengthRE.FindSubmatch(dict)
		if m == nil {
			return nil, errors.New("stream without /Length")
		}
		n, _ := strconv.Atoi(string(m[1]))
		if n > len(data) {
			return nil, errors.New("stream shorter than its /Length")
		}
		return data[:n], nil
	}
	return inflate(data)
}

var lengthRE = regexp.MustCompile(`/Length (\d+)`)

// inflate reads one zlib stream from the front of data.
func inflate(data []byte) ([]byte, error) {
	zr, err := zlib.NewReader(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	defer zr.Close()
	return io.ReadAll(zr)
}

func mustAtoi(b []byte) int {
	n, _ := strconv.Atoi(string(b))
	return n
}

// walk checks a page-tree node and its kids: each a page (/Type /Page)
// or a node (/Type /Pages, its /Kids and /Count), with /Parent its
// parent. It is the number of pages under node.
func walk(node pdfparse.Value, parent uint32, pages, seen map[uint32]bool) (int, error) {
	id, _ := node.Ref()
	if node.Kind() != pdfparse.Dict {
		return 0, fmt.Errorf("object %d in the page tree is not a dictionary", id)
	}
	if seen[id] {
		return 0, fmt.Errorf("object %d is twice in the page tree", id)
	}
	seen[id] = true
	if t := node.Key("Type").Name(); t != "Page" && t != "Pages" {
		return 0, fmt.Errorf("non-page object %d in the page tree (/Type %q)", id, t)
	}
	if parent != 0 {
		if p, _ := node.KeyRef("Parent"); p != parent {
			return 0, fmt.Errorf("object %d's /Parent is %d, not %d, whose kid it is", id, p, parent)
		}
	} else if !node.Key("Parent").IsNull() {
		return 0, fmt.Errorf("the page tree's root %d has a /Parent", id)
	}
	switch node.Key("Type").Name() {
	case "Page":
		if parent == 0 {
			return 0, fmt.Errorf("the catalog's /Pages %d is a page, not a page-tree node", id)
		}
		if node.Key("MediaBox").Len() != 4 {
			return 0, fmt.Errorf("page %d has no /MediaBox", id)
		}
		pages[id] = true
		return 1, nil
	case "Pages":
		kids := node.Key("Kids")
		if kids.Kind() != pdfparse.Array || kids.Len() == 0 {
			return 0, fmt.Errorf("page-tree node %d has no kids", id)
		}
		total := 0
		for i := 0; i < kids.Len(); i++ {
			n, err := walk(kids.Index(i), id, pages, seen)
			if err != nil {
				return 0, err
			}
			total += n
		}
		if c := node.Key("Count"); c.Kind() != pdfparse.Integer || int(c.Int64()) != total {
			return 0, fmt.Errorf("page-tree node %d's /Count is %v, its pages %d", id, c, total)
		}
		return total, nil
	}
	return 0, nil // (not reached: the type is checked above)
}

// names checks what names a page: the pages' annotations (/P, a link's
// /Dest), the outline's destinations, the structure elements' /Pg.
func names(root pdfparse.Value, pages map[uint32]bool) error {
	c := namer{pages}
	if err := c.annots(root.Key("Pages")); err != nil {
		return err
	}
	if err := c.outline(root.Key("Outlines").Key("First"), map[uint32]bool{}); err != nil {
		return err
	}
	return c.elem(root.Key("StructTreeRoot").Key("K"), 0)
}

type namer struct{ pages map[uint32]bool }

func (c namer) isPage(v pdfparse.Value, what string) error {
	if id, _ := v.Ref(); v.Kind() != pdfparse.Dict || !c.pages[id] {
		return fmt.Errorf("%s names object %d, not a page in the page tree", what, id)
	}
	return nil
}

func (c namer) dest(d pdfparse.Value, what string) error {
	if d.Kind() == pdfparse.Array {
		return c.isPage(d.Index(0), what+"'s destination")
	}
	return nil // a named destination, or none
}

// annots checks the annotations of the pages under node.
func (c namer) annots(node pdfparse.Value) error {
	if node.Key("Type").Name() == "Pages" {
		kids := node.Key("Kids")
		for i := 0; i < kids.Len(); i++ {
			if err := c.annots(kids.Index(i)); err != nil {
				return err
			}
		}
		return nil
	}
	annots := node.Key("Annots")
	for i := 0; i < annots.Len(); i++ {
		a := annots.Index(i)
		if a.Key("Type").Name() != "Annot" && a.Key("Subtype").Name() == "" {
			id, _ := a.Ref()
			return fmt.Errorf("annotation %d is not an annotation", id)
		}
		if p := a.Key("P"); !p.IsNull() {
			if err := c.isPage(p, "an annotation's /P"); err != nil {
				return err
			}
		}
		if err := c.dest(a.Key("Dest"), "a link"); err != nil {
			return err
		}
		if act := a.Key("A"); act.Key("S").Name() == "GoTo" {
			if err := c.dest(act.Key("D"), "a link's action"); err != nil {
				return err
			}
		}
	}
	return nil
}

// outline checks the outline entries from item on, and their kids.
func (c namer) outline(item pdfparse.Value, seen map[uint32]bool) error {
	for ; item.Kind() == pdfparse.Dict; item = item.Key("Next") {
		id, _ := item.Ref()
		if seen[id] {
			return fmt.Errorf("outline entry %d is reached twice", id)
		}
		seen[id] = true
		if err := c.dest(item.Key("Dest"), "an outline entry"); err != nil {
			return err
		}
		if err := c.outline(item.Key("First"), seen); err != nil {
			return err
		}
	}
	return nil
}

// elem checks a structure element (or a kid, or an array of them).
func (c namer) elem(e pdfparse.Value, depth int) error {
	if depth > 200 {
		return errors.New("the structure tree is deeper than 200")
	}
	switch e.Kind() {
	case pdfparse.Array:
		for i := 0; i < e.Len(); i++ {
			if err := c.elem(e.Index(i), depth+1); err != nil {
				return err
			}
		}
	case pdfparse.Dict:
		if pg := e.Key("Pg"); !pg.IsNull() {
			if err := c.isPage(pg, "a structure element's /Pg"); err != nil {
				return err
			}
		}
		if e.Key("Type").Name() == "OBJR" {
			if o := e.Key("Obj"); o.Key("Type").Name() != "Annot" {
				id, _ := o.Ref()
				return fmt.Errorf("a structure element's object reference names object %d, not an annotation", id)
			}
			return nil
		}
		return c.elem(e.Key("K"), depth+1)
	}
	return nil
}
