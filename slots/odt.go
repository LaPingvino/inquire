package slots

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/LaPingvino/inquire/internal/office"
	"github.com/LaPingvino/inquire/model"
	"github.com/LaPingvino/inquire/odf"
)

// findODT reads an ODT sample: its body as passthrough indexes it (so a
// merge patches it), text:placeholder fields, Lorem Ipsum and prompts,
// its frames, and its master pages' headers and footers (page frames
// with a region).
func findODT(data []byte) (*Sample, error) {
	b, err := odf.Read(data, odf.Options{Passthrough: true})
	if err != nil {
		return nil, err
	}
	idx, err := office.ReadIndex(b.Files[office.IndexFile])
	if err != nil {
		return nil, fmt.Errorf("slots: the ODT has no passthrough index: %w", err)
	}
	pkg, err := office.OpenPackage(data)
	if err != nil {
		return nil, err
	}
	content, err := pkg.Read("content.xml")
	if err != nil {
		return nil, err
	}
	t, err := office.Parse(content)
	if err != nil {
		return nil, err
	}
	text := t.Root().Path(odf.Office, "body", "text")
	if text == nil {
		return nil, fmt.Errorf("slots: the ODT has no office:text")
	}
	sc := &docxScan{b: b, idx: idx, pkg: pkg, els: odf.BodyElements(text), styles: readODTStyles(pkg), blocks: map[string]*model.Block{},
		odt: true}
	model.Walk(b.Doc.Blocks, func(bl *model.Block, _ *model.Block) bool {
		if id := bl.ID(); id != "" {
			sc.blocks[id] = bl
		}
		return true
	})
	for _, e := range idx.Blocks {
		if e.Body != "" {
			continue
		}
		bl := sc.blocks[e.ID]
		if bl == nil {
			continue
		}
		var el *office.Node
		if len(e.Slots) > 0 && e.Slots[0] >= 0 && e.Slots[0] < len(sc.els) {
			el = sc.els[e.Slots[0]]
		}
		sc.block(bl, el, Flow, "", "content.xml")
	}
	// the page frames (headers, footers) are top-level blocks no body
	// entry names: read them too
	for _, bl := range b.Doc.Blocks {
		if bl.Kind == model.Div && bl.Attr.Get("frame") != "" && !inIndex(idx, bl.ID()) {
			sc.frame(bl, bl.Attr.Get("frame"), "styles.xml")
		}
	}
	s := &Sample{Slots: cut(sc.cands), Bundle: b, Notes: sc.notes}
	s.Fields = odtFields(pkg)
	measure(s)
	return s, nil
}

func inIndex(idx *office.Index, id string) bool {
	for _, e := range idx.Blocks {
		if e.ID == id && e.Body == "" {
			return true
		}
	}
	return false
}

// readODTStyles are the paragraph styles' display names and outline
// levels, by name as InQuire knows them.
func readODTStyles(pkg *office.Package) map[string]docxStyle {
	out := map[string]docxStyle{}
	for _, part := range []string{"styles.xml", "content.xml"} {
		d, err := pkg.Read(part)
		if err != nil {
			continue
		}
		t, err := office.Parse(d)
		if err != nil || t.Root() == nil {
			continue
		}
		var walk func(*office.Node)
		walk = func(n *office.Node) {
			for _, k := range n.Elements() {
				if k.Is(odf.Style, "style") && k.Get(odf.Style, "family") == "paragraph" {
					st := docxStyle{name: k.Get(odf.Style, "display-name")}
					if st.name == "" {
						st.name = k.Get(odf.Style, "name")
					}
					st.outline, _ = strconv.Atoi(k.Get(odf.Style, "default-outline-level"))
					out[office.StyleName(k.Get(odf.Style, "name"))] = st
					continue
				}
				walk(k)
			}
		}
		walk(t.Root())
	}
	return out
}

// odtFields are an ODT's placeholders: {{name}} in its text (content
// and master pages) and user fields.
func odtFields(pkg *office.Package) []Field {
	var out []Field
	seen := map[string]bool{}
	for _, part := range []string{"content.xml", "styles.xml"} {
		d, err := pkg.Read(part)
		if err != nil {
			continue
		}
		t, err := office.Parse(d)
		if err != nil || t.Root() == nil {
			continue
		}
		var walk func(*office.Node)
		walk = func(n *office.Node) {
			for _, k := range n.Elements() {
				switch {
				case k.Is(odf.Text, "p"), k.Is(odf.Text, "h"):
					for _, f := range bracketFields(k.InnerText(), part) {
						if !seen[f.Name+part+f.Kind] {
							seen[f.Name+part+f.Kind] = true
							out = append(out, f)
						}
					}
					for _, m := range placeholderRE.FindAllStringSubmatch(k.InnerText(), -1) {
						name, kind := m[1], "text"
						if strings.HasPrefix(name, "#if") {
							name, kind = strings.Fields(name)[1], "if"
						} else if name == "/if" {
							continue
						}
						f := Field{Name: FieldName(name), Part: part, Kind: kind}
						if !seen[f.Name+part+kind] {
							seen[f.Name+part+kind] = true
							out = append(out, f)
						}
					}
				case k.Is(odf.Text, "user-field-get"):
					f := Field{Name: FieldName(k.Get(odf.Text, "name")), Part: part, Kind: "odf"}
					if !seen[f.Name+part+"odf"] {
						seen[f.Name+part+"odf"] = true
						out = append(out, f)
					}
				}
				walk(k)
			}
		}
		walk(t.Root())
	}
	return out
}
