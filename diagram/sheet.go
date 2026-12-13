package diagram

import (
	"context"
	"errors"
	"fmt"
	"path"
	"strings"

	"github.com/LaPingvino/inqwire"
	iwstyle "github.com/LaPingvino/inqwire/style"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/model"
)

// Style sheets (InqWire's docs/STYLES.md, "Which sheet"; docs/
// DIAGRAMS.md): a diagram is drawn in one sheet, the first of
//
//  1. the block's own, style= (a sheet InqWire ships by name, or a
//     .toml file in the bundle): InqWire's host sheet (Options.Style);
//  2. the one its spec names itself ([map] style, a DOT graph's style),
//     which InqWire finds through the bundle's files (Options.Lookup);
//  3. the document's house sheet (meta's diagram-style): InqWire's
//     default (Options.DefaultStyle), used only when the spec names
//     none.
//
// InQuire resolves the names it gives (style=, the house sheet) and
// InqWire chooses (inqwire.SheetFor), so InQuire reads no spec for its
// sheet. A sheet's fit ([style.fit] fit) is the block's when the block
// names none; the block's own fit= wins (Options.Fit).

// Where a diagram's sheet comes from (Sheet.From), as the fit note says
// it: InqWire's SheetHost, SheetSpec and SheetDefault.
const (
	SheetBlock = "style="         // the block's style=
	SheetSpec  = "its spec's"     // the spec's own [map] style or graph style
	SheetDoc   = "the document's" // meta's diagram-style
)

// fromLabel is the fit note's label for InqWire's SheetUse.From.
var fromLabel = map[string]string{inqwire.SheetHost: SheetBlock, inqwire.SheetSpec: SheetSpec, inqwire.SheetDefault: SheetDoc}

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

// none is the sheet InqWire is handed for a block whose style= cannot
// be used: no rules, so the diagram is drawn without a sheet, never in
// its spec's or the house sheet unsaid (as InqWire does with a sheet the
// spec names that it cannot use).
var none = &iwstyle.Sheet{}

// chooseSheet sets opt's sheets for a block (Style, DefaultStyle,
// Lookup) and says the sheet InqWire draws it in (inqwire.SheetFor),
// with the fit it takes ("" none: the target as given). The error is
// the spec's: it does not read.
func chooseSheet(ctx context.Context, b *model.Block, src Source, doc Doc, opt *inqwire.Options) (Sheet, string, error) {
	var host, house Sheet
	if name := b.Attr.Get("style"); strings.TrimSpace(name) != "" {
		host = ResolveSheet(name, SheetBlock, doc.Files)
		opt.Style = host.Sheet
		if host.Err != nil {
			opt.Style = none
		}
	}
	if opt.Style == nil {
		house = ResolveSheet(doc.Style, SheetDoc, doc.Files)
		opt.DefaultStyle = house.Sheet
	}
	read := map[string][]byte{}
	opt.Lookup = lookup(doc.Files, read)
	use, err := inqwire.SheetFor(ctx, src.Data, *opt)
	// what InqWire reads later is read from more than one goroutine
	// (Ask): not recorded
	opt.Lookup = lookup(doc.Files, nil)
	if err != nil {
		return Sheet{}, "", err
	}
	var sh Sheet
	switch {
	case use.From == inqwire.SheetHost: // (none when style= cannot be used)
		sh = host
	case use.From == inqwire.SheetSpec || use.Err != nil:
		sh = Sheet{Name: use.Named, Sheet: use.Sheet, Err: use.Err, Listed: src.Lang == model.DiagramInqWire, files: read}
	default: // the house sheet; one that cannot be used is said all the same, the spec naming none
		sh = house
	}
	sh.From = cmp(fromLabel[use.From], sh.From, SheetSpec)
	if sh.Name == "" {
		sh.From = ""
	}
	return sh, use.Fit, nil
}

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
		var where []string
		if se.Sheet != "" {
			where = append(where, se.Sheet)
		}
		if se.Line > 0 {
			where = append(where, fmt.Sprintf("line %d, column %d", se.Line, se.Col))
		}
		if se.Where != "" {
			where = append(where, "at "+se.Where)
		}
		msg := "the sheet does not read: "
		if len(where) > 0 {
			msg += strings.Join(where, ", ") + ": "
		}
		return msg + se.Msg
	case errors.Is(err, iwstyle.ErrUnknown):
		return strings.TrimPrefix(err.Error(), "inqwire: ")
	}
	return strings.Join(strings.Fields(strings.TrimPrefix(err.Error(), "inqwire: ")), " ")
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
