package sla

import (
	"crypto/sha256"
	"encoding/hex"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/internal/office"
	"github.com/LaPingvino/inquire/layout"
	"github.com/LaPingvino/inquire/model"
	"github.com/LaPingvino/inquire/style"
)

// IndexFile is where a bundle read with its source keeps what each story
// was when read: a hash of its blocks, by story ("main", or an anchored
// frame's name).
const IndexFile = "passthrough/sla-index"

// stories are a bundle's blocks by story: the main flow's, and each
// anchored page frame's.
func stories(b *bundle.Bundle) map[string][]*model.Block {
	out := map[string][]*model.Block{}
	var main []*model.Block
	for _, bl := range b.Doc.Blocks {
		if bl.Kind == model.Div && bl.Attr.Get("frame") != "" && b.Layout != nil {
			if f, ok := b.Layout.Anchored(bl.Attr.Get("frame")); ok && f.Anchor == layout.AnchorPage {
				out[f.Name] = bl.Children
				continue
			}
		}
		main = append(main, bl)
	}
	out["main"] = main
	return out
}

// storyHash is a hash of blocks as Djot.
func storyHash(bs []*model.Block) string {
	nb := bundle.New("document")
	nb.SetBlocks(model.CloneBlocks(bs))
	h := sha256.Sum256([]byte(nb.Content))
	return hex.EncodeToString(h[:8])
}

// index is the hashes of a bundle's stories, a line each.
func index(b *bundle.Bundle) []byte {
	var lines []string
	for name, bs := range stories(b) {
		lines = append(lines, name+"\t"+storyHash(bs))
	}
	lines = append(lines, "\x00meta\t"+metaHash(b), "\x00look\t"+lookHash(b))
	slices.Sort(lines)
	return []byte(strings.Join(lines, "\n") + "\n")
}

func metaHash(b *bundle.Bundle) string {
	m := b.Meta
	h := sha256.Sum256([]byte(m.Title + "\x00" + m.Author + "\x00" + m.Lang + "\x00" + m.Date))
	return hex.EncodeToString(h[:8])
}

// lookHash is a hash of the styles and the layout.
func lookHash(b *bundle.Bundle) string {
	st, lay := "", ""
	if b.Styles != nil {
		st, _ = b.Styles.Encode()
	}
	if b.Layout != nil {
		lay = b.Layout.Encode()
	}
	h := sha256.Sum256([]byte(st + "\x00" + lay))
	return hex.EncodeToString(h[:8])
}

func readIndex(data []byte) map[string]string {
	out := map[string]string{}
	for _, l := range strings.Split(string(data), "\n") {
		if k, v, ok := strings.Cut(l, "\t"); ok {
			out[k] = v
		}
	}
	return out
}

// patch writes the bundle by changing its source only where InQuire's
// document differs from what was read: a story whose blocks changed gets
// new text (and the styles, colours, notes and items set in it that the
// new text needs); everything else keeps its bytes.
//
//nolint:gocyclo // one step a part of the source
func patch(b *bundle.Bundle, src []byte, o Options) ([]byte, error) {
	d, err := parse(src)
	if err != nil {
		return nil, err
	}
	orig := b // what was read is compared with the document before its view
	if o.Original != nil {
		orig = o.Original
	}
	was := readIndex(b.Files[IndexFile])
	var changed []string
	for name, bs := range stories(orig) {
		if was[name] != storyHash(bs) {
			changed = append(changed, name)
		}
	}
	sort.Strings(changed)
	now := stories(b)
	metaChanged := was["\x00meta"] != "" && was["\x00meta"] != metaHash(orig)
	if was["\x00look"] != "" && was["\x00look"] != lookHash(orig) {
		b.Notes = append(b.Notes, "sla: changes to styles or layout are not written into a document read from Scribus "+
			"(only its text, title, author, date and language are): change them in Scribus")
	}
	if len(changed) == 0 && !metaChanged {
		return src, nil
	}
	w := newWriter(b, o)
	w.adopt(d)
	repl := map[*office.Node]string{}
	for _, name := range changed {
		head := d.storyNamed(name)
		if head == nil {
			b.Notes = append(b.Notes, "sla: the frame "+name+" is not in the source: its changes are left out")
			continue
		}
		st := w.newStory()
		st.width = head.w
		bs := now[name]
		if name == "main" {
			var kept []*model.Block
			for _, bl := range bs {
				if bl.Kind == model.Footnote {
					continue
				}
				kept = append(kept, bl)
			}
			bs = kept
		}
		st.blocks(bs, ctx{})
		text := st.text()
		if name == "main" {
			if _, ok := head.attrs[attrDoc]; ok {
				text += w.intention()
			}
		}
		old := head.story
		if old == nil || old == head.n {
			return nil, errNoStory
		}
		if pa := head.n.Child("", "PageItemAttributes"); pa != nil && name == "main" && strings.Contains(text, "<PageItemAttributes>") {
			repl[pa] = ""
		}
		repl[old] = strings.TrimLeft(text, " ")
		d.dropNotes(old, repl) // the story's notes come anew with it
	}
	out := string(src[:d.root.Start]) + office.Splice(src, d.root, repl) + string(src[d.root.End:])
	if metaChanged {
		out = w.patchMeta(out)
	}
	out = w.insertNeeds(out)
	data, err := stamp([]byte(out))
	if err != nil {
		return nil, err
	}
	return data, nil
}

type patchError string

func (e patchError) Error() string { return string(e) }

const errNoStory = patchError("sla: a changed frame has no story of its own")

// storyNamed is the item holding a story: "main" the longest chain's
// head, else the text frame of that name.
func (d *doc) storyNamed(name string) *obj {
	if name == "main" {
		var best *obj
		for _, o := range d.objs {
			if o.kind == "PAGEOBJECT" && o.ptype == ptText && o.back == -1 && o.story != nil {
				if best == nil || storyLen(o) > storyLen(best) {
					best = o
				}
			}
		}
		return best
	}
	for _, o := range d.objs {
		if o.kind == "PAGEOBJECT" && frameName(o, 0, 1) == name {
			return o
		}
	}
	return nil
}

// adopt makes the writer write into an existing document: its page, its
// item ids and inline numbers after the document's, its styles' names as
// the document has them.
func (w *writer) adopt(d *doc) {
	w.src = d
	for _, o := range d.objs {
		w.id = max(w.id, o.id)
		w.inID = max(w.inID, o.inID)
	}
	if len(d.pages) > 0 {
		p := d.pages[0]
		w.pw, w.ph = p.w, p.h
		w.margin = [4]float64{p.top, p.right, p.bottom, p.left}
	}
	w.names = map[string]string{}
	for name := range d.pstyles {
		w.names[styleIn(name)] = name
	}
	for name := range d.cstyles {
		w.cnames[styleIn(name)] = name
	}
	for name, c := range d.colors {
		w.known[c.value()] = name
	}
	w.notesN = len(d.notes)
}

// patchMeta writes the document's title, author, language and date.
func (w *writer) patchMeta(out string) string {
	d, err := parse([]byte(out))
	if err != nil {
		return out
	}
	r := d.root
	tag := out[r.Start:]
	end := strings.IndexByte(tag, '>')
	if end < 0 {
		return out
	}
	open := tag[:end]
	set := func(open, k, v string) string {
		key := " " + k + "=\""
		if i := strings.Index(open, key); i >= 0 {
			j := strings.IndexByte(open[i+len(key):], '"')
			return open[:i+len(key)] + office.Attr(v) + open[i+len(key)+j:]
		}
		if v == "" {
			return open
		}
		return open + key + office.Attr(v) + "\""
	}
	m := w.b.Meta
	open = set(open, "TITLE", m.Title)
	open = set(open, "AUTHOR", m.Author)
	open = set(open, "DOCDATE", m.Date)
	open = set(open, "DOCLANGINFO", m.Lang)
	return out[:r.Start] + open + tag[end:]
}

// insertNeeds adds what the new text refers to that the document does
// not have: colours, styles, notes, items set in the text.
//
//nolint:gocyclo // one case a kind of element the text needs
func (w *writer) insertNeeds(out string) string {
	d, err := parse([]byte(out))
	if err != nil {
		return out
	}
	var ins []insertion
	kids := d.root.Elements()
	after := func(names ...string) int { // after the last of these elements, else at the start
		pos := -1
		for _, k := range kids {
			if slices.Contains(names, k.Name.Local) {
				pos = k.End
			}
		}
		if pos < 0 {
			tag := out[d.root.Start:]
			pos = d.root.Start + strings.IndexByte(tag, '>') + 1
		}
		return pos
	}
	before := func(names ...string) int {
		for _, k := range kids {
			if slices.Contains(names, k.Name.Local) {
				return k.Start
			}
		}
		return d.root.End - len("</DOCUMENT>")
	}
	// colours
	var cols strings.Builder
	for _, c := range w.colors {
		if _, ok := w.known[c]; ok {
			continue
		}
		if _, ok := d.colors[colorName(c)]; ok {
			continue
		}
		r, g, bl := hexRGB(c)
		cols.WriteString("\n  " + newEl("COLOR").a("NAME", colorName(c)).a("SPACE", "RGB").i("R", r).i("G", g).i("B", bl).empty())
	}
	if cols.Len() > 0 {
		ins = append(ins, insertion{after("COLOR"), cols.String()})
	}
	// styles the text uses that the document lacks
	var sty strings.Builder
	usedP, usedC := w.used(style.Paragraph, w.usedP), w.used(style.Character, w.usedC)
	styles := w.styles()
	if all, err := office.Parse([]byte("<r>" + styles + "</r>")); err == nil {
		for _, k := range all.Root().Elements() {
			switch k.Name.Local {
			case "STYLE":
				if _, ok := d.pstyles[attr(k, "NAME")]; !ok && usedP[styleIn(attr(k, "NAME"))] {
					sty.WriteString("\n  " + stripEl(k, styles))
				}
			case "CHARSTYLE":
				if _, ok := d.cstyles[attr(k, "CNAME")]; !ok && usedC[styleIn(attr(k, "CNAME"))] {
					sty.WriteString("\n  " + stripEl(k, styles))
				}
			}
		}
	}
	if sty.Len() > 0 {
		ins = append(ins, insertion{after("COLOR", "CHARSTYLE", "STYLE"), sty.String()})
	}
	// notes
	if len(w.notes) > 0 {
		if n := d.root.Child("", "Notes"); n != nil {
			ins = append(ins, insertion{n.End - len("</Notes>"), strings.Join(w.notes, "")})
		} else {
			ins = append(ins, insertion{before("MASTERPAGE", "PAGE"), "<Notes>\n" + strings.Join(w.notes, "") + "  </Notes>\n  "})
		}
		if n := d.root.Child("", "Marks"); n != nil {
			ins = append(ins, insertion{n.End - len("</Marks>"), strings.Join(w.marks, "")})
		} else {
			ins = append(ins, insertion{before("Notes", "MASTERPAGE", "PAGE"), "<Marks>\n" + strings.Join(w.marks, "") + "  </Marks>\n  "})
		}
		if d.root.Child("", "NotesStyles") == nil {
			at := before("Marks", "Notes", "MASTERPAGE", "PAGE")
			ins = append(ins, insertion{at, "<NotesStyles>\n   " + notesStyle() + "\n  </NotesStyles>\n  "})
		}
	}
	// items set in the text
	if len(w.inline) > 0 {
		ins = append(ins, insertion{before("MASTEROBJECT", "PAGEOBJECT"), strings.TrimLeft(strings.Join(w.inline, ""), " ") + "  "})
	}
	sort.SliceStable(ins, func(i, j int) bool { return ins[i].pos > ins[j].pos })
	for _, x := range ins {
		out = out[:x.pos] + x.text + out[x.pos:]
	}
	return out
}

type insertion struct {
	pos  int
	text string
}

// stripEl is an element's source text.
func stripEl(n *office.Node, src string) string {
	s := "<r>" + src + "</r>"
	return s[n.Start:n.End]
}

func hexRGB(h string) (int, int, int) {
	v, _ := strconv.ParseUint(strings.TrimPrefix(h, "#"), 16, 32)
	return int(v >> 16 & 0xff), int(v >> 8 & 0xff), int(v & 0xff)
}

// notesStyle is the notes' style InQuire writes: numbered footnotes.
func notesStyle() string {
	return newEl("notesStyle").a("Name", "Default").a("Start", "1").a("Endnotes", "0").
		a("Type", "Type_1_2_3").a("Range", "0").a("Prefix", "").a("Suffix", "").a("AutoHeight", "1").
		a("AutoWidth", "1").a("AutoRemove", "1").a("AutoWeld", "1").a("SuperNote", "1").a("SuperMaster", "1").
		a("MarksStyle", "").a("NotesStyle", "").empty()
}

// used is the styles of a family the text used, with those they are
// based on.
func (w *writer) used(fam string, names map[string]bool) map[string]bool {
	out := map[string]bool{}
	for n := range names {
		for range 20 {
			if n == "" || out[n] {
				break
			}
			out[n] = true
			p := w.sheet.Get(fam, n)
			if p == nil {
				break
			}
			n = p.BasedOn
		}
	}
	return out
}

// dropNotes takes out the notes a story's marks have (their Note and
// Mark elements), for a story set anew.
func (d *doc) dropNotes(st *office.Node, repl map[*office.Node]string) {
	labels := map[string]bool{}
	for _, m := range st.Children("", "MARK") {
		if attr(m, "type") == "4" {
			labels[attr(m, "label")] = true
		}
	}
	if len(labels) == 0 {
		return
	}
	for _, k := range d.root.Elements() {
		switch k.Name.Local {
		case "Notes":
			for _, n := range k.Children("", "Note") {
				if labels[attr(n, "Master")] {
					repl[n] = ""
				}
			}
		case "Marks":
			for _, n := range k.Children("", "Mark") {
				if labels[attr(n, "label")] {
					repl[n] = ""
				}
			}
		}
	}
}
