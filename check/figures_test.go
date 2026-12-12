package check

import (
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
)

// A block picture needs alt text or a caption (its title, a Caption
// paragraph beside it); a caption needs a picture or table beside it;
// a picture inside a line of text is no figure.
func TestFigures(t *testing.T) {
	b := bundle.New("document")
	b.Content = `![](https://example.org/bare.png)

![The network](https://example.org/alt.png)

![](https://example.org/titled.png "Lines and stations")

![](https://example.org/captioned.png)

{.Caption}
The lines of the Tejo

Text with an ![](https://example.org/pill.png) inline.

{.Caption}
A caption standing alone

Text.
`
	b.Reparse()
	var got []string
	for _, p := range Run(b) {
		if p.Code == CodeFigureNoText || p.Code == CodeCaptionAlone {
			got = append(got, p.Code+": "+p.Message)
		}
	}
	all := strings.Join(got, "\n")
	if len(got) != 2 || !strings.Contains(all, "figure_no_text: the picture https://example.org/bare.png") ||
		!strings.Contains(all, "caption_alone: a caption (A caption standing alone)") {
		t.Errorf("got\n%s", all)
	}
}
