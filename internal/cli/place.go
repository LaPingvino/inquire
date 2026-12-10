package cli

import (
	"os"
	"strings"

	"github.com/LaPingvino/inquire/pdfread"
	"github.com/LaPingvino/inquire/slots"
)

// readReference reads a filled PDF of a sample's layout with its
// geometry, for merge --by place: its lines and pictures in points from
// each page's top left.
func readReference(path string) (*slots.Reference, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return nil, err
	}
	lay, err := pdfread.ReadLayout(f, st.Size(), pdfread.Options{})
	if err != nil {
		return nil, err
	}
	return referenceOf(lay), nil
}

// referenceOf is a PDF's layout as slots reads it (inches to points).
func referenceOf(lay *pdfread.Layout) *slots.Reference {
	const pt = 72
	ref := &slots.Reference{}
	for _, pg := range lay.Pages {
		rp := slots.RefPage{N: pg.Number, W: pg.Width * pt, H: pg.Height * pt}
		for _, l := range pg.Lines {
			if len(l.Runs) == 0 {
				continue
			}
			b := l.Box()
			rl := slots.RefLine{X0: b.Left * pt, Y0: b.Top * pt, X1: b.Right * pt, Y1: b.Bottom * pt, Artifact: l.Artifact}
			for _, r := range l.Runs {
				for _, piece := range apart(r) {
					rl.Runs = append(rl.Runs, slots.RefRun{X0: piece.X * pt, X1: piece.End * pt, Text: piece.Text, Size: r.Size,
						Bold: r.Bold, Italic: r.Italic})
				}
			}
			rp.Lines = append(rp.Lines, rl)
		}
		for _, pic := range pg.Pictures {
			rp.Pictures = append(rp.Pictures, slots.RefPicture{X0: pic.Box.Left * pt, Y0: pic.Box.Top * pt, X1: pic.Box.Right * pt,
				Y1: pic.Box.Bottom * pt, Data: pic.Data, Ext: pic.Ext, Artifact: pic.Artifact})
		}
		ref.Pages = append(ref.Pages, rp)
	}
	return ref
}

// apart cuts a run at its gutter-wide stretches of spaces (a table's
// cells, columns set with spaces), each piece where it stands.
func apart(r pdfread.Run) []pdfread.Run {
	if len(r.Wide) == 0 {
		return []pdfread.Run{r}
	}
	words := strings.Fields(r.Text)
	var out []pdfread.Run
	from, x := 0, r.X
	for _, g := range r.Wide {
		if g.Words <= from || g.Words > len(words) {
			continue
		}
		out = append(out, pdfread.Run{X: x, End: g.End, Text: strings.Join(words[from:g.Words], " ")})
		from, x = g.Words, g.Start
	}
	out = append(out, pdfread.Run{X: x, End: r.End, Text: strings.Join(words[from:], " ")})
	return out
}
