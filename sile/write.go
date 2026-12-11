// Package sile reads and writes SILE's SIL documents (.sil): InQuire's
// document as SILE source that the sile typesetter (0.15) sets as a PDF,
// and SIL back as a document.
//
// A document written is SILE's plain class with InQuire's support code
// in it (inquire.lua): its styles are declared with styles.toml's
// properties (\inquire:style) and set as \style:Name{…} paragraphs and
// \charstyle:Name{…} spans; its masters are SILE master templates whose
// frames are the flow's, chained (next=), the frames the text does not
// flow into, the page frames and the sequence of masters declared with
// \inquire:frame, \inquire:page-frame and \inquire:sequence. Tables are
// \inquire:table, whose cells wrap. What SILE has no way to show is left
// out and reported in the bundle's notes.
package sile

import (
	"bytes"
	_ "embed"
	"encoding/hex"
	"image"
	_ "image/gif"  // pictures' sizes
	_ "image/jpeg" // pictures' sizes
	"image/png"
	"io"
	"math"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/BurntSushi/toml"
	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/images"
	"github.com/LaPingvino/inquire/internal/office"
	"github.com/LaPingvino/inquire/layout"
	"github.com/LaPingvino/inquire/model"
	"github.com/LaPingvino/inquire/style"
	"github.com/LaPingvino/inquire/units"
)

//go:embed inquire.lua
var support string

// Options are how a document is written.
type Options struct {
	// ShowChanges shows tracked changes (insertions underlined,
	// deletions struck through) instead of accepting them.
	ShowChanges bool
}

type writer struct {
	b      *bundle.Bundle
	o      Options
	sheet  *style.Sheet
	notes  map[string]*model.Block
	divs   map[string]*model.Block // the blocks of page frames, by name
	warned map[string]bool

	pw, ph float64
	margin units.Box
	width  float64 // the narrowest of the flow's frames: what pictures fit
	cjk    bool    // the text has CJK, in its fonts
	eoCJK  bool    // Esperanto set beside CJK: SILE 0.15 cannot write that PDF
}

// Write writes the document as SIL. The pictures it names are the
// bundle's paths (assets/…), beside the file.
func Write(b *bundle.Bundle, out io.Writer, opt Options) error {
	sheet := b.Styles
	if sheet == nil {
		sheet = style.Default()
	}
	w := &writer{b: b, o: opt, sheet: sheet, notes: map[string]*model.Block{}, divs: map[string]*model.Block{},
		warned: map[string]bool{}}
	w.pw, w.ph, w.margin = office.Page(b, sheet)
	model.Walk(b.Doc.Blocks, func(bl, _ *model.Block) bool {
		if bl.Kind == model.Footnote {
			w.notes[bl.Label] = bl
		}
		return true
	})
	lay := b.Layout
	if lay == nil {
		lay = &layout.Layout{}
	}
	var main []*model.Block
	for _, bl := range b.Doc.Blocks {
		if bl.Kind == model.Div && bl.Attr.Get("frame") != "" {
			if f, ok := lay.Anchored(bl.Attr.Get("frame")); ok && f.Anchor == layout.AnchorPage {
				w.divs[f.Name] = bl
				continue
			}
		}
		main = append(main, bl)
	}
	masters := w.masters(lay)
	w.width = math.Inf(1)
	for _, m := range masters {
		for _, f := range m.flow {
			w.width = min(w.width, f.w)
		}
	}

	body := w.blocks(main, ctx{})
	// SILE 0.15 (libtexpdf) fails on a CJK font's CFF data once Esperanto
	// is set, for the document or a span, whatever the font that asks
	var styles strings.Builder
	w.styles(&styles)
	w.eoCJK = (w.cjk || hasCJK(body) || strings.Contains(styles.String(), "CJK")) &&
		(langOf(b.Meta.Lang) == "eo" || strings.Contains(body, "lang=eo"))
	var s strings.Builder
	s.WriteString("% " + oneLine(b.Meta.Title) + "\n")
	s.WriteString("% Written by InQuire: typeset it with `sile` (a second run fills in the number of pages).\n")
	s.WriteString(`\begin` + params("class", "plain", "papersize", num(w.pw)+"pt x "+num(w.ph)+"pt") + "{document}\n")
	for _, p := range ownPackages {
		s.WriteString(`\use[module=packages.` + p + "]\n")
	}
	s.WriteString("\\lua{\n" + support + "}\n")
	if w.o.ShowChanges {
		s.WriteString("\\lua{inquire.showChanges = true}\n")
	}
	w.meta(&s)
	s.WriteString(styles.String())
	w.layout(&s, lay, masters)
	if w.eoCJK {
		s.WriteString("\\lua{inquire.skipLanguage.eo = true}\n")
		w.warn("Esperanto set without its hyphenation beside CJK text (SILE 0.15 fails to write the PDF with both)")
	}
	s.WriteString("\\nofolios\n\\inquire:start\n\n")
	s.WriteString(body)
	s.WriteString("\\inquire:end\n\\end{document}\n")
	_, err := io.WriteString(out, s.String())
	return err
}

// meta is the PDF's metadata and the document's language.
func (w *writer) meta(s *strings.Builder) {
	m := w.b.Meta
	for _, kv := range [][2]string{{"Title", m.Title}, {"Author", m.Author}} {
		if kv[1] != "" {
			s.WriteString(`\pdf:metadata` + params("key", kv[0], "value", kv[1]) + "\n")
		}
	}
	if m.Lang != "" && (!w.eoCJK || langOf(m.Lang) != "eo") {
		s.WriteString(`\language` + params("main", langOf(m.Lang)) + "\n")
	}
	// the rest of the metadata and the data, kept for InQuire
	rest := m
	rest.Title, rest.Author, rest.Kind = "", "", ""
	if rest.Lang == langOf(rest.Lang) && (!w.eoCJK || rest.Lang != "eo") { // a language not set is kept
		rest.Lang = ""
	}
	var buf bytes.Buffer
	if err := toml.NewEncoder(&buf).Encode(rest); err == nil && strings.TrimSpace(buf.String()) != "" {
		s.WriteString(w.carried([]string{"part", "meta"}, buf.String()) + "\n")
	}
	if b := w.b.Styles; b != nil && len(b.Page) > 0 {
		buf.Reset()
		if err := toml.NewEncoder(&buf).Encode(b.Page); err == nil {
			s.WriteString(w.carried([]string{"part", "styles-page"}, buf.String()) + "\n")
		}
	}
	if len(w.b.Data) > 0 {
		buf.Reset()
		if err := toml.NewEncoder(&buf).Encode(w.b.Data); err == nil {
			s.WriteString(w.carried([]string{"part", "data"}, buf.String()) + "\n")
		}
	}
}

// langOf is a language tag as SILE knows it: its language (nl, en).
func langOf(tag string) string {
	l, _, _ := strings.Cut(strings.ToLower(tag), "-")
	return l
}

// warn notes once what SILE has no way to show.
func (w *writer) warn(what string) {
	if !w.warned[what] {
		w.warned[what] = true
		w.b.Notes = append(w.b.Notes, "sile: "+what)
	}
}

// styles declares the document's styles.
func (w *writer) styles(s *strings.Builder) {
	for _, fam := range []string{style.Paragraph, style.Character, style.Table} {
		names := w.sheet.Names(fam)
		slices.Sort(names)
		// a style after the one it is based on
		done := map[string]bool{}
		var add func(string)
		add = func(n string) {
			if done[n] {
				return
			}
			done[n] = true
			p := w.sheet.Get(fam, n)
			if p == nil {
				return
			}
			if p.BasedOn != "" {
				add(p.BasedOn)
			}
			kv := append([]string{"name", n}, styleParams(*p)...)
			if fam != style.Paragraph {
				kv = append([]string{"family", fam}, kv...)
			}
			s.WriteString(`\inquire:style` + params(kv...) + "\n")
		}
		for _, n := range names {
			add(n)
		}
	}
}

// styleParams are a style's properties as styles.toml names them.
func styleParams(p style.Props) []string {
	var kv []string
	if p.BasedOn != "" {
		kv = append(kv, "based-on", p.BasedOn)
	}
	if p.Next != "" {
		kv = append(kv, "next", p.Next)
	}
	var a model.Attr
	style.SetDirect(&a, p, false)
	for _, k := range a.KV {
		kv = append(kv, k.Key, k.Value)
	}
	if p.Leading != nil {
		kv = append(kv, "leading", strconv.FormatFloat(*p.Leading, 'f', -1, 64))
	}
	b := func(k string, v *bool) {
		if v != nil {
			kv = append(kv, k, strconv.FormatBool(*v))
		}
	}
	b("mono", p.Mono)
	b("header-bold", p.HeaderBold)
	if p.OutlineLevel != nil {
		kv = append(kv, "outline-level", strconv.Itoa(*p.OutlineLevel))
	}
	if p.Border != nil {
		kv = append(kv, "border", *p.Border)
	}
	return kv
}

// Escape is text as SIL: its backslashes, braces and per cent signs
// escaped.
func Escape(s string) string {
	return strings.NewReplacer(`\`, `\\`, "{", `\{`, "}", `\}`, "%", `\%`).Replace(s)
}

// ownPackages are the packages every file InQuire writes uses.
var ownPackages = []string{"masters", "frametricks", "counters", "color", "raiselower", "rules", "lists", "footnotes",
	"url", "image", "svg", "verbatim", "pdf"}

// hexKey starts an option whose key and value are written in hex.
const hexKey = "inquire-hex-"

var (
	plainValue = regexp.MustCompile(`^[\p{L}\p{N}._#:/+@-]*$`)
	identifier = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_:-]*$`)
)

// styleCmd is the command that sets text in a style (cmd "style" or
// "charstyle"): \style:Name, or \style[name=…] for a name SIL's commands
// cannot have; kv are its own options.
func styleCmd(cmd, name string, kv ...string) string {
	if identifier.MatchString(name) {
		return `\` + cmd + ":" + name + params(kv...)
	}
	return `\` + cmd + params(append([]string{"name", name}, kv...)...)
}

// params are a command's options: [k=v,…], a value quoted when it has
// more than letters, digits and ._#:/+@-.
func params(kv ...string) string {
	if len(kv) == 0 {
		return ""
	}
	var parts []string
	for i := 0; i+1 < len(kv); i += 2 {
		k, v := kv[i], kv[i+1]
		if !identifier.MatchString(k) || strings.HasSuffix(v, `\`) || strings.Contains(v, `\"`) {
			// SIL cannot say it (a key is letters, digits, _ : -; a value's
			// one escape is \"): both in hex, read back as they were
			k, v = hexKey+hex.EncodeToString([]byte(k)), hex.EncodeToString([]byte(v))
		}
		if !plainValue.MatchString(v) {
			v = `"` + strings.ReplaceAll(v, `"`, `\"`) + `"`
		}
		parts = append(parts, k+"="+v)
	}
	return "[" + strings.Join(parts, ",") + "]"
}

func num(f float64) string { return strconv.FormatFloat(math.Round(f*100)/100, 'f', -1, 64) }

func ptStr(f float64) string { return num(f) + "pt" }

func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

// pictureSize is a picture's natural width in points (at 96 pixels an
// inch), 0 when it is not known.
func (w *writer) pictureSize(src string) float64 {
	data, ok := w.b.Files[src]
	if !ok {
		return 0
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return 0
	}
	return float64(cfg.Width) * 0.75
}

// shows reports whether SILE shows a picture of this kind.
func shows(src string) bool {
	switch strings.ToLower(path.Ext(src)) {
	case ".png", ".jpg", ".jpeg", ".pdf", ".svg":
		return true
	}
	return false
}

// PNGView is b with the pictures SILE cannot show (GIF, BMP, TIFF, WebP
// …) as PNGs beside them, which the pictures name instead; b itself when
// there are none.
func PNGView(b *bundle.Bundle) *bundle.Bundle {
	drawn := map[string]string{}
	model.WalkInlines(b.Doc.Blocks, func(in *model.Inline) {
		data, ok := b.Files[in.URL]
		if in.Kind != model.Image || !ok || shows(in.URL) || drawn[in.URL] != "" {
			return
		}
		img, err := images.Decode(data, in.URL)
		if err != nil {
			return
		}
		var buf bytes.Buffer
		if png.Encode(&buf, img) == nil {
			drawn[in.URL] = buf.String()
		}
	})
	if len(drawn) == 0 {
		return b
	}
	nb := *b
	nb.Files = make(map[string][]byte, len(b.Files)+len(drawn))
	for k, v := range b.Files {
		nb.Files[k] = v
	}
	names := map[string]string{}
	for u, data := range drawn {
		name := u + ".png"
		nb.Files[name] = []byte(data)
		delete(nb.Files, u)
		names[u] = name
	}
	nb.Doc = &model.Doc{Blocks: model.CloneBlocks(b.Doc.Blocks)}
	model.WalkInlines(nb.Doc.Blocks, func(in *model.Inline) {
		if name, ok := names[in.URL]; ok && in.Kind == model.Image {
			in.URL = name
		}
	})
	return &nb
}

func isSVG(src string) bool { return strings.EqualFold(path.Ext(src), ".svg") }

// hasCJK says whether text has Han, kana or hangul in it.
func hasCJK(text string) bool {
	for _, r := range text {
		if unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Hangul) {
			return true
		}
	}
	return false
}
