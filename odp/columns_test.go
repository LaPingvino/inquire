package odp

import (
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
)

// TestTwoBodies: a master with two body frames (PowerPoint's Two
// Content) is a master page with two outline placeholders; a slide's
// blocks with frame=body2 go into the second outline and come back so,
// also when the first column is empty.
func TestTwoBodies(t *testing.T) {
	src := `+++
[meta]
title = "Deck"
kind = "slides"

[layout.master.TwoContent]
frames = [
  { name = "title", x = "36pt", y = "20pt", w = "648pt", h = "80pt" },
  { name = "body", x = "36pt", y = "126pt", w = "318pt", h = "356pt" },
  { name = "body2", x = "366pt", y = "126pt", w = "318pt", h = "356pt" },
]
+++
## Two columns {#s1 master=TwoContent}

{#s1-1}
- Left column text.

{#s1-2 frame=body2}
- Right column text.

## Only right {#s2 master=TwoContent}

{#s2-1 frame=body2}
- Lonely.
`
	b, err := bundle.Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	data, err := Write(b)
	if err != nil {
		t.Fatal(err)
	}
	back, err := Read(data)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"{#s1-1}\n- Left column text.", "{#s1-2 frame=body2}\n- Right column text.", "{#s2-1 frame=body2}\n- Lonely."} {
		if !strings.Contains(back.Content, want) {
			t.Errorf("read back, no %q:\n%s", want, back.Content)
		}
	}
	body, ok1 := back.Layout.Frame("TwoContent", "body")
	body2, ok2 := back.Layout.Frame("TwoContent", "body2")
	if !ok1 || !ok2 || body2.X.Pt() < body.X.Pt()+body.W.Pt() {
		t.Errorf("TwoContent frames: %+v", back.Layout.Frames("TwoContent"))
	}
}
