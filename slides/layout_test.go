package slides

import "testing"

func TestBodyFrames(t *testing.T) {
	for name, n := range map[string]int{"body": 1, "body2": 2, "body12": 12, "body1": 0, "body02": 0, "bodyx": 0, "title": 0, "": 0} {
		if got := BodyIndex(name); got != n {
			t.Errorf("BodyIndex(%q) = %d, want %d", name, got, n)
		}
	}
	if BodyFrame(1) != "body" || BodyFrame(3) != "body3" {
		t.Error("BodyFrame")
	}
}
