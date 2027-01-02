// Package check finds what is wrong or doubtful in a document
// (docs/DESIGN.md §11): duplicate ids, unknown styles, missing assets,
// unknown fields, broken #links, footnotes without text or unused,
// passthrough blocks without their source, tracked changes left open.
package check

import (
	"fmt"
	"path"
	"sort"
	"strings"

	"github.com/LaPingvino/inquire/barcode"
	"github.com/LaPingvino/inquire/biblio"
	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/djot"
	"github.com/LaPingvino/inquire/edit"
	"github.com/LaPingvino/inquire/internal/office"
	"github.com/LaPingvino/inquire/model"
	"github.com/LaPingvino/inquire/style"
)

// Severity of a problem.
const (
	Error   = "error"
	Warning = "warning"
	Info    = "info"
)

// Problem is one finding.
type Problem struct {
	Severity string `json:"severity"`
	Code     string `json:"code"`
	Address  string `json:"address,omitempty"`
	Message  string `json:"message"`
	// Page is the page (from 1, a title page not counted, as render's
	// page report) a layout finding is on, Box where on it (0, nil: not
	// a finding of the pages as laid out)
	Page int  `json:"page,omitempty"`
	Box  *Box `json:"box,omitempty"`
}

// Box is a rectangle on a page: its top left corner and size in
// points, from the page's top left, y going down.
type Box struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
	W float64 `json:"w"`
	H float64 `json:"h"`
}

func (p Problem) String() string {
	a := p.Address
	if a != "" {
		a += ": "
	}
	return fmt.Sprintf("%s %s %s%s", p.Severity, p.Code, a, p.Message)
}

// KnownDivs are div names with a meaning of their own (not styles).
var KnownDivs = map[string]bool{"notes": true, "columns": true, "column": true, "incremental": true,
	"nonincremental": true, "slide": true, "Block": true, "block": true, "alertblock": true, "exampleblock": true,
	"center": true, "toc": true}

// KnownClasses are block classes with a meaning of their own.
var KnownClasses = map[string]bool{"incremental": true, "nonincremental": true, "notes": true, "slide": true,
	"PageBreak": true, "fragile": true, "alert": true}

// Builtin fields.
var Builtin = map[string]bool{"page": true, "pages": true, "date": true, "title": true, "author": true,
	"section": true, "subsection": true}

// Run checks a document; extra problems (a renderer's overflow) may be
// added by the caller.
//
//nolint:gocyclo,funlen // one pass, a check a case
func Run(b *bundle.Bundle) []Problem {
	var ps []Problem
	add := func(sev, code, addr, msg string, args ...any) {
		ps = append(ps, Problem{Severity: sev, Code: code, Address: addr, Message: fmt.Sprintf(msg, args...)})
	}
	d := b.Doc
	addrs := edit.Addresses(d)
	// ids
	ids := edit.IDCounts(d)
	for id, n := range ids {
		if n > 1 {
			add(Error, "duplicate_id", "#"+id, "used %d times", n)
		}
	}
	allIDs := map[string]bool{}
	model.Walk(d.Blocks, func(bl, _ *model.Block) bool {
		if bl.ID() != "" {
			allIDs[bl.ID()] = true
		}
		return true
	})
	for id := range ids {
		allIDs[id] = true
	}
	have := func(name string) ([]byte, bool) { data, ok := b.Files[name]; return data, ok }
	for _, name := range bundle.SheetFiles(b.Meta.DiagramStyle, have) {
		if _, ok := b.Files[name]; !ok {
			add(Error, "missing_asset", "meta diagram-style", "diagram style sheet %s is not in the bundle", name)
		}
	}
	ps = append(ps, HouseSheetProblems(b.Meta.DiagramStyle, b.Files)...)
	notes, refs := map[string]bool{}, map[string]bool{}
	for i, top := range d.Blocks {
		where := addrs[i]
		model.Walk([]*model.Block{top}, func(bl, _ *model.Block) bool {
			at := where
			if bl != top && bl.ID() != "" {
				at = "#" + bl.ID()
			}
			s := bl.Attr.Style()
			switch {
			case s == "" || KnownClasses[s]:
			case bl.Kind == model.Div:
				if !KnownDivs[s] && !b.Styles.Has(style.Paragraph, s) {
					add(Info, "unknown_style", at, "div %q has no paragraph style of that name (fine for a plain container)", s)
				}
			case bl.Kind == model.Table:
				if !b.Styles.Has(style.Table, s) {
					add(Warning, "unknown_style", at, "no table style %q (styles: %s)", s, strings.Join(b.Styles.Names(style.Table), ", "))
				}
			default:
				if !b.Styles.Has(style.Paragraph, s) {
					add(Warning, "unknown_style", at, "no paragraph style %q", s)
				}
			}
			for _, name := range bundle.DiagramBlockFiles(bl, have) {
				if _, ok := b.Files[name]; !ok {
					what := "diagram style sheet"
					switch {
					case name == path.Clean(bl.DiagramSpec()):
						what = "diagram spec"
					case bundle.DataName(name):
						what = "diagram data file"
					}
					add(Error, "missing_asset", at, "%s %s is not in the bundle", what, name)
				}
			}
			if bl.Kind == model.Footnote {
				if notes[bl.Label] {
					add(Error, "duplicate_note", at, "footnote [^%s] defined twice", bl.Label)
				}
				notes[bl.Label] = true
			}
			if u := bl.Attr.Get("unmapped"); u != "" {
				add(Warning, "unmapped", at, "the text of a %s InQuire does not model, kept as a plain paragraph", u)
			}
			if bl.Kind == model.Raw && bl.Lang == "raw" {
				if bl.Text != "" {
					add(Warning, "raw_text", at, "a %s holding text (%q) shown only as a passthrough block: "+
						"exported to its own format as it was, its text lost to any other", bl.Attr.Get("kind"), bl.Text)
				}
				if !hasPassthrough(b) {
					add(Warning, "passthrough_missing", at, "passthrough block (%s) but the bundle has no passthrough/ source: it is dropped on export",
						bl.Attr.Get("kind"))
				} else if k := bl.Attr.Get("kind"); bl.Text == "" && !emptyKinds[k] { // (with text: raw_text says it)
					add(Warning, "raw_block", at, "kept as a passthrough block (%s): "+
						"only an export to its own format keeps it, other formats leave it out", k)
				}
			}
			var inl []model.Inline
			inl = append(inl, bl.Inlines...)
			for _, r := range bl.Rows {
				for _, c := range r {
					inl = append(inl, c...)
				}
			}
			checkInlines(b, inl, at, allIDs, refs, add)
			return true
		})
	}
	for r := range refs {
		if !notes[r] {
			add(Error, "missing_note", "", "footnote [^%s] is referred to but has no text", r)
		}
	}
	for n := range notes {
		if !refs[n] {
			add(Warning, "unused_note", "", "footnote [^%s] is never referred to", n)
		}
	}
	// layout's frames name styles too
	for name, m := range b.Layout.Masters {
		for _, f := range m.Frames {
			if f.Style != "" && !b.Styles.Has(style.Paragraph, f.Style) {
				add(Warning, "unknown_style", "", "master %s frame %s: no paragraph style %q", name, f.Name, f.Style)
			}
		}
	}
	ps = append(ps, layoutFields(b)...)
	ps = append(ps, spanProblems(b)...)
	ps = append(ps, passthroughLoss(b)...)
	ps = append(ps, layerTraps(b)...)
	ps = append(ps, LayerKeys(b)...)
	ps = append(ps, shadowedLeading(b.Styles)...)
	ps = append(ps, spelling(b, addrs)...)
	ps = append(ps, numbering(b, addrs)...)
	ps = append(ps, contrast(b, addrs)...)
	ps = append(ps, figures(b, addrs)...)
	for _, p := range biblio.Problems(b) {
		sev := Warning
		if p.Error {
			sev = Error
		}
		ps = append(ps, Problem{Severity: sev, Code: p.Code, Address: p.Address, Message: p.Message})
	}
	sort.SliceStable(ps, func(i, j int) bool { return rank(ps[i].Severity) < rank(ps[j].Severity) })
	return ps
}

// emptyKinds are the passthrough blocks that hold nothing to lose
// elsewhere when they have no text: an empty paragraph, a section's end.
var emptyKinds = map[string]bool{"w:p": true, "text:p": true, "text:h": true, "w:sectPr": true}

func rank(s string) int { return map[string]int{Error: 0, Warning: 1, Info: 2}[s] }

func hasPassthrough(b *bundle.Bundle) bool {
	for name := range b.Files {
		if strings.HasPrefix(name, "passthrough/source.") {
			return true
		}
	}
	return false
}

type adder = func(sev, code, addr, msg string, args ...any)

func checkInlines(b *bundle.Bundle, ins []model.Inline, at string, ids, refs map[string]bool, add adder) {
	changes := 0
	var walk func([]model.Inline)
	walk = func(ins []model.Inline) {
		for _, in := range ins {
			if s := in.Attr.Style(); s != "" && in.Kind == model.Span && !b.Styles.Has(style.Character, s) && !KnownClasses[s] {
				add(Warning, "unknown_style", at, "no character style %q", s)
			}
			switch in.Kind {
			case model.Field:
				if _, is, err := barcode.Parse(in.Text); is {
					if err != nil {
						add(Warning, CodeBarcodeInvalid, at, "{{%s}}: %s", in.Text, err)
					}
				} else if target, ok := strings.CutPrefix(in.Text, "pageref:"); ok {
					// a page reference prints its target's page: the
					// target must be a block of the document
					if !ids[target] {
						add(Error, "broken_link", at, "page reference to #%s: no such id", target)
					}
				} else if !Builtin[in.Text] {
					if _, ok := b.Field(in.Text); !ok {
						add(Warning, "unknown_field", at, "{{%s}} has no value in data", in.Text)
					}
				}
			case model.Link:
				if strings.HasPrefix(in.URL, "#") && !ids[in.URL[1:]] {
					add(Error, "broken_link", at, "link to %s: no such id", in.URL)
				}
			case model.Image:
				u := in.URL
				if !strings.Contains(u, "://") && !strings.HasPrefix(u, "//") && !strings.HasPrefix(u, "data:") { // not a URL
					if _, ok := b.Files[u]; !ok {
						add(Error, "missing_asset", at, "picture %s is not in the bundle", u)
					}
				}
			case model.NoteRef:
				refs[in.Text] = true
			case model.Insert, model.Delete, model.Comment:
				changes++
			}
			walk(in.Children)
		}
	}
	walk(ins)
	if changes > 0 {
		add(Info, "tracked_changes", at, "%d tracked change(s) or comment(s) open", changes)
	}
}

// passthroughLoss warns of imported blocks that held pieces InQuire
// could not map (fields, bookmarks, drawings in a run) and that were
// edited: exporting to their format writes them without those pieces.
func passthroughLoss(b *bundle.Bundle) []Problem {
	data, ok := b.Files[office.IndexFile]
	if !ok {
		return nil
	}
	idx, err := office.ReadIndex(data)
	if err != nil {
		return []Problem{{Severity: Warning, Code: "passthrough_index", Message: "passthrough/index.toml: " + err.Error()}}
	}
	var ps []Problem
	for _, e := range idx.Blocks {
		if len(e.Carried) > 0 {
			// a carried piece survives an edit; only a piece an edit
			// dropped is lost, and it is named
			t, err := edit.Resolve(b.Doc, "#"+e.ID)
			if err == nil && t.Block == t.Top {
				present := carriedPieces(t.Block)
				for _, name := range e.Carried {
					if !present[name] {
						ps = append(ps, Problem{Severity: Warning, Code: "passthrough_lost", Address: "#" + e.ID,
							Message: "edited; on export it loses the carried piece " + name + " (an opaque inline an edit dropped)"})
					}
				}
			}
		}
		if e.Source == "" || len(e.Opaque) == 0 {
			continue
		}
		t, err := edit.Resolve(b.Doc, "#"+e.ID)
		if err != nil || t.Block != t.Top || office.Key(djot.WriteBlock(t.Block)) == e.Source {
			continue
		}
		ps = append(ps, Problem{Severity: Warning, Code: "passthrough_lost", Address: "#" + e.ID,
			Message: "edited; on export it loses what InQuire could not map in it: " + strings.Join(e.Opaque, ", ")})
	}
	return ps
}

// carriedPieces are the labels of the opaque inlines a block holds
// (in its paragraphs and its tables' cells).
func carriedPieces(b *model.Block) map[string]bool {
	out := map[string]bool{}
	var scan func(ins []model.Inline)
	scan = func(ins []model.Inline) {
		for _, in := range ins {
			if in.Kind == model.RawInline {
				if name := office.PieceName(in.Text); name != "" {
					out[name] = true
				}
			}
			scan(in.Children)
		}
	}
	model.Walk([]*model.Block{b}, func(bl, _ *model.Block) bool {
		scan(bl.Inlines)
		for _, row := range bl.Rows {
			for _, cell := range row {
				scan(cell)
			}
		}
		return true
	})
	return out
}

// shadowedLeading warns of the paragraph styles whose leading does
// nothing: a line height set beside it rules over it (a leading over an
// inherited line height rules over that; docs/DESIGN.md §4).
func shadowedLeading(s *style.Sheet) []Problem {
	var ps []Problem
	for _, n := range s.Names(style.Paragraph) {
		own := s.Get(style.Paragraph, n)
		if own == nil || own.Leading == nil || own.LineHeight == nil {
			continue
		}
		ps = append(ps, Problem{Severity: Warning, Code: "shadowed_leading", Address: "[paragraph." + n + "]",
			Message: fmt.Sprintf("leading = %g does nothing: line-height = %q beside it rules over it; drop one of them",
				*own.Leading, *own.LineHeight)})
	}
	return ps
}
