package html

import (
	"bytes"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
)

// A picture's fit, focal point and mat carry to HTML (and EPUB, which
// shares the fragment and the style sheet) as CSS: object-fit and
// object-position on the img, its mat's border, padding, background
// and radius, and a picture style's fit on the picture in its
// paragraph.
func TestPictureFitCSS(t *testing.T) {
	b, err := bundle.Parse(`+++
[styles.paragraph.Framed]
background = "#eeeeee"
border = "2pt #224466"
padding = "12pt"
radius = "10pt"
fit = "cover"
focal = "30% 70%"
+++
![Art](assets/art.png){width=200pt height=100pt fit=contain focal="left top" border="1pt #000000" padding=6pt background="#ffffff" radius=4pt}

{.Framed}
![Art](assets/art.png){width=200pt height=100pt}

![Art](assets/art.png){width=200pt .Framed}
`)
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := Write(b, &buf, Options{}); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	wellFormed(t, buf.Bytes())
	for _, want := range []string{
		`style="width: 200pt; height: 100pt; object-fit: contain; object-position: left top; background-color: #ffffff; border: 1pt solid #000000; padding: 6pt 6pt 6pt 6pt; border-radius: 4pt"`,
		`.Framed {`,
		`object-fit: cover`,
		`object-position: 30% 70%`,
		`.Framed > img { object-fit: cover; object-position: 30% 70%; }`,
		`class="Framed"`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("no %q in\n%s", want, out)
		}
	}
}
