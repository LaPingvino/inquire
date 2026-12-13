package diagram

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"
	"sync"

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
	// files are the sheet files read for it (the file and those it
	// extends), by name
	files map[string][]byte
}

// chooseSheet sets opt's sheets for a block (Style, DefaultStyle,
// Lookup) and says the sheet InqWire draws it in (inqwire.SheetFor),
// with the fit it takes ("" none: the target as given). The error is
// the spec's: it does not read.
func chooseSheet(ctx context.Context, b *model.Block, src Source, doc Doc, opt *inqwire.Options, rec *reads) (Sheet, string, error) {
	var host, house Sheet
	if name := b.Attr.Get("style"); strings.TrimSpace(name) != "" {
		host = resolveSheet(name, SheetBlock, doc.Files, rec)
		opt.Style = host.Sheet
		opt.NoStyle = host.Err != nil
	}
	if opt.Style == nil && !opt.NoStyle {
		house = resolveSheet(doc.Style, SheetDoc, doc.Files, rec)
		opt.DefaultStyle = house.Sheet
	}
	spec := &reads{}
	opt.Lookup = lookup(doc.Files, src.dir(), spec, rec)
	use, err := inqwire.SheetFor(ctx, src.Data, *opt)
	// what InqWire reads later (Draw; Ask, from more than one goroutine)
	// is recorded in rec alone
	opt.Lookup = lookup(doc.Files, src.dir(), nil, rec)
	if err != nil {
		return Sheet{}, "", spec.noFile(err)
	}
	var sh Sheet
	switch {
	case use.From == inqwire.SheetHost || use.From == inqwire.SheetNone: // (none when style= cannot be used)
		sh = host
	case use.From == inqwire.SheetSpec || use.Err != nil:
		sh = Sheet{Name: use.Named, Sheet: use.Sheet, Err: use.Err, files: spec.sheets}
	default: // the house sheet; one that cannot be used is said all the same, the spec naming none
		sh = house
	}
	sh.From = cmp(fromLabel[use.From], sh.From, SheetSpec)
	if sh.Name == "" {
		sh.From = ""
	}
	return sh, use.Fit, nil
}

// lookup is InqWire's lookup over the bundle's files (Options.Lookup):
// a sheet (a name ending in .toml) from the bundle's top (style.
// FSLookup's way), a data file (a map's [areas] geojson) beside the
// spec's file (dir), else from the top (bundle.FindData); ErrNoFile
// (NoFileError) for one it lacks. Each name looked for is recorded in
// the recorders given (nil: not).
func lookup(files map[string][]byte, dir string, recs ...*reads) iwstyle.Lookup {
	return func(name string) ([]byte, error) {
		if bundle.DataName(name) {
			found, data, ok, tried := bundle.FindData(name, dir, func(n string) ([]byte, bool) { d, ok := files[n]; return d, ok })
			for _, r := range recs {
				r.data(found, data, ok, tried)
			}
			if !ok {
				return nil, &NoFileError{found}
			}
			return data, nil
		}
		name = path.Clean(name)
		data, ok := files[name]
		for _, r := range recs {
			r.sheet(name, data, ok)
		}
		if !ok {
			return nil, &NoFileError{name}
		}
		return data, nil
	}
}

// reads records the bundle's files a diagram looked for: each by name,
// found or not (for the cache: Cache, stamp), the sheet files and data
// files found, and the data files not found. It is safe for concurrent
// use (Ask reads from several goroutines); a nil *reads records
// nothing.
type reads struct {
	mu     sync.Mutex
	looked map[string]looked
	sheets map[string][]byte
	datas  map[string][]byte
	missed []string // data files not found, as first tried
}

// looked is a file looked for: its bytes, and whether it was there.
type looked struct {
	data []byte
	ok   bool
}

func (r *reads) saw(name string, data []byte, ok bool) {
	if r.looked == nil {
		r.looked = map[string]looked{}
	}
	r.looked[name] = looked{data, ok}
}

// sheet records a sheet file looked for.
func (r *reads) sheet(name string, data []byte, ok bool) {
	if r == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.saw(name, data, ok)
	if ok {
		if r.sheets == nil {
			r.sheets = map[string][]byte{}
		}
		r.sheets[name] = data
	}
}

// data records a data file looked for: the names tried before it
// (absent), and it, found or not.
func (r *reads) data(name string, data []byte, ok bool, tried []string) {
	if r == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, n := range tried {
		r.saw(n, nil, false)
	}
	r.saw(name, data, ok)
	if !ok {
		if !slices.Contains(r.missed, name) {
			r.missed = append(r.missed, name)
		}
		return
	}
	if r.datas == nil {
		r.datas = map[string][]byte{}
	}
	r.datas[name] = data
}

// spec records the spec's own file looked for.
func (r *reads) spec(name string, data []byte, ok bool) {
	if r == nil || name == "" {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.saw(name, data, ok)
}

// dataFiles are the data files found, by name (a copy).
func (r *reads) dataFiles() map[string][]byte {
	r.mu.Lock()
	defer r.mu.Unlock()
	return maps.Clone(r.datas)
}

// noFile is err, a spec that does not read, as the data file it lacks
// when it lacks one (NoFileError: InqWire says only its name in the
// spec's error, maplang.Error): check says that as missing_asset.
func (r *reads) noFile(err error) error {
	if err == nil || errors.Is(err, ErrNoFile) || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.missed) > 0 {
		return &NoFileError{r.missed[0]}
	}
	return err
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
	return resolveSheet(name, from, files, nil)
}

// resolveSheet is ResolveSheet, what it looks for recorded in rec.
func resolveSheet(name, from string, files map[string][]byte, rec *reads) Sheet {
	s := Sheet{Name: strings.TrimSpace(name), From: from}
	if s.Name == "" {
		return Sheet{}
	}
	own := &reads{}
	s.Sheet, s.Err = iwstyle.Resolve(s.Name, lookup(files, "", own, rec))
	s.files = own.sheets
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
