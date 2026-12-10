package xliff

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/djot"
	"github.com/LaPingvino/inquire/model"
)

// File is an XLIFF file as read: its languages and its units, with the
// groups around them.
type File struct {
	SrcLang, TrgLang string
	Original         string
	Root             *Group
	Units            map[string]*Unit
	anyTarget        bool // a unit has a target
}

// Group is a <group>, or the file itself (Root).
type Group struct {
	ID    string
	Attrs map[string]string // the inq: attributes
	Items []any             // *Group or *Unit, in order
}

// Unit is a <unit>.
type Unit struct {
	ID        string
	Attrs     map[string]string // the inq: attributes
	Translate bool              // translate="no" says false
	Source    []model.Inline
	Target    []model.Inline
	HasTarget bool // a target with text
	// Refused: the unit is translate="no" and has a target all the
	// same; the target is kept here but never used (HasTarget false):
	// a quotation from a published source takes its authorised
	// translation, not one made anew
	Refused bool
	Notes   []string
	Data    map[string]string // the original data, by id
}

// Text is the unit's text in the target language when it has one, else
// in the source's.
func (u *Unit) Text() []model.Inline {
	if u.HasTarget {
		return u.Target
	}
	return u.Source
}

// Parse reads an XLIFF 2.x file.
//
//nolint:gocyclo // one case an element
func Parse(data []byte) (*File, error) {
	d := xml.NewDecoder(bytes.NewReader(data))
	f := &File{Units: map[string]*Unit{}}
	var stack []*Group
	seenRoot := false
	for {
		tok, err := d.Token()
		if err != nil {
			if errors.Is(err, io.EOF) {
				break
			}
			return nil, err
		}
		se, ok := tok.(xml.StartElement)
		if !ok {
			if ee, ok := tok.(xml.EndElement); ok && ee.Name.Local == "group" && len(stack) > 1 {
				stack = stack[:len(stack)-1]
			}
			continue
		}
		switch se.Name.Local {
		case "xliff":
			seenRoot = true
			if v := get(se, "version"); v != "" && !strings.HasPrefix(v, "2.") {
				return nil, fmt.Errorf("xliff: version %s: only XLIFF 2 is read", v)
			}
			f.SrcLang, f.TrgLang = get(se, "srcLang"), get(se, "trgLang")
		case "file":
			if f.Root == nil {
				f.Original = get(se, "original")
				f.Root = &Group{Attrs: map[string]string{}}
				stack = []*Group{f.Root}
			}
		case "group":
			if len(stack) == 0 {
				continue
			}
			g := &Group{ID: get(se, "id"), Attrs: inqAttrs(se)}
			top := stack[len(stack)-1]
			top.Items = append(top.Items, g)
			stack = append(stack, g)
		case "unit":
			if len(stack) == 0 {
				continue
			}
			u, err := readUnit(d, se)
			if err != nil {
				return nil, err
			}
			top := stack[len(stack)-1]
			top.Items = append(top.Items, u)
			if _, dup := f.Units[u.ID]; dup {
				return nil, fmt.Errorf("xliff: unit %q twice", u.ID)
			}
			f.Units[u.ID] = u
			f.anyTarget = f.anyTarget || u.HasTarget
		}
	}
	if !seenRoot || f.Root == nil {
		return nil, errors.New("xliff: no <xliff> with a <file>")
	}
	return f, nil
}

func get(se xml.StartElement, local string) string {
	for _, a := range se.Attr {
		if a.Name.Local == local && (a.Name.Space == "" || a.Name.Space == "xml") {
			return a.Value
		}
	}
	return ""
}

func inqAttrs(se xml.StartElement) map[string]string {
	m := map[string]string{}
	for _, a := range se.Attr {
		if a.Name.Space == InqNS {
			m[a.Name.Local] = a.Value
		}
	}
	return m
}

// readUnit reads a unit to its end tag. The original data is read
// before the segments (the schema's order); a segment's text is read
// as tokens and made inlines once the unit is whole.
//
//nolint:gocyclo // one case an element
func readUnit(d *xml.Decoder, start xml.StartElement) (*Unit, error) {
	u := &Unit{ID: get(start, "id"), Attrs: inqAttrs(start), Translate: get(start, "translate") != "no"}
	data := map[string]string{}
	var src, trg []xml.Token
	var into *[]xml.Token
	var dataID string
	var inNote, inData bool
	var buf strings.Builder
	depth := 0
	for {
		tok, err := d.Token()
		if err != nil {
			return nil, fmt.Errorf("xliff: unit %q: %w", u.ID, err)
		}
		tok = xml.CopyToken(tok)
		switch t := tok.(type) {
		case xml.StartElement:
			switch {
			case into != nil:
				depth++
				*into = append(*into, t)
			case t.Name.Local == "source":
				into, depth = &src, 0
			case t.Name.Local == "target":
				into, depth = &trg, 0
			case t.Name.Local == "note":
				inNote = true
				buf.Reset()
			case t.Name.Local == "data":
				inData, dataID = true, get(t, "id")
				buf.Reset()
			}
		case xml.EndElement:
			switch {
			case into != nil && depth > 0:
				depth--
				*into = append(*into, t)
			case into != nil:
				into = nil
			case t.Name.Local == "note":
				inNote = false
				u.Notes = append(u.Notes, buf.String())
			case t.Name.Local == "data":
				inData = false
				data[dataID] = buf.String()
			case t.Name.Local == "unit":
				u.Data = data
				u.Source = inlinesOf(src, data)
				u.Target = inlinesOf(trg, data)
				u.HasTarget = strings.TrimSpace(model.PlainText(u.Target)) != "" || hasCode(u.Target)
				if u.HasTarget && !u.Translate {
					u.HasTarget, u.Refused = false, true
				}
				return u, nil
			}
		case xml.CharData:
			switch {
			case into != nil:
				*into = append(*into, t)
			case inNote || inData:
				buf.Write(t)
			}
		}
	}
}

// hasCode reports whether the inlines hold anything but text (a target
// of only a picture is a target).
func hasCode(ins []model.Inline) bool {
	for _, in := range ins {
		if in.Kind != model.Text && in.Kind != model.SoftBreak {
			return true
		}
	}
	return false
}

// inlinesOf makes a segment's tokens inlines: text, <pc> as the inline
// its original data opens and closes, <ph> as the inline it stands for,
// <mrk> and others as their content.
func inlinesOf(toks []xml.Token, data map[string]string) []model.Inline {
	var out []model.Inline
	for i := 0; i < len(toks); i++ {
		switch t := toks[i].(type) {
		case xml.CharData:
			out = appendText(out, string(t))
		case xml.StartElement:
			end := matching(toks, i)
			inner := toks[i+1 : end]
			switch t.Name.Local {
			case "pc":
				kids := inlinesOf(inner, data)
				start, okS := data[get(t, "dataRefStart")]
				stop, okE := data[get(t, "dataRefEnd")]
				if shell, ok := shellOf(start, stop); okS && okE && ok {
					shell.Children = kids
					out = append(out, shell)
				} else {
					out = appendAll(out, kids)
				}
			case "ph":
				if d, ok := data[get(t, "dataRef")]; ok {
					out = appendAll(out, djot.ParseInlines(d))
				}
			default: // mrk, sc, ec, cp: their text
				out = appendAll(out, inlinesOf(inner, data))
			}
			i = end
		}
	}
	return out
}

// matching is the index of the end tag of the element starting at i.
func matching(toks []xml.Token, i int) int {
	depth := 0
	for j := i; j < len(toks); j++ {
		switch toks[j].(type) {
		case xml.StartElement:
			depth++
		case xml.EndElement:
			depth--
			if depth == 0 {
				return j
			}
		}
	}
	return len(toks) - 1
}

// shellOf is the inline that start … stop make around some text.
func shellOf(start, stop string) (model.Inline, bool) {
	ins := djot.ParseInlines(start + sentinel + stop)
	if len(ins) != 1 || len(ins[0].Children) == 0 {
		return model.Inline{}, false
	}
	return ins[0], true
}

func appendText(out []model.Inline, s string) []model.Inline {
	if s == "" {
		return out
	}
	if n := len(out); n > 0 && out[n-1].Kind == model.Text {
		out[n-1].Text += s
		return out
	}
	return append(out, model.T(s))
}

func appendAll(out, ins []model.Inline) []model.Inline {
	for _, in := range ins {
		if in.Kind == model.Text {
			out = appendText(out, in.Text)
		} else {
			out = append(out, in)
		}
	}
	return out
}

// Bundle is the document the file alone rebuilds (Doc), its title
// and language the translation's.
func (f *File) Bundle() (*bundle.Bundle, error) {
	blocks := f.Doc().Blocks
	text := djot.Write(blocks)
	if u, ok := f.Units["meta.front"]; ok && u.Data["d1"] != "" {
		text = "+++\n" + u.Data["d1"] + "+++\n" + text
	}
	b, err := bundle.Parse(text)
	if err != nil {
		return nil, err
	}
	b.SetBlocks(blocks) // the same text: keeps the tree it was written from
	if f.translated() {
		b.Meta.Lang = f.TrgLang
	} else if b.Meta.Lang == "" && f.SrcLang != "und" {
		b.Meta.Lang = f.SrcLang
	}
	if u, ok := f.Units["meta.title"]; ok {
		b.Meta.Title = model.PlainText(u.Text())
	}
	var refused []string
	for id, u := range f.Units {
		if u.Refused {
			refused = append(refused, id)
		}
	}
	sort.Strings(refused)
	for _, id := range refused {
		b.Notes = append(b.Notes, "unit "+id+": its target ignored, the source text kept: "+
			"a quotation from a published source (translate=\"no\") takes its authorised translation, not a new one")
	}
	return b, nil
}

// translated reports whether the file has a target language and a unit
// translated into it.
func (f *File) translated() bool {
	return f.TrgLang != "" && f.anyTarget
}

// Doc rebuilds the document from the file alone: the groups' and
// units' inq: attributes say what each was; each unit's text is its
// target where it has one. A file not made by InQuire becomes a
// paragraph a unit.
func (f *File) Doc() *model.Doc {
	return &model.Doc{Blocks: blocksOf(f.Root.Items, f)}
}

func blocksOf(items []any, f *File) []*model.Block {
	var out []*model.Block
	var source string // a quote's source unit, for the quote around it
	for _, it := range items {
		switch x := it.(type) {
		case *Unit:
			switch x.Attrs["kind"] {
			case "block":
				out = append(out, djot.Parse(x.Data["d1"]).Blocks...)
			case "source":
				source = djot.WriteInlines(x.Text())
			case "title", "cell", "front":
			default:
				bl := &model.Block{Kind: model.Para, Inlines: x.Text()}
				if x.Attrs["kind"] == "heading" {
					bl.Kind = model.Heading
					bl.Level, _ = strconv.Atoi(x.Attrs["level"])
				}
				bl.Attr = attrOf(x.Attrs["attr"])
				if !x.HasTarget && f.translated() && f.SrcLang != "und" {
					bl.Attr.Set("lang", f.SrcLang) // left in the source language
				}
				out = append(out, bl)
			}
		case *Group:
			bl := groupBlock(x, f)
			if bl.Kind == model.Quote && source != "" {
				bl.Attr.Set("source", source)
			}
			source = ""
			out = append(out, bl)
		}
	}
	return out
}

func groupBlock(g *Group, f *File) *model.Block {
	bl := &model.Block{Attr: attrOf(g.Attrs["attr"])}
	switch g.Attrs["kind"] {
	case "list":
		bl.Kind = model.List
		bl.Ordered = g.Attrs["ordered"] == "yes"
		bl.Start, _ = strconv.Atoi(g.Attrs["start"])
		bl.Marker = g.Attrs["marker"]
		bl.Loose = g.Attrs["loose"] == "yes"
	case "item":
		bl.Kind = model.Item
	case "quote":
		bl.Kind = model.Quote
	case "footnote":
		bl.Kind = model.Footnote
		bl.Label = g.Attrs["label"]
	case "table":
		bl.Kind = model.Table
		bl.Header = g.Attrs["header"] == "yes"
		if a := g.Attrs["align"]; a != "" {
			bl.Align = strings.Split(a, ",")
		}
		for _, it := range g.Items {
			u, ok := it.(*Unit)
			if !ok || u.Attrs["kind"] != "cell" {
				continue
			}
			r, _ := strconv.Atoi(u.Attrs["row"])
			c, _ := strconv.Atoi(u.Attrs["col"])
			for len(bl.Rows) <= r {
				bl.Rows = append(bl.Rows, nil)
			}
			for len(bl.Rows[r]) <= c {
				bl.Rows[r] = append(bl.Rows[r], nil)
			}
			bl.Rows[r][c] = u.Text()
		}
		return bl
	default:
		bl.Kind = model.Div
	}
	bl.Children = blocksOf(g.Items, f)
	return bl
}

func attrOf(s string) model.Attr {
	if s == "" {
		return model.Attr{}
	}
	a, _, _, ok := djot.ParseAttr(s)
	if !ok {
		return model.Attr{}
	}
	return a
}
