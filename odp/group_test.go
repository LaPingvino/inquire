package odp

import (
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/edit"
)

// groupContent is the foreign deck with a group on its third page: a
// text frame, a picture and a nested group with a custom shape.
var groupContent = strings.Replace(foreignContent,
	`<draw:custom-shape draw:id="id7" svg:width="5cm" svg:height="3cm" svg:x="2cm" svg:y="5cm"><text:p>Shape text</text:p><draw:enhanced-geometry draw:type="ellipse"/></draw:custom-shape>`,
	`<draw:g draw:name="Group 1"><draw:frame draw:name="Label" svg:width="6cm" svg:height="1cm" svg:x="2cm" svg:y="5cm"><draw:text-box><text:p>Grouped label</text:p></draw:text-box></draw:frame>`+
		`<draw:frame draw:name="Pic" svg:width="4cm" svg:height="2cm" svg:x="9cm" svg:y="5cm"><draw:image xlink:href="Pictures/logo.png" xlink:type="simple" xlink:show="embed" xlink:actuate="onLoad"><text:p/></draw:image><svg:desc>Logo in a group</svg:desc></draw:frame>`+
		`<draw:g><draw:custom-shape svg:width="5cm" svg:height="3cm" svg:x="2cm" svg:y="8cm"><text:p>Inner shape</text:p><draw:enhanced-geometry draw:type="ellipse"/></draw:custom-shape></draw:g></draw:g>`, 1)

// Groups flatten: their shapes read as the page's own (text, pictures,
// nested groups), and an edit is patched back inside the group.
func TestReadGroups(t *testing.T) {
	if !strings.Contains(groupContent, "draw:g") {
		t.Fatal("the fixture did not change")
	}
	b, err := Read(foreignODPWith(t, groupContent, nil))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Grouped label", "![Logo in a group](assets/", "Inner shape"} {
		if !strings.Contains(b.Content, want) {
			t.Errorf("missing %q in\n%s", want, b.Content)
		}
	}
	if strings.Contains(b.Content, "``` =odp") || strings.Contains(b.Content, "{=odp") {
		t.Errorf("a group read as a raw block:\n%s", b.Content)
	}
	id := ""
	for _, bl := range b.Doc.Blocks {
		if strings.Contains(bl.Attr.ID, "s3-") && strings.Contains(b.Content, "{#"+bl.Attr.ID+"}\nInner shape") {
			id = bl.Attr.ID
		}
	}
	if id == "" {
		t.Fatalf("no id on the inner shape's text:\n%s", b.Content)
	}
	if err := edit.Set(b, "#"+id, "{#"+id+"}\nNew inner text"); err != nil {
		t.Fatal(err)
	}
	content := string(unzip(t, export(t, reload(t, b)))["content.xml"])
	if !strings.Contains(content, `<draw:g><draw:custom-shape svg:width="5cm" svg:height="3cm" svg:x="2cm" svg:y="8cm"><text:p>New inner text</text:p>`) ||
		!strings.Contains(content, `<text:p>Grouped label</text:p></draw:text-box></draw:frame><draw:frame draw:name="Pic"`) {
		t.Errorf("the group patched:\n%s", content)
	}
}
