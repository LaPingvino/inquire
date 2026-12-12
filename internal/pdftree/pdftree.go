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
	"errors"
	"fmt"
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

// Check walks pdf (one cross-reference table, no object streams: as
// pdfw writes it) and says the first fault it finds.
func Check(pdf []byte) error {
	inUse, err := xrefObjects(pdf)
	if err != nil {
		return err
	}
	// every reference outside the streams' data names an object written
	for _, m := range refRE.FindAllSubmatch(streamRE.ReplaceAll(pdf, []byte("stream endstream")), -1) {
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

// xrefObjects are the objects the cross-reference table says are in use,
// each checked to start where it says.
func xrefObjects(pdf []byte) (map[int]bool, error) {
	loc := xrefStart.FindAllSubmatchIndex(pdf, -1)
	if len(loc) != 1 {
		return nil, fmt.Errorf("%d cross-reference tables, want 1", len(loc))
	}
	size, _ := strconv.Atoi(string(pdf[loc[0][2]:loc[0][3]]))
	at := loc[0][1]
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
