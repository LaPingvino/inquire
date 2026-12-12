package odf

import (
	"archive/zip"
	"bytes"
	"io"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
)

const clipFrameSrc = "+++\n[[layout.frames]]\nname = \"Box\"\nanchor = \"page\"\npage = 1\nx = \"2cm\"\ny = \"2cm\"\nw = \"4cm\"\nh = \"2cm\"\n%s+++\n::: {#Box frame=Box}\nText in the box.\n:::\n\nBody.\n"

// A frame cuts its text at its edges, as the PDF does, said in the
// format's own terms; clip = false comes back from the file (finding 091
// §3).
func TestFrameClipRoundTrip(t *testing.T) {
	for _, c := range []struct{ extra, want string }{{"", "style:overflow-behavior=\"clip\""}, {"clip = false\n", ""}} {
		b, err := bundle.Parse(strings.Replace(clipFrameSrc, "%s", c.extra, 1))
		if err != nil {
			t.Fatal(err)
		}
		var out bytes.Buffer
		if err := Export(b, &out); err != nil {
			t.Fatal(err)
		}
		zr, err := zip.NewReader(bytes.NewReader(out.Bytes()), int64(out.Len()))
		if err != nil {
			t.Fatal(err)
		}
		f, err := zr.Open("content.xml")
		if err != nil {
			t.Fatal(err)
		}
		x, _ := io.ReadAll(f)
		if c.want != "" && !strings.Contains(string(x), c.want) {
			t.Errorf("%q: no %s written", c.extra, c.want)
		}
		back, err := Read(out.Bytes(), Options{})
		if err != nil {
			t.Fatal(err)
		}
		fr, ok := back.Layout.Anchored("Box")
		if !ok {
			t.Fatalf("%q: no frame read back", c.extra)
		}
		if got := fr.Clip != nil && !*fr.Clip; got != (c.extra != "") {
			t.Errorf("%q: clip = false read back: %v", c.extra, got)
		}
		if l := WriteLosses(b); (len(l) > 0) != (c.extra != "") {
			t.Errorf("%q: losses %q", c.extra, l)
		}
	}
}
