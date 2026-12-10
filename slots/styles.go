package slots

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"

	"github.com/LaPingvino/inquire/internal/office"
	"github.com/LaPingvino/inquire/model"
)

// tableStyleRE finds a Word table style's id.
var tableStyleRE = regexp.MustCompile(`<w:style [^>]*?w:type="table"[^>]*?w:styleId="([^"]+)"`)

// styleSet is a sample's paragraph styles: which exist, and the one for
// each role (docs/TEMPLATES.md "Roles, not names": the built-in style by
// its id or name, localised ones too, or its outline level).
type styleSet struct {
	has    map[string]bool
	byRole map[string]string
	ids    map[string]bool // the sample's block ids (a content's may not take them)
	table  string          // its table style (Word's: the first it defines)
	seen   map[string]bool // the mappings reported
}

// sampleStyles reads a sample's styles.
func sampleStyles(s *Sample) *styleSet {
	ss := &styleSet{has: map[string]bool{}, byRole: map[string]string{}, ids: map[string]bool{}, seen: map[string]bool{}}
	pkg, err := office.OpenPackage(s.Data)
	if err != nil {
		return ss
	}
	var styles map[string]docxStyle
	if s.Format == "odt" {
		styles = readODTStyles(pkg)
	} else {
		styles = readDocxStyles(pkg)
		if d, err := pkg.Read("word/styles.xml"); err == nil {
			if m := tableStyleRE.FindSubmatch(d); m != nil {
				ss.table = string(m[1])
			}
		}
	}
	var names []string
	for id := range styles {
		names = append(names, id)
		ss.has[id] = true
	}
	sort.Strings(names)
	// a style named exactly for its role first (Heading1, Quote), then
	// any other that says the role
	for pass := 0; pass < 2; pass++ {
		for _, id := range names {
			st := styles[id]
			r := StyleRole(id, st.name, st.outline)
			if r == "" || ss.byRole[r] != "" {
				continue
			}
			exact := StyleRole(id, "", 0) == r || StyleRole("", st.name, 0) == r
			if pass == 0 && !exact {
				continue
			}
			ss.byRole[r] = id
		}
	}
	if s.Bundle != nil {
		model.Walk(s.Bundle.Doc.Blocks, func(b, _ *model.Block) bool {
			if id := b.ID(); id != "" {
				ss.ids[id] = true
			}
			return true
		})
	}
	return ss
}

// in is where a paragraph is: in a quote, an ordered or a bulleted
// list, or neither ("").
const (
	inQuote   = "quote"
	inOrdered = "ordered"
	inBullets = "bullets"
)

// implied is the style a writer gives a block that names none: a
// heading's, a quote's paragraph's, a list item's.
func implied(b *model.Block, in string) string {
	switch {
	case b.Kind == model.Heading:
		return "Heading" + strconv.Itoa(min(max(b.Level, 1), 6))
	case in == inQuote:
		return "Quote"
	case in == inOrdered:
		return "ListNumber"
	case in == inBullets:
		return "ListBullet"
	}
	return ""
}

// mapStyles gives a block (and the paragraphs in it) the sample's
// styles: its own when the sample has it, a [like] mapping, else the
// sample's style for its role; a body paragraph with a style the sample
// lacks takes def (the slot's). A table takes the sample's table style.
// What is mapped is reported.
func (m *merger) mapStyles(b *model.Block, def string) {
	var walk func(b *model.Block, in string)
	walk = func(b *model.Block, in string) {
		switch b.Kind {
		case model.Para, model.Heading:
			m.mapOne(b, def, in)
			return
		case model.Quote:
			in = inQuote
		case model.List:
			in = inBullets
			if b.Ordered {
				in = inOrdered
			}
		case model.Table:
			if b.Attr.Style() == "" && m.styles.table != "" && !m.styles.has["Table"] {
				setClass(b, m.styles.table)
			}
		}
		for _, c := range b.Children {
			walk(c, in)
		}
	}
	walk(b, "")
}

func (m *merger) mapOne(b *model.Block, def, in string) {
	cls := b.Attr.Style()
	if cls == "" {
		cls = implied(b, in)
	}
	switch {
	case cls == "":
		if def != "" && m.styles.has[def] {
			setClass(b, def)
		}
		return
	case m.styles.has[cls]:
		return // the sample has it (the block's own, or the name the writer gives its kind)
	}
	to := m.likeStyle(b, cls, def, in)
	m.sayStyle(cls, to, b.Attr.Style() != "")
	if to != "" || b.Attr.Style() != "" {
		setClass(b, to)
	}
}

// likeStyle is the sample's style for a style it lacks: as --slots
// [like] maps it, else the sample's style for the block's role (the
// style's own role first), else for body text the slot's.
func (m *merger) likeStyle(b *model.Block, cls, def, in string) string {
	if m.o.Map != nil && m.o.Map.Like[cls] != "" {
		return m.o.Map.Like[cls]
	}
	role := blockRole(b)
	switch {
	case role != RoleBody:
	case in == inQuote:
		role = RoleQuote
	case in == inOrdered, in == inBullets:
		role = RoleList
	}
	if r := StyleRole(cls, cls, 0); r != "" && b.Kind != model.Heading {
		role = r
	}
	if to := m.styles.byRole[role]; to != "" || role != RoleBody {
		return to
	}
	return def
}

// sayStyle reports a style mapped (once).
func (m *merger) sayStyle(cls, to string, own bool) {
	key := cls + "→" + to
	if m.styles.seen[key] {
		return
	}
	m.styles.seen[key] = true
	switch {
	case to != "":
		m.rep.Styles = append(m.rep.Styles, fmt.Sprintf("%s → %s", cls, to))
	case own:
		m.rep.Styles = append(m.rep.Styles, fmt.Sprintf("%s → the sample's body style (it has none for it)", cls))
	default:
		m.rep.Styles = append(m.rep.Styles, fmt.Sprintf("%s: the sample has no style for it: added to its styles", cls))
	}
}
