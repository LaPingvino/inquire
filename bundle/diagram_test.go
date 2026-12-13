package bundle

import (
	"testing"

	"github.com/LaPingvino/inquire/model"
)

const diagramsDj = "# Maps\n\n" +
	"::: diagram {#mts spec=maps/mts.toml width=100% size=pocket}\n:::\n\n" +
	"``` inqwire {#flow caption=\"How a request is handled\"}\n[map]\ntitle = \"Request flow\"\n```\n\n" +
	"``` dot {#deps width=8cm fit=width}\ndigraph { parse -> check -> render }\n```\n\n" +
	"``` dot\ndigraph { a -> b }\n```\n\n" +
	"{.listing}\n```dot\ndigraph { shown -> as_text }\n```\n"

// The two forms of a diagram block read as diagram blocks, keep their
// spec and attributes, and go through .dj, .md and .inqs and back.
func TestDiagramBlocksRoundTrip(t *testing.T) {
	b, err := Parse(diagramsDj)
	if err != nil {
		t.Fatal(err)
	}
	check := func(what string, bs []*model.Block) {
		t.Helper()
		if len(bs) != 6 {
			t.Fatalf("%s: %d blocks, want 6", what, len(bs))
		}
		mts, flow, deps, plain, listing := bs[1], bs[2], bs[3], bs[4], bs[5]
		if mts.Kind != model.Diagram || mts.DiagramSpec() != "maps/mts.toml" || mts.ID() != "mts" ||
			mts.Attr.Get("size") != "pocket" || mts.Text != "" || mts.Attr.HasClass("diagram") {
			t.Errorf("%s: spec diagram %+v", what, mts)
		}
		if flow.Kind != model.Diagram || flow.Lang != "inqwire" || flow.Attr.Get("caption") != "How a request is handled" ||
			flow.Text != "[map]\ntitle = \"Request flow\"\n" || flow.DiagramFromFile() {
			t.Errorf("%s: inline map %+v", what, flow)
		}
		if deps.Kind != model.Diagram || deps.Lang != "dot" || deps.ID() != "deps" || deps.Attr.Get("width") != "8cm" {
			t.Errorf("%s: dot %+v", what, deps)
		}
		if plain.Kind != model.Diagram || plain.Lang != "dot" || !plain.Attr.Empty() {
			t.Errorf("%s: plain dot %+v", what, plain)
		}
		if listing.Kind != model.Code || listing.Lang != "dot" {
			t.Errorf("%s: a listing should stay code: %+v", what, listing)
		}
	}
	check(".dj", b.Doc.Blocks)
	if got := WriteIn(b.Doc.Blocks, Djot); got != diagramsDj {
		t.Errorf(".dj written back:\n%s\nwant\n%s", got, diagramsDj)
	}
	md := WriteIn(b.Doc.Blocks, Markdown)
	fromMD := ParseIn(md, Markdown, false)
	check(".md", fromMD.Blocks)
	if got := WriteIn(fromMD.Blocks, Djot); got != diagramsDj {
		t.Errorf(".dj through .md:\n%s\nmarkdown was:\n%s", got, md)
	}
	inqs := b.Inqs(Embedded)
	fromInqs, err := ParseInqs(inqs)
	if err != nil {
		t.Fatal(err)
	}
	check(".inqs", fromInqs.Doc.Blocks)
	if got := WriteIn(fromInqs.Doc.Blocks, Djot); got != diagramsDj {
		t.Errorf(".dj through .inqs:\n%s\ninqs was:\n%s", got, inqs)
	}
}
