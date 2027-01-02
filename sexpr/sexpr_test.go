package sexpr

import (
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/BurntSushi/toml"

	"github.com/LaPingvino/inquire/model"
)

// TestModelFields fails when the model gains a field the codec does not
// know: write it in Block/Inline/ReadBlock/ReadInline, then add it here.
func TestModelFields(t *testing.T) {
	want := map[reflect.Type][]string{
		reflect.TypeOf(model.Block{}): {"Kind", "Attr", "Level", "Inlines", "Children", "Ordered", "Start", "Marker",
			"Number", "Loose", "Lang", "Text", "Rows", "Align", "Header", "Spans", "CellBackgrounds", "Label", "AutoID", "Src"},
		reflect.TypeOf(model.Inline{}): {"Kind", "Text", "Children", "Attr", "URL", "Title", "Subst"},
		reflect.TypeOf(model.Attr{}):   {"Classes", "ID", "KV"},
	}
	for typ, names := range want {
		var got []string
		for i := range typ.NumField() {
			got = append(got, typ.Field(i).Name)
		}
		if strings.Join(got, " ") != strings.Join(names, " ") {
			t.Errorf("%s has fields %v; the codec knows %v", typ, got, names)
		}
	}
	if model.Diagram.String() != "diagram" || model.Kind(model.LastKind+1).String() != "?" {
		t.Error("a block kind was added: give it a name and a test here")
	}
	if InlineName(model.Strike) != "strike" || InlineName(model.Strike+1) != "?" {
		t.Error("an inline kind was added: name it in inlineNames")
	}
}

// full is a tree with every block and inline kind and every field set.
func full() []*model.Block {
	at := model.Attr{Classes: []string{"a", "b c"}, ID: "x", KV: []model.KV{{Key: "k", Value: "v \"q\"\n"}, {Key: "k", Value: "again"}}}
	var ins []model.Inline
	for k := model.Text; k <= model.Strike; k++ {
		ins = append(ins, model.Inline{Kind: k, Text: "t" + InlineName(k), URL: "u", Title: "ti", Subst: true, Attr: at,
			Children: []model.Inline{model.T("child\t"), {Kind: model.Emph, Children: []model.Inline{model.T("é")}}}})
	}
	var bs []*model.Block
	for k := model.Para; k <= model.LastKind; k++ {
		bs = append(bs, &model.Block{Kind: k, Attr: at, Level: 2, Inlines: ins,
			Children: []*model.Block{{Kind: model.Para, Inlines: []model.Inline{model.T("in")}}},
			Ordered:  true, Start: -3, Marker: "()", Number: "i", Loose: true, Lang: "=html", Text: "a\nb\x00",
			Rows:  [][][]model.Inline{{{model.T("h")}, {}}, {}},
			Align: []string{"", "right"}, Header: true, Label: "n1"})
	}
	return bs
}

func TestRoundTrip(t *testing.T) {
	want := full()
	text := WriteDoc(want)
	got, err := ReadDoc(text)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("read back differs: %s", Diff(L(append([]Node{Sym("doc")}, Blocks(want)...)...), L(append([]Node{Sym("doc")}, Blocks(got)...)...)))
	}
	if again := WriteDoc(got); again != text {
		t.Error("the writer is not canonical: a second write differs")
	}
}

func TestReadComments(t *testing.T) {
	got, err := ReadDoc(`; a document
(doc ; its blocks
  (heading :level 1 "Tab\there é") ; a comment after
  (list :ordered true (item (para "x"))))`)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || model.PlainText(got[0].Inlines) != "Tab\there é" || got[1].Children[0].Kind != model.Item {
		t.Fatalf("read %s", WriteDoc(got))
	}
}

func TestLayout(t *testing.T) {
	bs, err := ReadDoc(`(doc (para "a") (list (item (para "one")) (item (para "two" (emph "x")))))`)
	if err != nil {
		t.Fatal(err)
	}
	want := `(doc
  (para "a")
  (list
    (item (para "one"))
    (item (para "two" (emph "x")))))
`
	if got := WriteDoc(bs); got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}

func TestErrors(t *testing.T) {
	for _, src := range []string{`(doc (para "x")`, "(doc (para \"x\ny\"))", `(doc (frob))`, `(doc (para :level x))`, `(doc (para (@ :id)))`} {
		if _, err := ReadDoc(src); err == nil {
			t.Errorf("%s: no error", src)
		}
	}
}

func TestDiffPath(t *testing.T) {
	a, _ := ParseOne(`(doc (para "x") (list (item (para "a")) (item (list :number "i" (item)))))`)
	b, _ := ParseOne(`(doc (para "x") (list (item (para "a")) (item (list :number "a" (item)))))`)
	if got, want := Diff(a, b), `doc/list[2]/item[2]/list[1]: :number "i" ≠ "a"`; got != want {
		t.Errorf("got %s, want %s", got, want)
	}
	if d := Diff(a, a); d != "" {
		t.Error(d)
	}
}

func TestValues(t *testing.T) {
	src := `a = 1
b = 1.0
c = "x"
d = 2024-05-01T10:00:00Z
e = 2024-05-01T10:00:00
f = 2024-05-01
g = 10:00:00
h = [1, "two", [3.5]]
[t]
"key with space" = true
[[rows]]
n = 1
[[rows]]
n = 2
`
	var m map[string]any
	if _, err := toml.Decode(src, &m); err != nil {
		t.Fatal(err)
	}
	n := Table("data", m)
	text := Format(n, ModelLayout)
	back, err := ParseOne(text)
	if err != nil {
		t.Fatal(err)
	}
	got, err := ReadTable(back)
	if err != nil {
		t.Fatal(err)
	}
	if d := Diff(n, Table("data", got)); d != "" {
		t.Fatal(d)
	}
	e, ok := got["e"].(time.Time)
	if was, _ := m["e"].(time.Time); !ok || e.Location() != was.Location() {
		t.Error("a local datetime came back in another zone")
	}
	for _, v := range []float64{1, 0.5, 1e21} {
		if f, err := ReadValue(FloatNode(v)); err != nil || f != v {
			t.Errorf("%v read back as %v (%v)", v, f, err)
		}
	}
}
