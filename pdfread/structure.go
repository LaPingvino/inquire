package pdfread

import (
	"github.com/LaPingvino/inquire/pdfparse"
)

// A tagged PDF carries, beside how its pages look, its structure: a tree
// of elements (a heading, a paragraph, a list and its items, a table and
// its cells, a figure with its description) in reading order, each
// marking its content on the pages by marked-content ids (MCIDs). What
// is on a page that is no part of the text (a page number, a running
// header) is an artifact. InQuire's own PDFs are tagged (pdfw).

// Elem is an element of a tagged PDF's structure tree.
type Elem struct {
	// Type is the element's standard type ("H1", "P", "L", "LI", "Lbl",
	// "LBody", "Table", "TR", "TH", "TD", "Figure", "Caption", "Note",
	// "Link", "Span", "Code", "BlockQuote", …), through the document's
	// RoleMap; Role its own type when the map gave another.
	Type, Role string
	// ID, Alt, ActualText, Lang and Title are its /ID, /Alt,
	// /ActualText, /Lang and /T; URI is a link's address (an OBJR kid's
	// annotation's /A /URI).
	ID, Alt, ActualText, Lang, Title, URI string
	// Source is the address of what it stands in for: its first
	// associated file of URL kind (/AF; InQuire's figure for a picture on
	// the web it did not draw)
	Source string
	// Areas are where a link's annotations (its OBJR kids) are clickable
	// on the pages: its text is what they cover.
	Areas []Area
	// Kids are its content and its child elements, in reading order.
	Kids   []Kid
	Parent *Elem
}

// Area is a rectangle on a page (from 1; 0: the page not known).
type Area struct {
	Page int
	Box  Box
}

// Kid is an element's child: an element, or content marked on a page.
type Kid struct {
	Elem *Elem
	Page int // the content's page, from 1 (0: an element)
	MCID int
}

// areaOf is an annotation's rectangle (Rect, in the PDF's points) on
// page p of all, in inches from the page's top left (p 0: the page not
// known, Letter's paper).
func areaOf(rect pdfparse.Value, p int, all []pdfparse.Page) (Area, bool) {
	if rect.Len() != 4 {
		return Area{}, false
	}
	x0, y0, h := 0.0, 0.0, 11.0
	if p > 0 && p <= len(all) {
		if all[p-1].Rotate() == 180 { // its text turned the right way up: not where Rect says
			return Area{}, false
		}
		if bx, by, _, bh, ok := MediaBox(all[p-1]); ok {
			x0, y0, h = bx, by, bh
		}
	}
	a, b, c, d := rect.Index(0).Float64()/72, rect.Index(1).Float64()/72, rect.Index(2).Float64()/72, rect.Index(3).Float64()/72
	return Area{Page: p, Box: Box{Left: min(a, c) - x0, Right: max(a, c) - x0,
		Top: h - (max(b, d) - y0), Bottom: h - (min(b, d) - y0)}}, true
}

// maxStructDepth bounds the tree walked (a broken or looping tree).
const maxStructDepth = 200

// readStruct is a document's structure tree (nil: not tagged), its
// pages numbered by their objects' Ref.
//
//nolint:gocyclo,funlen // one walk of the tree, each kind of kid in it
func readStruct(doc *pdfparse.Reader, all []pdfparse.Page) *Elem {
	root := doc.Trailer().Key("Root").Key("StructTreeRoot")
	if root.Kind() != pdfparse.Dict {
		return nil
	}
	pages := map[[2]uint64]int{}
	for i, p := range all {
		id, gen := p.V.Ref()
		pages[[2]uint64{uint64(id), uint64(gen)}] = i + 1
	}
	// pageOf is the page v's entry /Pg names (0: none), the page not read
	pageOf := func(v pdfparse.Value) int {
		id, gen := v.KeyRef("Pg")
		return pages[[2]uint64{uint64(id), uint64(gen)}]
	}
	roles := root.Key("RoleMap")
	standard := func(t string) string {
		for range 8 { // a role mapped to a role, a few steps at most
			m := roles.Key(t)
			if m.Kind() != pdfparse.Name || m.Name() == t {
				break
			}
			t = m.Name()
		}
		return t
	}
	seen := map[[2]uint64]bool{}
	var walk func(v pdfparse.Value, parent *Elem, pg int, depth int) *Elem
	kidsOf := func(e *Elem, k pdfparse.Value, pg int, depth int) {
		add := func(x pdfparse.Value) {
			switch x.Kind() {
			case pdfparse.Integer:
				if pg > 0 {
					e.Kids = append(e.Kids, Kid{Page: pg, MCID: int(x.Int64())})
				}
			case pdfparse.Dict:
				switch x.Key("Type").Name() {
				case "MCR":
					p := pg
					if q := pageOf(x); q > 0 {
						p = q
					}
					if p > 0 && x.Key("Stm").IsNull() { // (content in a form's stream: not read)
						e.Kids = append(e.Kids, Kid{Page: p, MCID: int(x.Key("MCID").Int64())})
					}
				case "OBJR":
					annot := x.Key("Obj")
					if uri := annot.Key("A").Key("URI"); uri.Kind() == pdfparse.String && e.URI == "" {
						e.URI = uri.Text()
					}
					p := pg
					if q := pageOf(x); q > 0 {
						p = q
					} else if id, gen := annot.KeyRef("P"); id != 0 {
						p = pages[[2]uint64{uint64(id), uint64(gen)}]
					}
					if a, ok := areaOf(annot.Key("Rect"), p, all); ok {
						e.Areas = append(e.Areas, a)
					}
				default:
					if c := walk(x, e, pg, depth+1); c != nil {
						e.Kids = append(e.Kids, Kid{Elem: c})
					}
				}
			}
		}
		if k.Kind() == pdfparse.Array {
			for i := 0; i < k.Len(); i++ {
				add(k.Index(i))
			}
		} else {
			add(k)
		}
	}
	walk = func(v pdfparse.Value, parent *Elem, pg int, depth int) *Elem {
		if depth > maxStructDepth || v.Kind() != pdfparse.Dict {
			return nil
		}
		if id, gen := v.Ref(); id != 0 {
			k := [2]uint64{uint64(id), uint64(gen)}
			if seen[k] && v.Key("S").Kind() == pdfparse.Name {
				return nil
			}
			seen[k] = true
		}
		e := &Elem{Parent: parent}
		if s := v.Key("S").Name(); s != "" {
			e.Type = standard(s)
			if e.Type != s {
				e.Role = s
			}
		}
		e.ID, e.Alt, e.ActualText = v.Key("ID").Text(), v.Key("Alt").Text(), v.Key("ActualText").Text()
		for af := range v.Key("AF").Len() {
			if fs := v.Key("AF").Index(af); fs.Key("FS").Name() == "URL" && e.Source == "" {
				e.Source = fs.Key("F").Text()
			}
		}
		e.Lang, e.Title = v.Key("Lang").Text(), v.Key("T").Text()
		if q := pageOf(v); q > 0 {
			pg = q
		}
		kidsOf(e, v.Key("K"), pg, depth)
		return e
	}
	top := &Elem{Type: "StructTreeRoot"}
	kidsOf(top, root.Key("K"), 0, 0)
	return top
}
