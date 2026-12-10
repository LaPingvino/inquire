package edit

import (
	"errors"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/model"
)

const changesDoc = `# Notes

Intro {++new words++} and {--old words--} here.

{#price}
The cost is {~~ten~>twelve~~}{#c3 author=Muse} units. {==This==}{>>check this<<} too {>>a point<<} end.

- item {++a++}
- ` + "`{++not a change++}`" + ` code

> quoted {--gone--} text

` + "```\n{++in code++}\n```\n"

func parse(t *testing.T, s string) *bundle.Bundle {
	t.Helper()
	b, err := bundle.Parse(s)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func ids(cs []TrackedChange) map[string]TrackedChange {
	m := map[string]TrackedChange{}
	for _, c := range cs {
		m[c.Kind+":"+c.Old+c.New+c.Comment] = c
	}
	return m
}

func TestChangesFound(t *testing.T) {
	cs := Changes(parse(t, changesDoc))
	var got []string
	for _, c := range cs {
		got = append(got, c.Kind+" "+c.Block)
	}
	want := []string{"insert #notes/1", "delete #notes/1", "subst #price", "comment #price", "comment #price",
		"insert #notes/3", "delete #notes/4"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("changes:\n%v\nwant\n%v", got, want)
	}
	if cs[2].ID != "c3" || !cs[2].Explicit || cs[2].Author != "Muse" {
		t.Errorf("explicit id: %+v", cs[2])
	}
	if !strings.HasPrefix(cs[0].ID, "ins-") || !strings.HasPrefix(cs[3].ID, "com-") || cs[3].Marked != "This" {
		t.Errorf("derived ids: %+v %+v", cs[0], cs[3])
	}
}

// A derived id depends on the change's own bytes only: editing another
// change, or settling one, in the same block leaves it as it was.
func TestChangeIDsStable(t *testing.T) {
	b := parse(t, changesDoc)
	before := ids(Changes(b))
	del := before["delete:old words"].ID
	// edit the text of the insertion next to it
	if err := Set(b, "#notes/1", "Intro {++other words++} and {--old words--} here, longer now."); err != nil {
		t.Fatal(err)
	}
	if c, err := FindChange(b, del); err != nil || c.Old != "old words" {
		t.Fatalf("after editing a neighbour: %v %+v", err, c)
	}
	// accept the neighbour
	ins := ids(Changes(b))["insert:other words"].ID
	if _, err := Settle(b, []string{ins}, true); err != nil {
		t.Fatal(err)
	}
	if c, err := FindChange(b, del); err != nil || c.Old != "old words" {
		t.Fatalf("after accepting a neighbour: %v %+v", err, c)
	}
	// the other blocks' ids are untouched
	after := ids(Changes(b))
	for k, c := range before {
		if strings.HasPrefix(k, "insert:new words") {
			continue
		}
		if after[k].ID != c.ID {
			t.Errorf("%s: id %s became %s", k, c.ID, after[k].ID)
		}
	}
}

func TestSameChangeTwiceGetsTwoIDs(t *testing.T) {
	cs := Changes(parse(t, "A {--the--} b {--the--} c.\n"))
	if len(cs) != 2 || cs[1].ID != cs[0].ID+"-2" {
		t.Fatalf("%+v", cs)
	}
}

func TestSettleByID(t *testing.T) {
	cases := []struct {
		src, id string
		accept  bool
		want    string
	}{
		{"A {++new++} b.\n", "", true, "A new b.\n"},
		{"A {++new++} b.\n", "", false, "A b.\n"},
		{"A {--old--} b.\n", "", true, "A b.\n"},
		{"A {--old--} b.\n", "", false, "A old b.\n"},
		{"A {~~old~>new~~}{#s1 author=M} b.\n", "s1", true, "A new b.\n"},
		{"A {~~old~>new~~}{#s1 author=M} b.\n", "s1", false, "A old b.\n"},
		{"A {==range==}{>>note<<} b.\n", "", true, "A range b.\n"},
		{"A {==range==}{>>note<<}{#k} b.\n", "k", false, "A range b.\n"},
		{"A {>>note<<} b.\n", "", true, "A b.\n"},
		{"{++Lead++} text.\n", "", false, "text.\n"},
	}
	for _, c := range cases {
		b := parse(t, c.src)
		id := c.id
		if id == "" {
			id = Changes(b)[0].ID
		}
		if _, err := Settle(b, []string{id}, c.accept); err != nil {
			t.Fatal(err)
		}
		if b.Content != c.want {
			t.Errorf("%q accept=%v: got %q want %q", c.src, c.accept, b.Content, c.want)
		}
	}
}

func TestSettleUnknownChangesNothing(t *testing.T) {
	b := parse(t, changesDoc)
	ok := Changes(b)[0].ID
	if _, err := Settle(b, []string{ok, "nope"}, true); err == nil {
		t.Fatal("want not_found")
	}
	if b.Content != changesDoc {
		t.Error("a failed settle changed the content")
	}
}

// Accepting everything gives the text render --final shows (insertions
// kept, deletions and comments left out); rejecting everything the
// reverse.
func TestSettleAllAgreesWithFinal(t *testing.T) {
	norm := func(s string) string { return strings.Join(strings.Fields(s), " ") }
	text := func(d *model.Doc) string {
		var parts []string
		for _, bl := range d.Blocks {
			parts = append(parts, model.BlockText(bl))
		}
		return norm(strings.Join(parts, " "))
	}
	orig := parse(t, changesDoc)
	b := parse(t, changesDoc)
	SettleAll(b, true)
	if got, want := text(b.Doc), text(orig.Doc); got != want {
		t.Errorf("accept all:\n%s\nfinal:\n%s", got, want)
	}
	if strings.Contains(b.Content, "{++new") || !strings.Contains(b.Content, "{++not a change++}") ||
		!strings.Contains(b.Content, "{++in code++}") {
		t.Errorf("accept all:\n%s", b.Content)
	}
	// rejected: the model with insertions out and deletions kept
	rej := parse(t, changesDoc)
	model.WalkInlines(rej.Doc.Blocks, func(in *model.Inline) {
		switch in.Kind {
		case model.Insert:
			in.Kind, in.Children = model.Text, nil
		case model.Delete:
			in.Kind = model.Span
		}
	})
	b = parse(t, changesDoc)
	SettleAll(b, false)
	if got, want := text(b.Doc), text(rej.Doc); got != want {
		t.Errorf("reject all:\n%s\nwant:\n%s", got, want)
	}
}

func TestApplyAllOrNothing(t *testing.T) {
	b := load(t)
	steps, err := ParseSteps([]byte(`
[[step]]
op = "set"
at = "#est"
text = "Twelve."

[[step]]
op = "delete"
at = "#nowhere"
`), "")
	if err != nil {
		t.Fatal(err)
	}
	_, err = Apply(b, steps)
	var se *StepError
	if !errorsAs(err, &se) || se.Step != 2 || !strings.Contains(err.Error(), "not_found") {
		t.Fatalf("err: %v", err)
	}
	// the caller writes nothing; a fresh batch on a fresh load works
	b = load(t)
	steps, err = ParseSteps([]byte(`{"steps": [
		{"op": "set", "at": "#est", "text": "Twelve."},
		{"op": "insert", "after": "#costs", "text": "{#more}\nMore."},
		{"op": "id", "at": "#costs/2", "id": "low"},
		{"op": "delete", "at": "#market-size/2"}
	]}`), "")
	if err != nil {
		t.Fatal(err)
	}
	res, err := Apply(b, steps)
	if err != nil || len(res) != 4 {
		t.Fatalf("%v %+v", err, res)
	}
	for _, w := range []string{"{.Lead #est}\nTwelve.", "{#more}\nMore.", "{#low}\nCosts are low."} {
		if !strings.Contains(b.Content, w) {
			t.Errorf("missing %q in\n%s", w, b.Content)
		}
	}
	if strings.Contains(b.Content, "- a") {
		t.Errorf("list not deleted:\n%s", b.Content)
	}
}

func TestApplyDuplicateID(t *testing.T) {
	b := load(t)
	steps, _ := ParseSteps([]byte(`[{"op": "insert", "end": true, "text": "{#est}\nAgain."}]`), "json")
	_, err := Apply(b, steps)
	if err == nil || !strings.Contains(err.Error(), "duplicate_id") {
		t.Fatalf("err: %v", err)
	}
}

func TestParseStepsRejects(t *testing.T) {
	for _, s := range []string{
		``,
		`[[step]]` + "\nop = \"set\"\nwhere = \"#x\"\n", // unknown key
		`[{"op": "set", "at": "#x", "txt": "y"}]`,       // unknown field
		"not = [toml",
	} {
		if _, err := ParseSteps([]byte(s), ""); err == nil {
			t.Errorf("%q: want an error", s)
		}
	}
	b := load(t)
	for _, s := range []string{
		`[{"op": "set", "at": "#est"}]`,
		`[{"op": "insert", "text": "x"}]`,
		`[{"op": "insert", "after": "#est", "end": true, "text": "x"}]`,
		`[{"op": "frobnicate"}]`,
		`[{"op": "accept"}]`,
	} {
		steps, err := ParseSteps([]byte(s), "")
		if err == nil {
			_, err = Apply(b, steps)
		}
		if err == nil || !strings.Contains(err.Error(), "invalid_edits") {
			t.Errorf("%s: %v", s, err)
		}
	}
}

func errorsAs(err error, target **StepError) bool { return errors.As(err, target) }
