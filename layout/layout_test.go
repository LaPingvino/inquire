package layout

import "testing"

// DESIGN.md §5's example: TwoColumn, based on Default, flows into its
// own two frames and keeps Default's footer.
func TestBasedOnReplacesFlow(t *testing.T) {
	l, err := Parse(`
[master.Default]
frames = [
  { name = "body",   x = "2.5cm", y = "2.5cm", w = "16cm", h = "24cm", flow = "main" },
  { name = "footer", x = "2.5cm", y = "27.5cm", w = "16cm", h = "1cm", text = "{{page}}" },
]
[master.TwoColumn]
based-on = "Default"
frames = [
  { name = "left",  x = "2.5cm", y = "2.5cm", w = "7.7cm", h = "24cm", flow = "main" },
  { name = "right", x = "10.8cm", y = "2.5cm", w = "7.7cm", h = "24cm", flow = "main" },
]
[[sequence]]
master = "Default"
pages = 1
[[sequence]]
master = "TwoColumn"
`)
	if err != nil {
		t.Fatal(err)
	}
	flow := l.FlowFrames("TwoColumn", "main")
	if len(flow) != 2 || flow[0].Name != "left" || flow[1].Name != "right" {
		t.Errorf("flow frames: %+v", flow)
	}
	if _, ok := l.Frame("TwoColumn", "footer"); !ok {
		t.Error("the footer was not inherited")
	}
	if l.MasterOf(1) != "Default" || l.MasterOf(5) != "TwoColumn" {
		t.Errorf("sequence: %q %q", l.MasterOf(1), l.MasterOf(5))
	}
}
