package style

import (
	"reflect"
	"testing"

	"github.com/LaPingvino/inquire/model"
	"github.com/LaPingvino/inquire/units"
)

func TestParseTabs(t *testing.T) {
	ts := ParseTabs("8.5cm center; 17cm right .; 3cm decimal(,) -; nonsense")
	cm := 72 / 2.54
	want := []Tab{{Pos: 8.5 * cm, Align: "center"}, {Pos: 17 * cm, Align: "right", Leader: "."}, {Pos: 3 * cm, Align: "decimal", Char: ",", Leader: "-"}}
	if len(ts) != len(want) {
		t.Fatalf("%+v", ts)
	}
	for i := range ts {
		if d := ts[i].Pos - want[i].Pos; d > 0.01 || d < -0.01 || ts[i].Align != want[i].Align || ts[i].Char != want[i].Char || ts[i].Leader != want[i].Leader {
			t.Errorf("stop %d: %+v, want %+v", i, ts[i], want[i])
		}
	}
	if s := FormatTabs(ts); s != "8.5cm center; 17cm right .; 3cm decimal(,) -" {
		t.Errorf("written back: %q", s)
	}
}

func TestParseLineHeight(t *testing.T) {
	for in, want := range map[string]LineHeight{
		"150%": {Pct: 1.5}, "12pt": {Exact: 12}, "at-least 12pt": {AtLeast: 12},
	} {
		if got, ok := ParseLineHeight(in); !ok || got != want {
			t.Errorf("%q: %+v %v", in, got, ok)
		}
	}
	for _, bad := range []string{"", "x%", "0%", "at-least"} {
		if _, ok := ParseLineHeight(bad); ok {
			t.Errorf("%q read", bad)
		}
	}
}

// A paragraph's direct formatting is what its own style sets over the
// named one; written as attributes and read back the same.
func TestDirectRoundTrip(t *testing.T) {
	ten, twelve := units.Length(10), units.Length(12)
	lh, red, tabs := "150%", "#ff0000", "5cm right"
	base := Props{Size: &ten, Color: &red}
	top := Props{Size: &twelve, Color: &red, LineHeight: &lh, Tabs: &tabs}
	d := DirectOnly(top, base)
	if d.Color != nil || d.Size == nil || d.Size.Pt() != 12 {
		t.Fatalf("direct: %+v", d)
	}
	var a model.Attr
	SetDirect(&a, d, false)
	got, ok := Direct(a, false)
	if !ok || !reflect.DeepEqual(got, d) {
		t.Errorf("read back %+v from %+v, want %+v", got, a, d)
	}
	if _, ok := Direct(a, true); !ok { // a span keeps the size
		t.Error("a span drops its size")
	}
}
