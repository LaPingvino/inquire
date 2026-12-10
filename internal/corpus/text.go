package corpus

import (
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/model"
)

// Text is a document's text as the harness compares it, as an export
// shows it: every block's plain text (table cells, list items, notes and
// footnotes included), fields filled with their values, tracked changes
// accepted, comments, pictures' descriptions and raw content for one
// format left out (a passthrough block's text stays: it is the
// document's); NFC, one line a top-level block.
func Text(b *bundle.Bundle) string {
	var lines []string
	var walk func(bl *model.Block)
	var sb strings.Builder
	walk = func(bl *model.Block) {
		switch {
		case bl.Kind == model.Code && strings.HasPrefix(bl.Lang, "="):
			// raw content for one format: other formats leave it out
		case bl.Kind == model.Code || bl.Kind == model.Raw:
			sb.WriteString(bl.Text)
		case bl.Kind == model.Table:
			for _, r := range bl.Rows {
				for _, c := range r {
					sb.WriteString(inlineText(b, c) + " ")
				}
			}
		default:
			sb.WriteString(inlineText(b, bl.Inlines))
		}
		sb.WriteString(" ")
		for _, c := range bl.Children {
			walk(c)
		}
	}
	for _, bl := range b.Doc.Blocks {
		sb.Reset()
		walk(bl)
		if t := strings.Join(strings.Fields(sb.String()), " "); t != "" {
			lines = append(lines, t)
		}
	}
	return norm.NFC.String(strings.Join(lines, "\n"))
}

// inlineText is inlines' text: fields as their values, deletions,
// comments and raw inlines left out.
func inlineText(b *bundle.Bundle, ins []model.Inline) string {
	var sb strings.Builder
	var walk func([]model.Inline)
	walk = func(ins []model.Inline) {
		for _, in := range ins {
			switch in.Kind {
			case model.Text, model.CodeSpan:
				sb.WriteString(in.Text)
			case model.SoftBreak, model.HardBreak:
				sb.WriteString(" ")
			case model.Field:
				if v, ok := b.Field(in.Text); ok {
					sb.WriteString(v)
				} else {
					sb.WriteString(in.Text)
				}
			case model.Delete, model.Comment, model.NoteRef, model.RawInline, model.Image:
			default:
				walk(in.Children)
			}
		}
	}
	walk(ins)
	return sb.String()
}

// Words splits text into the units compared: runs of letters, digits
// and marks; a Han, kana or Hangul character is a word of its own, so
// CJK text without spaces compares character by character. Punctuation
// is left out: a writer may turn straight quotes into curly ones.
func Words(text string) []string {
	var out []string
	var cur strings.Builder
	flush := func() {
		if cur.Len() > 0 {
			out = append(out, cur.String())
			cur.Reset()
		}
	}
	for _, r := range norm.NFC.String(text) {
		switch {
		case unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Hangul):
			flush()
			out = append(out, string(r))
		case unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsMark(r):
			cur.WriteRune(r)
		default:
			flush()
		}
	}
	flush()
	return out
}

// Compare measures how much of want's words got carries (recall) and
// how much of got is in want (precision), as multisets, with up to five
// of the words lost and gained for a report.
func Compare(want, got string) (recall, precision float64, lost, gained []string) {
	w, g := Words(want), Words(got)
	count := map[string]int{}
	for _, x := range w {
		count[x]++
	}
	common := 0
	for _, x := range g {
		if count[x] > 0 {
			count[x]--
			common++
		} else if len(gained) < 5 {
			gained = append(gained, x)
		}
	}
	for _, x := range w {
		if count[x] > 0 && len(lost) < 5 {
			lost = append(lost, x)
			count[x] = 0
		}
	}
	recall, precision = 1, 1
	if len(w) > 0 {
		recall = float64(common) / float64(len(w))
	}
	if len(g) > 0 {
		precision = float64(common) / float64(len(g))
	}
	return recall, precision, lost, gained
}

// Pictures counts a document's pictures that a writer can carry: those
// in the bundle and those named by URL (not files the source names but
// does not include).
func Pictures(b *bundle.Bundle) int {
	n := 0
	model.WalkInlines(b.Doc.Blocks, func(in *model.Inline) {
		_, have := b.Files[in.URL]
		if in.Kind == model.Image && (have || strings.Contains(in.URL, "://") || strings.HasPrefix(in.URL, "data:")) {
			n++
		}
	})
	return n
}
