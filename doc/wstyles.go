package doc

import (
	"strings"
	"unicode/utf16"

	"github.com/LaPingvino/inquire/style"
	"github.com/LaPingvino/inquire/units"
)

// builtin are Word's built-in styles InQuire has: InQuire's name, Word's
// number (sti) and English name, its family.
var builtin = []struct {
	name, word string
	sti        int
	char       bool
}{
	{"Normal", "Normal", 0, false},
	{"Heading1", "heading 1", 1, false}, {"Heading2", "heading 2", 2, false}, {"Heading3", "heading 3", 3, false},
	{"Heading4", "heading 4", 4, false}, {"Heading5", "heading 5", 5, false}, {"Heading6", "heading 6", 6, false},
	{"Heading7", "heading 7", 7, false}, {"Heading8", "heading 8", 8, false}, {"Heading9", "heading 9", 9, false},
	{"FootnoteText", "footnote text", 29, false},
	{"Header", "header", 31, false},
	{"Footer", "footer", 32, false},
	{"Caption", "caption", 34, false},
	{"FootnoteReference", "footnote reference", 38, true},
	{"EndnoteReference", "endnote reference", 42, true},
	{"EndnoteText", "endnote text", 43, false},
	{"ListBullet", "List Bullet", 48, false},
	{"ListNumber", "List Number", 49, false},
	{"Title", "Title", 62, false},
	{"DefaultParagraphFont", "Default Paragraph Font", 65, true},
	{"BodyText", "Body Text", 66, false},
	{"Subtitle", "Subtitle", 74, false},
	{"BlockText", "Block Text", 84, false},
	{"Hyperlink", "Hyperlink", 85, true},
	{"FollowedHyperlink", "FollowedHyperlink", 86, true},
	{"Strong", "Strong", 87, true},
	{"Emphasis", "Emphasis", 88, true},
	{"PlainText", "Plain Text", 90, false},
}

// builtinBySti is InQuire's name of a built-in style by its sti ("" if
// none).
func builtinBySti(sti int) string {
	for _, b := range builtin {
		if b.sti == sti {
			return b.name
		}
	}
	return ""
}

const (
	stiUser       = 0x0FFE
	istdFirstFree = 15 // the istds below are Word's fixed ones
)

// wstyle is a style being written.
type wstyle struct {
	name string
	char bool
	sti  int
	word string // its name in the file
}

// outStyles are the styles written, by istd: Normal, the headings,
// Default Paragraph Font in their fixed places, then those the text uses.
type outStyles struct {
	w     *writer
	byIst []*wstyle
	index map[string]int // "p/Name" or "c/Name" → istd
}

func newOutStyles(w *writer) *outStyles {
	o := &outStyles{w: w, byIst: make([]*wstyle, istdFirstFree), index: map[string]int{}}
	for i := 0; i <= 9; i++ {
		b := builtin[i]
		o.byIst[i] = &wstyle{name: b.name, sti: b.sti, word: b.word}
		o.index["p/"+b.name] = i
	}
	o.byIst[istdDefChar] = &wstyle{name: "DefaultParagraphFont", char: true, sti: stiDefPF, word: "Default Paragraph Font"}
	o.index["c/DefaultParagraphFont"] = istdDefChar
	return o
}

func (o *outStyles) add(name string, char bool) int {
	key := "p/" + name
	if char {
		key = "c/" + name
	}
	if i, ok := o.index[key]; ok {
		return i
	}
	s := &wstyle{name: name, char: char, sti: stiUser, word: name}
	for _, b := range builtin {
		if b.name == name && b.char == char {
			s.sti, s.word = b.sti, b.word
		}
	}
	i := len(o.byIst)
	o.byIst = append(o.byIst, s)
	o.index[key] = i
	fam := style.Paragraph
	if char {
		fam = style.Character
	}
	if p := o.w.sheet.Get(fam, name); p != nil && p.BasedOn != "" && p.BasedOn != name {
		o.add(p.BasedOn, char)
	}
	if p := o.w.sheet.Get(fam, name); p != nil && p.Next != "" && p.Next != name && !char {
		o.add(p.Next, char)
	}
	return i
}

// para is a paragraph style's istd, added when new.
func (o *outStyles) para(name string) int { return o.add(name, false) }

// char is a character style's istd, added when new.
func (o *outStyles) char(name string) int { return o.add(name, true) }

// stsh is the style sheet: the STSHI, then each style's STD.
func (o *outStyles) stsh() []byte {
	// a based-on style may add others: name the styles first
	for i := 0; i < len(o.byIst); i++ {
		if s := o.byIst[i]; s != nil {
			o.upx(s)
		}
	}
	out := le.AppendUint16(nil, 18)
	out = le.AppendUint16(out, uint16(len(o.byIst)))
	out = le.AppendUint16(out, 10) // cbSTDBaseInFile: Word 97's
	out = le.AppendUint16(out, 1)  // fStdStylenamesWritten
	out = le.AppendUint16(out, 0x5B)
	out = le.AppendUint16(out, istdFirstFree)
	out = le.AppendUint16(out, 2)
	out = append(out, 0, 0, 0, 0, 0, 0) // the default fonts: the font table's first
	for _, s := range o.byIst {
		if s == nil {
			out = le.AppendUint16(out, 0)
			continue
		}
		std := o.std(s)
		out = le.AppendUint16(out, uint16(len(std)))
		out = append(out, std...)
	}
	return out
}

// upx are a style's paragraph and character properties as sprms.
func (o *outStyles) upx(s *wstyle) (papx, chpx []byte) {
	fam := style.Paragraph
	if s.char {
		fam = style.Character
	}
	p := style.Props{}
	if own := o.w.sheet.Get(fam, s.name); own != nil {
		p = *own
	}
	if s.name == "Normal" && !s.char { // over Word's defaults (Times New Roman 10pt), not InQuire's
		p = o.w.sheet.Resolve(style.Paragraph, "Normal")
		if p.Font == nil {
			f := o.w.fonts[0]
			p.Font = &f
		}
		if p.Size == nil {
			p.Size = &defaultSize
		}
	}
	var pg, cg grpprl
	if !s.char {
		if s.sti >= 1 && s.sti <= 9 && p.OutlineLevel == nil {
			lvl := s.sti
			p.OutlineLevel = &lvl
		}
		paraSprms(&pg, p)
		if s.name == "Normal" {
			pg.b(sprmPFWidowCtrl, 1)
		}
	}
	charSprms(&cg, p, o.w.font)
	switch s.name {
	case "FootnoteReference", "EndnoteReference":
		cg.b(sprmCIss, 1)
	case "Hyperlink":
		if p.Color == nil {
			color(&cg, "#0000FF")
		}
		if p.Underline == nil {
			cg.b(sprmCKul, 1)
		}
	}
	return pg, cg
}

var defaultSize = units.Length(11)

// std is a style's STD: its base (Word 97's 10 bytes), its name, its
// properties (UPXs).
func (o *outStyles) std(s *wstyle) []byte {
	papx, chpx := o.upx(s)
	stk, cupx := stkPara, 2
	base, next := istdNil, 0
	fam := style.Paragraph
	if s.char {
		stk, cupx, base, next = stkChar, 1, istdDefChar, 0
		fam = style.Character
	}
	if s.name == "DefaultParagraphFont" {
		base = istdNil
	}
	if p := o.w.sheet.Get(fam, s.name); p != nil && p.BasedOn != "" {
		if i, ok := o.index[fam[:1]+"/"+p.BasedOn]; ok && i != o.index[fam[:1]+"/"+s.name] {
			base = i
		}
	} else if !s.char && s.name != "Normal" {
		base = 0
	}
	if !s.char {
		next = o.index["p/"+s.name]
		if p := o.w.sheet.Get(fam, s.name); p != nil && p.Next != "" {
			if i, ok := o.index["p/"+p.Next]; ok {
				next = i
			}
		} else if s.sti >= 1 && s.sti <= 9 {
			next = 0
		}
	}
	b := le.AppendUint16(nil, uint16(s.sti&0x0FFF))
	b = le.AppendUint16(b, uint16(stk|base<<4))
	b = le.AppendUint16(b, uint16(cupx|next<<4))
	b = le.AppendUint16(b, 0) // bchUpe, set below
	b = le.AppendUint16(b, 0)
	name := utf16.Encode([]rune(s.word))
	b = le.AppendUint16(b, uint16(len(name)))
	for _, u := range name {
		b = le.AppendUint16(b, u)
	}
	b = append(b, 0, 0)
	upx := func(data []byte) {
		if len(b)%2 == 1 {
			b = append(b, 0)
		}
		b = le.AppendUint16(b, uint16(len(data)))
		b = append(b, data...)
	}
	if !s.char {
		upx(append(le.AppendUint16(nil, uint16(o.index["p/"+s.name])), papx...))
	}
	upx(chpx)
	if len(b)%2 == 1 {
		b = append(b, 0)
	}
	le.PutUint16(b[6:], uint16(len(b)))
	return b
}

// fontTable is the SttbfFfn: each font's FFN.
func (w *writer) fontTable() []byte {
	out := le.AppendUint16(nil, uint16(len(w.fonts)))
	out = le.AppendUint16(out, 0)
	for _, name := range w.fonts {
		ffn := ffnOf(name)
		out = append(out, byte(len(ffn)))
		out = append(out, ffn...)
	}
	return out
}

// ffnOf is a font's FFN: its family and pitch guessed from its name
// (Courier and other monospaced fonts fixed-pitch "modern", so that a
// reader without the font takes another monospaced one), with Courier
// New as the alternative of a Courier other than it.
func ffnOf(name string) []byte {
	l := strings.ToLower(name)
	prq, ff := byte(2), byte(2) // variable pitch, swiss
	switch {
	case strings.Contains(l, "courier") || strings.Contains(l, "mono") || strings.Contains(l, "consol") || l == "symbol":
		prq, ff = 1, 3
	case strings.Contains(l, "times") || strings.Contains(l, "serif") && !strings.Contains(l, "sans") ||
		strings.Contains(l, "georgia") || strings.Contains(l, "cambria") || strings.Contains(l, "garamond") || strings.Contains(l, "book"):
		ff = 1
	}
	b := []byte{prq | 0x04 | ff<<4}
	b = le.AppendUint16(b, 400)
	b = append(b, 0, 0) // chs ANSI; ixchSzAlt below
	b = append(b, make([]byte, 10+24)...)
	u := utf16.Encode([]rune(name))
	if len(u) > 60 {
		u = u[:60]
	}
	for _, c := range u {
		b = le.AppendUint16(b, c)
	}
	b = append(b, 0, 0)
	if strings.Contains(l, "courier") && l != "courier new" {
		b[4] = byte(len(u) + 1)
		for _, c := range utf16.Encode([]rune(monoFont)) {
			b = le.AppendUint16(b, c)
		}
		b = append(b, 0, 0)
	}
	return b
}
