package ooxml

import (
	"fmt"
	"path"
	"sort"
	"strings"

	"github.com/LaPingvino/inquire/biblio"
	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/cite"
	"github.com/LaPingvino/inquire/internal/office"
)

// Word's bibliography (docs/DESIGN.md §3.5): the sources a document
// keeps in a custom XML part (b:Sources, its Manage Sources list, cited
// or not) are read as data's references, BibTeX's fields by key (the
// source's tag); a CITATION field whose sources are all there is the
// [@key] citation it stands for. A fresh DOCX writes the document's
// bibliography as such a part again, so Word lists its sources.

// B is the bibliography namespace.
const B = "http://schemas.openxmlformats.org/officeDocument/2006/bibliography"

// bibTypes are Word's source types as BibTeX's entry types.
var bibTypes = map[string]string{"Book": "book", "BookSection": "incollection", "JournalArticle": "article",
	"ArticleInAPeriodical": "article", "ConferenceProceedings": "inproceedings", "Report": "techreport",
	"InternetSite": "misc", "DocumentFromInternetSite": "misc", "ElectronicSource": "misc", "Misc": "misc",
	"Patent": "patent", "Case": "misc", "Film": "misc", "SoundRecording": "misc", "Performance": "misc",
	"Art": "misc", "Interview": "misc"}

// bibFields are Word's source fields as BibTeX's.
var bibFields = [][2]string{{"Title", "title"}, {"Year", "year"}, {"Publisher", "publisher"}, {"City", "address"},
	{"JournalName", "journal"}, {"PeriodicalTitle", "journal"}, {"BookTitle", "booktitle"},
	{"ConferenceName", "booktitle"}, {"Volume", "volume"}, {"Issue", "number"}, {"Pages", "pages"},
	{"Edition", "edition"}, {"URL", "url"}, {"DOI", "doi"}, {"Institution", "institution"},
	{"Month", "month"}, {"StandardNumber", "isbn"}, {"Comments", "note"}}

// readSources reads the package's b:Sources part: the references by tag,
// as data.references.TAG.FIELD values.
func (r *reader) readSources() {
	r.sources = map[string]map[string]string{}
	for _, name := range r.pkg.Names() {
		if !strings.HasPrefix(name, "customXml/item") || path.Dir(name) != "customXml" || !strings.HasSuffix(name, ".xml") {
			continue
		}
		data, err := r.pkg.Read(name)
		if err != nil || !strings.Contains(string(data), "Sources") {
			continue
		}
		t, err := office.Parse(data)
		if err != nil || t.Root() == nil || !t.Root().Is(B, "Sources") {
			continue
		}
		for _, s := range t.Root().Children(B, "Source") {
			tag := strings.TrimSpace(s.Child(B, "Tag").InnerText())
			if tag == "" || strings.ContainsAny(tag, ". \t\"") {
				continue // no key a citation could name
			}
			f := map[string]string{"type": cmpOr(bibTypes[s.Child(B, "SourceType").InnerText()], "misc")}
			for _, m := range bibFields {
				if v := strings.TrimSpace(s.Child(B, m[0]).InnerText()); v != "" && f[m[1]] == "" {
					f[m[1]] = v
				}
			}
			for role, field := range map[string]string{"Author": "author", "Editor": "editor"} {
				if names := sourceNames(s.Path(B, "Author", role)); names != "" {
					f[field] = names
				}
			}
			r.sources[tag] = f
		}
	}
}

// sourceNames are a b:Author role's people ("Family, Given and …"), or
// its corporate name.
func sourceNames(n *office.Node) string {
	if n == nil {
		return ""
	}
	if c := strings.TrimSpace(n.Child(B, "Corporate").InnerText()); c != "" {
		return c
	}
	var out []string
	for _, p := range n.Path(B, "NameList").Children(B, "Person") {
		last, first := strings.TrimSpace(p.Child(B, "Last").InnerText()), strings.TrimSpace(p.Child(B, "First").InnerText())
		if mid := strings.TrimSpace(p.Child(B, "Middle").InnerText()); mid != "" {
			first = strings.TrimSpace(first + " " + mid)
		}
		switch {
		case last != "" && first != "":
			out = append(out, last+", "+first)
		case last != "" || first != "":
			out = append(out, last+first)
		}
	}
	return strings.Join(out, " and ")
}

// sourcesData adds the sources to the import's data.
func (r *reader) sourcesData() {
	for tag, f := range r.sources {
		for k, v := range f {
			r.data["data."+biblio.RefsKey+"."+tag+"."+k] = v
		}
	}
}

// bibliography reports whether a field is Word's BIBLIOGRAPHY over the
// sources read: the document's bibliography stands in its place (a
// #refs div), listing every source as Word's does. A passthrough read
// keeps Word's (and its citations), which an export gives back as they
// were.
func (r *reader) bibliography(instr string) bool {
	f := fieldArgs(instr)
	if r.opt.Passthrough || len(r.sources) == 0 || len(f) == 0 || !strings.EqualFold(f[0], "BIBLIOGRAPHY") {
		return false
	}
	r.bibSeen = true
	return true
}

// citation is a CITATION field's instruction as a [@key] citation, ""
// when it names a source the document does not have, or when the read
// keeps Word's own (passthrough: its field and result given back as
// they were).
func (r *reader) citation(instr string) string {
	f := fieldArgs(instr)
	if r.opt.Passthrough || len(f) < 2 || !strings.EqualFold(f[0], "CITATION") {
		return ""
	}
	type key struct{ tag, loc string }
	keys := []key{{tag: f[1]}}
	suppress := false
	for i := 2; i < len(f); i++ {
		arg := ""
		if i+1 < len(f) {
			arg = f[i+1]
		}
		switch strings.ToLower(f[i]) {
		case `\m`:
			keys = append(keys, key{tag: arg})
			i++
		case `\p`:
			keys[len(keys)-1].loc = "p. " + arg
			i++
		case `\v`:
			keys[len(keys)-1].loc = strings.TrimSpace("vol. " + arg + ", " + keys[len(keys)-1].loc)
			i++
		case `\n`:
			suppress = true
		case `\l`, `\f`, `\s`:
			i++
		}
	}
	var parts []string
	for k, c := range keys {
		if r.sources[c.tag] == nil {
			return ""
		}
		at := "@"
		if suppress && k == 0 {
			at = "-@"
		}
		s := at + c.tag
		if c.loc != "" {
			s += ", " + strings.TrimSuffix(c.loc, ", ")
		}
		parts = append(parts, s)
	}
	return "[" + strings.Join(parts, "; ") + "]"
}

// sourcesPart is the document's bibliography as a b:Sources custom XML
// part, nil when it has none.
func sourcesPart(b *bundle.Bundle) []office.Part {
	lib, err := biblio.Library(b)
	if err != nil || lib == nil || len(lib.Entries) == 0 {
		return nil
	}
	types := map[string]string{"book": "Book", "chapter": "BookSection", "article-journal": "JournalArticle",
		"article-magazine": "ArticleInAPeriodical", "article-newspaper": "ArticleInAPeriodical",
		"paper-conference": "ConferenceProceedings", "report": "Report", "webpage": "InternetSite", "thesis": "Report"}
	var s strings.Builder
	s.WriteString(xmlHeader + `<b:Sources xmlns:b="` + B + `" xmlns="` + B +
		`" SelectedStyle="\APASixthEditionOfficeOnline.xsl" StyleName="APA">`)
	entries := append([]*cite.Entry{}, lib.Entries...)
	sort.SliceStable(entries, func(i, j int) bool { return entries[i].Key < entries[j].Key })
	for _, e := range entries {
		el := func(name, v string) {
			if v != "" {
				s.WriteString("<b:" + name + ">" + office.Esc(v) + "</b:" + name + ">")
			}
		}
		s.WriteString("<b:Source>")
		el("Tag", e.Key)
		el("SourceType", cmpOr(types[e.Type], "Misc"))
		people := func(role string, ns []cite.Name) {
			if len(ns) == 0 {
				return
			}
			s.WriteString("<b:" + role + ">")
			if len(ns) == 1 && ns[0].Literal != "" {
				s.WriteString("<b:Corporate>" + office.Esc(ns[0].Literal) + "</b:Corporate></b:" + role + ">")
				return
			}
			s.WriteString("<b:NameList>")
			for _, n := range ns {
				s.WriteString("<b:Person><b:Last>" + office.Esc(n.FamilyName()) + "</b:Last>")
				if n.Given != "" {
					s.WriteString("<b:First>" + office.Esc(n.Given) + "</b:First>")
				}
				s.WriteString("</b:Person>")
			}
			s.WriteString("</b:NameList></b:" + role + ">")
		}
		if len(e.Authors)+len(e.Editors) > 0 {
			s.WriteString("<b:Author>")
			people("Author", e.Authors)
			people("Editor", e.Editors)
			s.WriteString("</b:Author>")
		}
		el("Title", e.Title)
		el("Year", e.Year)
		switch e.Type {
		case "article-journal", "article-magazine", "article-newspaper":
			el("JournalName", e.Container)
		case "chapter", "paper-conference":
			el("BookTitle", e.Container)
		}
		el("Publisher", e.Publisher)
		el("City", e.Place)
		el("Volume", e.Volume)
		el("Issue", e.Issue)
		el("Pages", e.Pages)
		el("Edition", e.Edition)
		el("URL", e.URL)
		el("DOI", e.DOI)
		s.WriteString("</b:Source>")
	}
	s.WriteString("</b:Sources>")
	props := xmlHeader + `<ds:datastoreItem ds:itemID="{` + fmt.Sprintf("%08X", len(entries)) +
		`-0000-4000-8000-000000000001}" xmlns:ds="http://schemas.openxmlformats.org/officeDocument/2006/customXml">` +
		`<ds:schemaRefs><ds:schemaRef ds:uri="` + B + `"/></ds:schemaRefs></ds:datastoreItem>`
	rels := newRels("rId")
	rels.id("http://schemas.openxmlformats.org/officeDocument/2006/relationships/customXmlProps", "itemProps1.xml", false)
	return []office.Part{{Name: "customXml/item1.xml", Data: []byte(s.String())},
		{Name: "customXml/itemProps1.xml", Data: []byte(props)},
		{Name: "customXml/_rels/item1.xml.rels", Data: rels.xml()}}
}
