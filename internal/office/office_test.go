package office

import (
	"reflect"
	"testing"

	"github.com/LaPingvino/inquire/djot"
)

func TestMatchAndTemplates(t *testing.T) {
	old := []string{"a", "b", "c", "d"}
	cur := []string{"a", "x", "c", "y", "z", "d"}
	m := Match(old, cur)
	if want := []int{0, -1, 2, -1, -1, 3}; !reflect.DeepEqual(m, want) {
		t.Fatalf("match %v, want %v", m, want)
	}
	// x replaces b; y and z stand where nothing was taken out: the one
	// before them (c) is their template
	if tm, want := Templates(m, len(old)), []int{0, 1, 2, 2, 2, 3}; !reflect.DeepEqual(tm, want) {
		t.Errorf("templates %v, want %v", tm, want)
	}
	if tm := Templates(Match(nil, []string{"n"}), 0); tm[0] != -1 {
		t.Errorf("no old units: template %d", tm[0])
	}
}

// Flatten then Inlines gives the same inlines back for canonical nesting.
func TestFlattenInlines(t *testing.T) {
	for _, src := range []string{
		"plain *bold _both_ bold* plain",
		"_see [the *site*](https://x.org)_ now",
		"{++new *text*++}{author=Muse} and {--old--}",
		"a [Term]{.Term} and `code` and H~2~O",
	} {
		ins := djot.ParseInlines(src)
		var runs []Run
		for _, p := range Flatten(ins) {
			if p.Leaf != nil {
				runs = append(runs, Run{Marks: p.Marks, Leaf: *p.Leaf})
			}
		}
		for i := range runs { // keys as an importer would make them: by what the mark is
			for j := range runs[i].Marks {
				m := &runs[i].Marks[j]
				m.Key = m.URL + m.Attr.String()
			}
		}
		back := djot.WriteInlines(Tidy(Inlines(runs)))
		if back != djot.WriteInlines(ins) {
			t.Errorf("%q → %q", src, back)
		}
	}
}

func TestSplice(t *testing.T) {
	src := []byte(`<r><a>1</a> <b>2</b> <c>3</c></r>`)
	tree, err := Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	r := tree.Root()
	got := Splice(src, r, map[*Node]string{r.Kids[2]: "<b>two</b>"})
	if got != `<r><a>1</a> <b>two</b> <c>3</c></r>` {
		t.Errorf("splice %s", got)
	}
}
