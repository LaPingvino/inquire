// SPDX-License-Identifier: MIT OR GPL-3.0-or-later

package typeset

import (
	"bytes"
	"strings"
	"testing"
)

// firstLineEnd is where the first line of a paragraph set in align
// ends, in a 200pt frame from x=50 (its right edge at 250).
func firstLineEnd(t *testing.T, align Align, text string) float64 {
	t.Helper()
	doc := &Doc{
		Blocks: []*Block{{Kind: Para, Look: &Look{Align: align, Size: 10}, Spans: []Span{{Text: text}}}},
		Layout: &Layout{W: 300, H: 400, Frames: func(int) []Frame {
			return []Frame{{50, 50, 200, 300}}
		}},
	}
	var buf bytes.Buffer
	d, err := doc.WritePDF(&buf, PDFFonts{})
	if err != nil {
		t.Fatal(err)
	}
	ts := texts(d.Pages[0])
	if len(ts) == 0 {
		t.Fatal("nothing set")
	}
	right := 0.0
	for _, tx := range ts {
		if tx.Y < ts[0].Y+1 && tx.X+tx.Width > right {
			right = tx.X + tx.Width
		}
	}
	return right
}

// Justified text stretches its spaces to the measure (handover 116):
// the first line of a paragraph set ragged falls short of the frame's
// right edge, justified it reaches it (the shortfall within the
// stretch cap: a space widens by at most its own width).
func TestJustify(t *testing.T) {
	text := "um dois tres quatro cinco seis sete oito nov 1234567890 onze doze"
	ragged := firstLineEnd(t, AlignLeft, text)
	justified := firstLineEnd(t, AlignJustify, text)
	if ragged > 246 {
		t.Fatalf("the ragged line already ends at %g: the text tests nothing", ragged)
	}
	if justified < 249.5 || justified > 250.5 {
		t.Errorf("justified line ends at %g (ragged %g), want 250", justified, ragged)
	}
}

// Small caps sets lower-case letters as smaller capitals.
func TestSmallCaps(t *testing.T) {
	yes := true
	doc := &Doc{
		Blocks: []*Block{{Kind: Para, Look: &Look{Size: 10, SmallCaps: &yes}, Spans: []Span{{Text: "Código Civil"}}}},
		Layout: &Layout{W: 300, H: 400, Frames: func(int) []Frame {
			return []Frame{{50, 50, 200, 300}}
		}},
	}
	var buf bytes.Buffer
	d, err := doc.WritePDF(&buf, PDFFonts{})
	if err != nil {
		t.Fatal(err)
	}
	var joined strings.Builder
	small := false
	for _, tx := range texts(d.Pages[0]) {
		joined.WriteString(tx.Text)
		if strings.Contains(tx.Text, "ÓDIGO") && tx.Size < 9 {
			small = true
		}
	}
	if !strings.Contains(joined.String(), "CÓDIGO") || !small {
		t.Errorf("small caps: %q small=%v", joined.String(), small)
	}
}
