// SPDX-License-Identifier: MIT OR GPL-3.0-or-later

package typeset

import (
	"bytes"
	"strings"
	"testing"
)

// Justified text stretches its spaces to the measure (handover 116);
// small caps sets lower-case letters as smaller capitals.
func TestJustifyAndSmallCaps(t *testing.T) {
	yes := true
	doc := &Doc{
		Blocks: []*Block{
			{Kind: Para, Look: &Look{Align: AlignJustify, Size: 10},
				Spans: []Span{{Text: "um dois tres quatro cinco seis sete oito nove dez onze doze treze catorze quinze"}}},
			{Kind: Para, Look: &Look{Size: 10, SmallCaps: &yes},
				Spans: []Span{{Text: "Código Civil"}}},
		},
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
	// the first line's last word ends at the frame's right edge (250)
	right := 0.0
	for _, tx := range ts {
		if tx.Y < 80 && tx.X+tx.Width > right {
			right = tx.X + tx.Width
		}
	}
	if right < 245 {
		t.Errorf("justified line ends at %g, want ~250: %+v", right, ts)
	}
	var joined strings.Builder
	small := false
	for _, tx := range ts {
		joined.WriteString(tx.Text)
		if strings.Contains(tx.Text, "ÓDIGO") && tx.Size < 9 {
			small = true
		}
	}
	if !strings.Contains(joined.String(), "CÓDIGO") || !small {
		t.Errorf("small caps: %q small=%v (%+v)", joined.String(), small, ts)
	}
}
