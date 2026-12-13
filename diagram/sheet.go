package diagram

import (
	"context"
	"errors"
	"path"
	"strings"
	"sync"

	"github.com/LaPingvino/inqwire/gv"
	"github.com/LaPingvino/inqwire/maplang"
	iwstyle "github.com/LaPingvino/inqwire/style"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/model"
)

// Style sheets (InqWire's docs/STYLES.md; docs/DIAGRAMS.md): a diagram
// is drawn in one sheet, the first of
//
//  1. the block's own, style= (a sheet InqWire ships by name, or a
//     .toml file in the bundle);
//  2. the one its spec names itself ([map] style, a DOT graph's style);
//  3. the document's house sheet (meta's diagram-style).
//
// InQuire resolves it and hands it to InqWire (Options.Style), so the
// order is InQuire's. A sheet's fit ([style.fit] fit) is the block's
// when the block names none; InqWire is handed the sheet without it, so
// the block's own fit= always wins.

// Where a diagram's sheet comes from (Sheet.From).
const (
	SheetBlock = "style="         // the block's style=
	SheetSpec  = "its spec's"     // the spec's own [map] style or graph style
	SheetDoc   = "the document's" // meta's diagram-style
)

// Sheet is the style sheet a diagram is drawn in: its name as written,
// where it came from (SheetBlock, SheetSpec, SheetDoc), the sheet, and
// why it could not be used (Err: the diagram is drawn without it then).
// The zero Sheet is none.
type Sheet struct {
	Name, From string
	Sheet      *iwstyle.Sheet
	Err        error
	// Listed: the bundle follows its files (bundle.DiagramFiles), so
	// check.Run says one that is missing; false for a DOT spec's own
	// sheet, whose name takes Graphviz to read
	Listed bool
	// files are the sheet files read for it (the file and those it
	// extends), by name
	files map[string][]byte
}

// dotMu keeps InqWire's DOT work (Graphviz, compiled to WebAssembly)
// to one call at a time: Graphviz is not safe for concurrent use, and
// InqWire does not lock for it.
var dotMu sync.Mutex

// lookup is InqWire's sheet lookup over the bundle's files: a name from
// the bundle's top (style.FSLookup's way), ErrNoFile for one it lacks;
// each file read is kept in got.
func lookup(files map[string][]byte, got map[string][]byte) iwstyle.Lookup {
	return func(name string) ([]byte, error) {
		name = path.Clean(name)
		data, ok := files[name]
		if !ok {
			return nil, &NoFileError{name}
		}
		if got != nil {
			got[name] = data
		}
		return data, nil
	}
}

// NoFileError is a file a diagram names that the bundle lacks; it is
// ErrNoFile.
type NoFileError struct{ Name string }

func (e *NoFileError) Error() string { return e.Name + ": " + ErrNoFile.Error() }
func (e *NoFileError) Unwrap() error { return ErrNoFile }

// base is the sheet a diagram is drawn in when the one chosen for it
// cannot be used: InqWire's own defaults (shipped "base"), handed to
// InqWire so that it does not look for the spec's own instead.
var base = func() *iwstyle.Sheet {
	sh, err := iwstyle.Resolve("base", nil)
	if err != nil {
		panic("inqwire ships no base sheet: " + err.Error())
	}
	return sh
}()

// ResolveSheet resolves a sheet by its name among files: a shipped
// sheet's name, or a .toml file and the files it extends. The files read
// are kept for the drawing's SVG (Embed).
func ResolveSheet(name, from string, files map[string][]byte) Sheet {
	s := Sheet{Name: strings.TrimSpace(name), From: from, Listed: true, files: map[string][]byte{}}
	if s.Name == "" {
		return Sheet{}
	}
	s.Sheet, s.Err = iwstyle.Resolve(s.Name, lookup(files, s.files))
	if s.Err != nil {
		s.Sheet = nil
	}
	return s
}

// sheetOf is the sheet a diagram is drawn in, in the order above.
func sheetOf(ctx context.Context, b *model.Block, src Source, doc Doc) Sheet {
	if name := b.Attr.Get("style"); strings.TrimSpace(name) != "" {
		return ResolveSheet(name, SheetBlock, doc.Files)
	}
	if name := specSheet(ctx, src); name != "" {
		s := ResolveSheet(name, SheetSpec, doc.Files)
		s.Listed = src.Lang == model.DiagramInqWire
		return s
	}
	return ResolveSheet(doc.Style, SheetDoc, doc.Files)
}

// specSheet is the sheet a spec names itself, "" for none (or a spec
// that does not read: Draw says that).
func specSheet(ctx context.Context, src Source) string {
	switch src.Lang {
	case model.DiagramDOT:
		dotMu.Lock()
		defer dotMu.Unlock()
		if s, err := gv.Parse(ctx, src.Data); err == nil {
			return s.StyleSheet
		}
	default:
		if m, err := maplang.Read(src.Data); err == nil {
			return m.Scene.StyleSheet
		}
	}
	return ""
}

// forInqWire is the sheet as InqWire is handed it: without its fit,
// which InQuire has read as the block's default (InqWire would apply it
// over the block's own fit=); base for one that cannot be used; nil for
// none.
func (s Sheet) forInqWire() *iwstyle.Sheet {
	if s.Name == "" {
		return nil
	}
	if s.Sheet == nil {
		return base
	}
	cp := *s.Sheet
	cp.Fit.Fit = ""
	return &cp
}

// setsFont reports whether the sheet names the drawing's face: a
// font-family for every element ("*") or the drawing.
func (s Sheet) setsFont() bool {
	if s.Sheet == nil {
		return false
	}
	for _, r := range s.Sheet.Rules {
		sel := r.Selector
		if _, ok := r.Props["font-family"]; ok && (sel.Type == "" || sel.Type == "drawing") && len(sel.Classes) == 0 && sel.ID == "" {
			return true
		}
	}
	return false
}

// String says the sheet for the fit note: "pocket-guide (the
// document's)", or why it was not used.
func (s Sheet) String() string {
	if s.Name == "" {
		return ""
	}
	if s.Err != nil {
		return s.Name + " (" + s.From + ") not used: " + SheetMessage(s.Err)
	}
	return s.Name + " (" + s.From + ")"
}

// SheetMessage says why a sheet could not be used: a file the bundle
// lacks, a name InqWire does not ship (the shipped sheets named), or
// what in the sheet does not read and where (style.Error's place).
func SheetMessage(err error) string {
	var se *iwstyle.Error
	switch {
	case errors.As(err, &se):
		where := se.Where
		if se.Sheet != "" {
			where = se.Sheet + ", at " + se.Where
		}
		return "the sheet does not read: " + where + ": " + se.Msg
	case errors.Is(err, iwstyle.ErrUnknown):
		return err.Error()
	}
	return strings.Join(strings.Fields(err.Error()), " ")
}

// SheetFiles are the sheet files a drawing keeps in its SVG: those its
// own sheet read, and the house sheet's (so a document read back from
// its pictures has them).
func (d *Drawn) sheetFiles(doc Doc) map[string][]byte {
	out := map[string][]byte{}
	for k, v := range d.Sheet.files {
		out[k] = v
	}
	if bundle.SheetFile(doc.Style) && d.Sheet.From != SheetDoc {
		for k, v := range ResolveSheet(doc.Style, SheetDoc, doc.Files).files {
			out[k] = v
		}
	}
	return out
}
