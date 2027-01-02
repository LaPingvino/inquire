package check

import (
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
)

// Muĉjo's style (findings 091 §2): every property InQuire does not have
// is said, with the one meant; a box's border on a character style is
// said to do nothing (on a paragraph style it draws its box: handover
// 112); a layout key InQuire does not have too.
func TestUnknownPropertiesWarn(t *testing.T) {
	b, err := bundle.Parse(`+++
[styles.paragraph.Wrong]
break-before = true
border = "1pt solid #cc0000"
padding = "6pt"
letter-spacing = "3pt"
colour = "#cc0000"
[styles.character.Pill]
border-left = "2pt #cc0000"
padding = "1pt 3pt"
[layout.page]
paper = "288pt×432pt"
page-numbering = false
[[layout.frames]]
name = "F"
anchor = "page"
page = 1
width = "1cm"
+++
{.Wrong}
Text.
`)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, p := range Run(b) {
		if _, ok := Codes[p.Code]; !ok {
			t.Errorf("code %q is not in Codes", p.Code)
		}
		switch p.Code {
		case CodeUnknownProperty, CodeTableOnlyProperty, CodeUnknownLayoutKey:
			got = append(got, p.String())
		}
	}
	all := strings.Join(got, "\n")
	for _, want := range []string{
		"break-before is no style property: it is ignored (did you mean page-break-before?)",
		"colour is no style property: it is ignored (did you mean color?)",
		"table_only_property styles character.Pill: border-left is a paragraph style's box's",
		"layout page: page-numbering is no layout key: it is ignored (did you mean page-numbers?)",
		"layout frames: width is no layout key: it is ignored (did you mean w?)",
	} {
		if !strings.Contains(all, want) {
			t.Errorf("no %q in\n%s", want, all)
		}
	}
	if strings.Contains(all, "letter-spacing") {
		t.Errorf("letter-spacing is a property now:\n%s", all)
	}
	if strings.Contains(all, "paragraph.Wrong: border") || strings.Contains(all, "paragraph.Wrong: padding") {
		t.Errorf("a paragraph style's border and padding draw its box now:\n%s", all)
	}
	if len(got) != 5 {
		t.Errorf("%d problems, want 5:\n%s", len(got), all)
	}
}

// Every code check gives is documented in docs/CHECKS.md.
func TestCodesDocumented(t *testing.T) {
	data, err := readDoc()
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range CodeList() {
		if !strings.Contains(data, "`"+c.Code+"`") {
			t.Errorf("docs/CHECKS.md does not list %s", c.Code)
		}
	}
}

// A box's properties InQuire cannot read or draw as written are said
// (handover 112): a border of neither width nor colour, an unknown
// badge corner, a badge picture the bundle lacks, a radius with a
// one-sided border; a box written right says nothing.
func TestBoxPropertyWarns(t *testing.T) {
	b, err := bundle.Parse(`+++
[styles.paragraph.Tip]
background = "#EEF6F3"
border-left = "4pt #007A33"
radius = "4pt"
badge = "!"
badge-corner = "upper-left"
[styles.paragraph.Good]
background = "#EEF6F3"
border = "1pt #007A33"
radius = "4pt"
padding = "6pt 8pt"
badge-image = "tip.png"
+++
::: {border="thick" badge-image="missing.svg"}
Text.
:::
`)
	if err != nil {
		t.Fatal(err)
	}
	b.Files["tip.png"] = []byte("png")
	var got []string
	for _, p := range Run(b) {
		if p.Code == CodeBoxProperty {
			got = append(got, p.String())
		}
	}
	all := strings.Join(got, "\n")
	for _, want := range []string{
		"styles paragraph.Tip: badge-corner = \"upper-left\"",
		"styles paragraph.Tip: radius with a border on some sides only",
		"block: border = \"thick\": no width",
		"block: badge-image = \"missing.svg\": the bundle has no such file",
	} {
		if !strings.Contains(all, want) {
			t.Errorf("no %q in\n%s", want, all)
		}
	}
	if strings.Contains(all, "Good") || len(got) != 4 {
		t.Errorf("%d problems, want 4 (none of Good):\n%s", len(got), all)
	}
}

// A master named where layout.toml has none is said wherever it is
// named (a block's binding, a part's master, a sequence step's, a
// based-on): each is ignored there, and an opener silently on the
// sequence's master is the misalignment binding exists to prevent. A
// binding to a master there is says nothing.
func TestUnknownMasterWarns(t *testing.T) {
	b, err := bundle.Parse(`+++
[layout.master.Body]
frames = [{ name = "body", x = "40pt", y = "40pt", w = "515pt", h = "750pt", flow = "main" }]
[layout.master.Opener]
based-on = "Missing"
frames = [{ name = "top", x = "40pt", y = "40pt", w = "515pt", h = "250pt", flow = "main" }]
[[layout.sequence]]
master = "Gone"
[layout.parts.feature]
master = "Absent"
+++
# One {master=Opener}

Text.

# Two {master=Nowhere}

More.
`)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, p := range Run(b) {
		if p.Code == CodeUnknownMaster {
			got = append(got, p.Message)
		}
	}
	all := strings.Join(got, "\n")
	for _, want := range []string{`"Missing"`, `"Gone"`, `"Absent"`, `"Nowhere"`} {
		if !strings.Contains(all, want) {
			t.Errorf("no unknown_master naming %s in\n%s", want, all)
		}
	}
	if len(got) != 4 {
		t.Errorf("%d unknown_master problems, want 4:\n%s", len(got), all)
	}
}

// A frame named where layout.toml has none is said: {frame=name}
// with no anchored frame and no master flow frame of that name is
// ignored (the block flows where it is), and a column assignment
// silently in the first frame is the misalignment naming exists to
// prevent. An anchored name and a flow name say nothing.
func TestUnknownFrameWarns(t *testing.T) {
	b, err := bundle.Parse(`+++
[layout.master.Two]
frames = [
  { name = "left", x = "36pt", y = "44pt", w = "252pt", h = "742pt", flow = "main" },
  { name = "right", x = "307pt", y = "44pt", w = "252pt", h = "742pt", flow = "main" },
]
[[layout.frames]]
name = "art"
anchor = "page"
page = 1
x = "0pt"
y = "0pt"
w = "100pt"
h = "100pt"
+++
::: {frame=left}
Left.
:::

::: {frame=art}
Art.
:::

# Head {frame=nosuch}

Text.
`)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, p := range Run(b) {
		if p.Code == CodeUnknownFrame {
			got = append(got, p.Message)
		}
	}
	if len(got) != 1 || !strings.Contains(got[0], `"nosuch"`) {
		t.Errorf("%d unknown_frame problems, want 1 naming nosuch:\n%s", len(got), strings.Join(got, "\n"))
	}
}

// A picture's fit without a slot height, a fit neither cover nor
// contain, and a focal point that does not read are picture_fit, said
// where written; a fit with its slot is quiet.
func TestPictureFitWarns(t *testing.T) {
	b, err := bundle.Parse(`+++
[styles.paragraph.Cropped]
fit = "cover"
[styles.paragraph.Wrong]
fit = "fill"
focal = "over there"
[[layout.frames]]
name = "art"
anchor = "page"
page = 1
w = "200pt"
fit = "cover"
+++
{.Cropped}
![Art](assets/art.png){width=200pt}

![Art](assets/art.png){width=200pt height=100pt fit=cover focal="30% 70%"}

Words ![Art](assets/art.png){fit=contain} in a line.
`)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, p := range Run(b) {
		if p.Code == CodePictureFit {
			got = append(got, p.String())
		}
	}
	all := strings.Join(got, "\n")
	for _, want := range []string{
		`styles paragraph.Wrong: fit = "fill": neither cover nor contain`,
		`styles paragraph.Wrong: focal = "over there": not a focal point`,
		`layout frame art: fit = "cover" with no h`,
		`picture assets/art.png: fit = "cover" with no height=`,
		`picture assets/art.png: fit = "contain" in a line with no slot`,
	} {
		if !strings.Contains(all, want) {
			t.Errorf("no %q in\n%s", want, all)
		}
	}
	if len(got) != 5 {
		t.Errorf("%d picture_fit problems, want 5:\n%s", len(got), all)
	}
}

// A master-rest naming no master, and an anchor-to naming no block
// id, are said: each silently falling back is the misalignment the
// binding exists to prevent.
func TestUnknownMasterRestAndAnchorWarn(t *testing.T) {
	b, err := bundle.Parse(`+++
[layout.master.Body]
frames = [{ name = "body", x = "40pt", y = "40pt", w = "515pt", h = "750pt", flow = "main" }]
[[layout.sequence]]
master = "Body"
[[layout.frames]]
name = "furniture"
anchor = "page"
anchor-to = "nowhere"
x = "40pt"
y = "800pt"
w = "200pt"
h = "20pt"
+++
# One {#one master=Body master-rest=Gone}

Text.

::: {frame=furniture}
Furniture.
:::
`)
	if err != nil {
		t.Fatal(err)
	}
	var rest, anchor bool
	for _, p := range Run(b) {
		if p.Code == CodeUnknownMaster && strings.Contains(p.Message, "master-rest") {
			rest = true
		}
		if p.Code == CodeUnknownAnchor && strings.Contains(p.Message, `"nowhere"`) {
			anchor = true
		}
	}
	if !rest {
		t.Error("no unknown_master for {master-rest=Gone}")
	}
	if !anchor {
		t.Error("no unknown_anchor for anchor-to = \"nowhere\"")
	}
}
