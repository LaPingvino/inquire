package render

import (
	"bytes"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/canvas"
)

const star = `<svg xmlns="http://www.w3.org/2000/svg" width="100" height="100" viewBox="0 0 100 100">` +
	`<polygon points="50,2 61,35 98,35 68,57 79,91 50,70 21,91 32,57 2,35 39,35" fill="#d4a037"/>%s</svg>`

// findings 091 §1: an SVG in a picture frame (and in the text) is drawn
// as vectors, not an empty box; what of it is not drawn is said; a
// picture that cannot be drawn is said too.
func TestSVGInFrame(t *testing.T) {
	b, err := bundle.Parse(`+++
[layout.page]
paper = "288pt×432pt"
page-numbers = false
[[layout.frames]]
name = "Pic"
anchor = "page"
page = 1
x = "24pt"
y = "24pt"
w = "120pt"
h = "120pt"
wrap = "through"
+++
::: {#Pic frame=Pic}
![](star.svg)
:::

![](blurred.svg)

![](broken.png)
`)
	if err != nil {
		t.Fatal(err)
	}
	b.Files = map[string][]byte{
		"star.svg":    []byte(strings.Replace(star, "%s", "", 1)),
		"blurred.svg": []byte(strings.Replace(star, "%s", `<rect width="5" height="5" filter="url(#f)"/><mask id="m"/>`, 1)),
		"broken.png":  []byte("not a png"),
	}
	var buf bytes.Buffer
	res, err := PDF(b, &buf, Options{})
	if err != nil {
		t.Fatal(err)
	}
	vectors := 0
	for _, m := range res.Drawing.Pages[0].Marks {
		if im, ok := m.(canvas.Image); ok && strings.HasPrefix(im.Name, "vector#") {
			vectors++
			if im.W < 100 || im.H < 100 {
				t.Errorf("the frame's star is %v×%v, want it to fill 120×120", im.W, im.H)
			}
			break
		}
	}
	if vectors == 0 {
		t.Error("the frame's SVG is not drawn")
	}
	var got []string
	for _, w := range res.Warnings {
		got = append(got, w.Code+": "+w.Message)
	}
	all := strings.Join(got, "\n")
	for _, want := range []string{
		"svg_unsupported: blurred.svg: not drawn: filter",
		"picture_unreadable: broken.png cannot be drawn (not a picture)",
	} {
		if !strings.Contains(all, want) {
			t.Errorf("no %q in\n%s", want, all)
		}
	}
	if strings.Contains(all, "star.svg") {
		t.Errorf("the plain star warned:\n%s", all)
	}
}
