package pdfread

import (
	"fmt"
	"io"
	"math"
	"os"
	"regexp"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Prose: a PDF read as running text (a story, an article, a book), not as
// a screenplay. Lines wrapped by the page are joined into paragraphs, a
// word broken over two lines is joined again, headings are told by their
// size (or a bold line of their own), lists by their bullets or numbers;
// page numbers and running headers and footers are left out.

// Block is a paragraph, a heading or a list item of prose.
type Block struct {
	// Heading is the heading's level, 1 the largest; 0 for a paragraph.
	Heading int
	// List is a list item's mark as printed ("•", "-", "3.", "b)"); ""
	// for others.
	List string
	Text string
	// Role is the structured OCR evidence the block was read under
	// ("dialogue", "caption", "table", "figure", "music"; "" ordinary
	// prose or not known): a dialogue measure is its own block, not
	// merged into the action around it, and stays marked for a
	// consumer that classifies further (a screenplay reader).
	Role string
	// Rows is a table block's cells, row by row (Role "table"); Text
	// is the same cells joined, for a reader that wants only text.
	Rows [][]string
	// Page and Y are where it starts: its first line's page and baseline
	Page int
	Y    float64
}

// Prose is a text read from a PDF, in its blocks.
type Prose []Block

// ReadProseFile reads the PDF file at path as prose.
func ReadProseFile(path string, opts Options) (Prose, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return nil, err
	}
	return ReadProse(f, st.Size(), opts)
}

// ReadProse reads a PDF as prose, OCRing scanned pages if opts has an
// OCR.
func ReadProse(r io.ReaderAt, size int64, opts Options) (Prose, error) {
	d, err := Read(r, size, opts)
	if err != nil {
		return nil, err
	}
	return proseOf(d.Pages), nil
}

var (
	// a page number as printed: 12, - 12 -, [12], Page 12, 12 of 30, xii
	prosePageNumber = regexp.MustCompile(`(?i)^(page\s+)?[-–—\[(]?\s*(\d{1,4}|[ivxlcdm]{1,7})\s*[-–—\])]?(\s*(of|/)\s*\d{1,4})?$`)
	bullet          = regexp.MustCompile(`^([•◦▪▫‣⁃●○■□–\-*·]|\d{1,3}[.)]|[a-zA-Z][.)])\s+`)
)

// proseOf puts the pages' lines together into prose.
//
//nolint:gocyclo // one pass over the lines, each way a block ends a case
func proseOf(pages [][]Line) Prose {
	body := proseBody(pages)
	if len(body) == 0 {
		return nil
	}
	margin := actionMargin(body)
	right := textRight(body)
	step := lineStep(body)
	text := bodySize(body)
	levels := headingSizes(body, text)
	width := right - margin
	texts := make([]string, 0, len(body))
	for _, l := range body {
		texts = append(texts, l.Text())
	}
	ws := words(texts...)
	level := func(l Line) int {
		if blockRole(l) != "" {
			return 0 // a dialogue measure's capitals are a speaker, not a heading
		}
		s := lineSize(l)
		// an OCR line's size is estimated from its words' heights, so
		// a line of capitals reads larger than the same type in lower
		// case: heading-by-size asks more of it than of a text layer
		factor := 1.15
		if l.OCR {
			factor = 1.35
		}
		if text > 0 && s >= text*factor {
			for i, h := range levels {
				if s >= h*0.9 {
					return i + 1
				}
			}
		}
		t := l.Text()
		// a heading block the structure stage called by size (0.85;
		// a weight-only call at 0.6 is mostly capitals and decides
		// nothing alone), short and not a sentence: a heading under
		// the sized ones, on that evidence
		if l.Role == "heading" && l.RoleConfidence >= 0.8 &&
			utf8.RuneCountInString(t) < 120 && t != "" &&
			!strings.ContainsAny(t[len(t)-1:], ".,;") {
			return min(len(levels)+1, 6)
		}
		// a bold line of its own, short, not a sentence: a heading under
		// the sized ones
		if allBold(l) && l.End()-l.X() < 0.75*width && utf8.RuneCountInString(t) < 80 &&
			!strings.ContainsAny(t[len(t)-1:], ".,;") && (text == 0 || s <= 0 || math.Abs(s-text) < 0.6 || s > text) {
			return min(len(levels)+1, 6)
		}
		return 0
	}

	var out Prose
	var cur *Block
	var prev *Line
	prevLevel := 0
	for i := range body {
		l := body[i]
		t := l.Text()
		lv := level(l)
		role := blockRole(l)
		if lv > 0 {
			role = ""
		}
		mark := ""
		if m := bullet.FindStringSubmatch(t); m != nil && lv == 0 && role == "" &&
			!(len(m[1]) <= 2 && unicode.IsLetter(rune(m[1][0])) && prev != nil && !endsParagraph(*prev, right, width)) {
			mark = m[1]
			t = strings.TrimSpace(t[len(m[0]):])
		}
		if t == "" {
			continue
		}
		if role == "table" {
			// a table block's cells, row by row; a new table where
			// the engine's block changes or the page does
			if cur == nil || cur.Role != "table" || cur.Page != l.Page ||
				(prev != nil && prev.Block > 0 && l.Block > 0 && prev.Block != l.Block) {
				out = append(out, Block{Role: "table", Page: l.Page, Y: l.Y})
				cur = &out[len(out)-1]
			}
			addCell(cur, l, t, ws)
			prev, prevLevel = &body[i], 0
			continue
		}
		newBlock := cur == nil || lv != prevLevel || mark != "" || cur.Role != role
		if !newBlock && prev != nil {
			samePage := l.Page == prev.Page
			gap := l.Y - prev.Y
			switch {
			case samePage && prev.Block > 0 && l.Block > 0 && prev.Block != l.Block:
				newBlock = true // the engine grouped them apart: a paragraph, a column, a measure
			case samePage && gap > 1.25*step: // space between paragraphs
				newBlock = true
			case lv > 0: // a heading on more than one line goes on
			case cur.List != "" && l.X() > margin+0.1: // a list item's next line, indented
			case l.X() > prev.X()+0.15 && prev.X() < margin+0.1: // an indented first line
				newBlock = true
			case l.X() < prev.X()-0.15 && cur.List != "": // back at the margin after a list
				newBlock = true
			case endsParagraph(*prev, right, width):
				newBlock = true
			}
		}
		if newBlock {
			out = append(out, Block{Heading: lv, List: mark, Text: t, Role: role, Page: l.Page, Y: l.Y})
			cur = &out[len(out)-1]
		} else {
			cur.Text = joinLine(cur.Text, t, ws)
		}
		prev, prevLevel = &body[i], lv
	}
	for i := range out {
		if out[i].Role == "table" {
			out[i].Text = tableText(out[i].Rows)
		}
	}
	return out
}

// blockRole is the role a line's block is read under in prose: a
// dialogue measure, caption, table, figure or music block the engine
// measured at 0.5 or more (a kind asserted with no confidence is
// taken as asserted). Body and heading are ordinary prose here —
// heading evidence goes through level, with its guards.
func blockRole(l Line) string {
	switch l.Role {
	case "dialogue", "caption", "table", "figure", "music":
		if l.RoleConfidence == 0 || l.RoleConfidence >= 0.5 {
			return l.Role
		}
	}
	return ""
}

// addCell puts a table line's text in its cell (the engine's row and
// column where it placed one; a line with no placed cell is a row of
// its runs, the cells they stand apart as). A cell's second line
// joins its first as a wrapped line does.
func addCell(b *Block, l Line, t string, ws map[string]int) {
	row, col := l.CellRow-1, l.CellColumn-1
	if row < 0 || col < 0 {
		row, col = len(b.Rows), 0
		for _, r := range l.Runs {
			for len(b.Rows) <= row {
				b.Rows = append(b.Rows, nil)
			}
			for len(b.Rows[row]) <= col {
				b.Rows[row] = append(b.Rows[row], "")
			}
			b.Rows[row][col] = strings.TrimSpace(r.Text)
			col++
		}
		return
	}
	for len(b.Rows) <= row {
		b.Rows = append(b.Rows, nil)
	}
	for len(b.Rows[row]) <= col {
		b.Rows[row] = append(b.Rows[row], "")
	}
	if b.Rows[row][col] == "" {
		b.Rows[row][col] = t
	} else {
		b.Rows[row][col] = joinLine(b.Rows[row][col], t, ws)
	}
}

// tableText is a table's cells as text: a row's cells joined by
// " | ", rows by newlines.
func tableText(rows [][]string) string {
	var lines []string
	for _, r := range rows {
		lines = append(lines, strings.Join(r, " | "))
	}
	return strings.Join(lines, "\n")
}

// endsParagraph: a line that stops well before the right edge, as a
// paragraph's last line does.
func endsParagraph(l Line, right, width float64) bool {
	return l.End() < right-0.12*width
}

// joinLine adds a wrapped line to the text before it: a word broken
// at the end of the line is joined again (a soft hyphen's always, a
// hyphen's as lineJoin reads it in the document's words).
func joinLine(text, next string, words map[string]int) string {
	if next == "" {
		return text
	}
	if strings.HasSuffix(text, "\u00ad") { // a soft hyphen: always a broken word
		return strings.TrimSuffix(text, "\u00ad") + next
	}
	switch lineJoin(text, next, words) {
	case joinBroken:
		return strings.TrimSuffix(text, "-") + next
	case joinHyphen:
		return text + next
	}
	return text + " " + next
}

// proseBody is the pages' lines without page numbers and running
// headers and footers: a line at the top or bottom of a page that comes
// back (its numbers aside) on a third of the pages or more.
func proseBody(pages [][]Line) []Line {
	body, _ := proseSplit(pages)
	return body
}

// proseSplit is the pages' lines as proseBody's, and those it leaves out
// (the pages' furniture). A line the reader already knows is furniture
// (Artifact: a tagged PDF's artifact, an OCR header/footer region) is
// furniture on that evidence; the rest is proved by repetition at a
// page's edge, as before — so OCR pages feed the same promotion a text
// layer does, and a structured engine's regions free the body from
// having to prove it.
func proseSplit(pages [][]Line) (body, furniture []Line) {
	edge := func(p []Line, i int) bool { return i < 2 || i >= len(p)-2 }
	counts := map[string]int{}
	for _, p := range pages {
		seen := map[string]bool{}
		for i, l := range p {
			if k := proseRunningKey(l); edge(p, i) && k != "" && !seen[k] {
				seen[k] = true
				counts[k]++
			}
		}
	}
	running := func(l Line) bool {
		n := counts[proseRunningKey(l)]
		return len(pages) >= 2 && n >= 2 && n*3 >= len(pages)
	}
	var all []Line
	for _, p := range pages {
		all = append(all, p...)
	}
	text := bodySize(all)
	// a number in large or bold type is a chapter's (3, IV), not the page's
	heading := func(l Line) bool { return allBold(l) || (text > 0 && lineSize(l) >= text*1.15) }
	for _, p := range pages {
		for i, l := range p {
			t := strings.TrimSpace(l.Text())
			// a line the engine placed in a table, caption or dialogue
			// block is not furniture by its shape: a numeric cell at a
			// page's edge is a cell, not the page number
			placed := blockRole(l) != "" || l.Role == "heading"
			if l.Artifact || !placed && edge(p, i) && ((prosePageNumber.MatchString(t) && !heading(l)) || running(l)) {
				furniture = append(furniture, l)
				continue
			}
			body = append(body, l)
		}
	}
	return body, furniture
}

// proseRunningKey is a line's text without its numbers, upper case, and
// about where it is on the page (a title on the first page is not the
// running header with its words above the others).
func proseRunningKey(l Line) string {
	k := strings.Map(func(r rune) rune {
		if unicode.IsDigit(r) || unicode.IsSpace(r) || r == '.' {
			return -1
		}
		return unicode.ToUpper(r)
	}, l.Text())
	if k == "" {
		return ""
	}
	return fmt.Sprintf("%s@%d", k, int(math.Round(l.Y*4)))
}

// textRight is where most full lines end: the text's right edge.
func textRight(ls []Line) float64 {
	ends := make([]float64, 0, len(ls))
	for _, l := range ls {
		ends = append(ends, l.End())
	}
	sort.Float64s(ends)
	return ends[len(ends)*9/10]
}

// lineSize is a line's font size: its largest run's.
func lineSize(l Line) float64 {
	s := 0.0
	for _, r := range l.Runs {
		s = math.Max(s, r.Size)
	}
	return s
}

func allBold(l Line) bool {
	for _, r := range l.Runs {
		if !r.Bold {
			return false
		}
	}
	return true
}

// bodySize is the size most of the text is in (by its letters), 0 if the
// PDF does not say.
func bodySize(ls []Line) float64 {
	counts := map[float64]int{}
	for _, l := range ls {
		if s := lineSize(l); s > 0 {
			counts[math.Round(s*2)/2] += utf8.RuneCountInString(l.Text())
		}
	}
	best, n := 0.0, 0
	for s, c := range counts {
		if c > n || (c == n && s < best) {
			best, n = s, c
		}
	}
	return best
}

// headingSizes are the sizes larger than the text's, the largest first:
// the headings' levels. Sizes within a tenth of each other are one level
// (OCR reads a size a little differently on every line).
func headingSizes(ls []Line, text float64) []float64 {
	if text == 0 {
		return nil
	}
	var sizes []float64
	for _, l := range ls {
		if blockRole(l) != "" {
			continue // a dialogue measure's capitals are not a heading size
		}
		if s := lineSize(l); s >= text*1.15 && utf8.RuneCountInString(l.Text()) < 200 {
			sizes = append(sizes, s)
		}
	}
	sort.Sort(sort.Reverse(sort.Float64Slice(sizes)))
	var levels []float64
	for _, s := range sizes {
		if n := len(levels); n == 0 || s < levels[n-1]*0.9 {
			levels = append(levels, s)
		}
	}
	return levels
}

// Markdown is the prose as Markdown: headings with #, list items with
// their marks (bullets as -), a blank line between blocks.
func (p Prose) Markdown() string {
	var b strings.Builder
	for i, bl := range p {
		if i > 0 {
			b.WriteString("\n")
			if bl.List == "" || p[i-1].List == "" {
				b.WriteString("\n")
			}
		}
		text := escapeMarkdown(bl.Text)
		switch {
		case len(bl.Rows) > 0: // a table: its first row the header, as Markdown wants
			width := 0
			for _, r := range bl.Rows {
				width = max(width, len(r))
			}
			for i, r := range bl.Rows {
				cells := make([]string, width)
				for j, c := range r {
					cells[j] = strings.ReplaceAll(escapeMarkdown(c), "|", "\\|")
				}
				if i > 0 {
					b.WriteString("\n")
				}
				b.WriteString("| " + strings.Join(cells, " | ") + " |")
				if i == 0 {
					b.WriteString("\n|" + strings.Repeat(" --- |", width))
				}
			}
		case bl.Heading > 0:
			b.WriteString(strings.Repeat("#", min(bl.Heading, 6)) + " " + text)
		case bl.List != "":
			mark := bl.List
			if r, _ := utf8.DecodeRuneInString(mark); !unicode.IsDigit(r) {
				mark = "-"
			} else {
				mark = strings.TrimRight(mark, ".)") + "."
			}
			b.WriteString(mark + " " + text)
		default:
			b.WriteString(escapeBlockStart(text))
		}
	}
	if b.Len() > 0 {
		b.WriteString("\n")
	}
	return b.String()
}

// blockStart is what would make a paragraph something else in Markdown
// at its start: a heading's #, a quote's >, a list's mark.
var blockStart = regexp.MustCompile(`^(#|>|[-+*] |\d+[.)] )`)

// escapeBlockStart escapes such a start: \# \> \- and 1\. for a number.
func escapeBlockStart(s string) string {
	m := blockStart.FindString(s)
	switch {
	case m == "":
		return s
	case m[0] >= '0' && m[0] <= '9':
		n := len(m) - 2
		return s[:n] + `\` + s[n:]
	}
	return `\` + s
}

// escapeMarkdown escapes the characters that are emphasis or code in
// Markdown.
func escapeMarkdown(s string) string {
	return strings.NewReplacer(`\`, `\\`, `*`, `\*`, `_`, `\_`, "`", "\\`").Replace(s)
}

// actionMargin is the leftmost indent that many lines have: the text's.
func actionMargin(ls []Line) float64 {
	counts := map[float64]int{}
	for _, l := range ls {
		counts[math.Round(l.X()*10)/10]++
	}
	var xs []float64
	for x := range counts {
		xs = append(xs, x)
	}
	sort.Float64s(xs)
	bin := func(x float64) int { return counts[math.Round(x*10)/10] }
	for _, x := range xs {
		// enough lines that stray marks in the margin (an OCR layer's
		// noise, line numbers) are not taken for it; a scan's margin
		// wanders, over two tenths (0.7 and 0.8)
		if counts[x] >= max(2, len(ls)/7) {
			return x
		}
		if up := math.Round((x+0.1)*10) / 10; counts[x]+bin(up) >= max(2, len(ls)/7) && counts[x] >= max(2, len(ls)/30) {
			return x
		}
	}
	return xs[0]
}

// lineStep is the usual distance between lines (12 pt for 12 pt type):
// the most common gap, or half of it if that is common too (then the
// most common gap is a blank line).
func lineStep(ls []Line) float64 {
	counts := map[int]int{} // gaps in hundredths of an inch
	for i := 1; i < len(ls); i++ {
		if g := ls[i].Y - ls[i-1].Y; ls[i].Page == ls[i-1].Page && g > 0.08 && g < 0.6 {
			counts[int(math.Round(g*100))]++
		}
	}
	near := func(g int) int { return counts[g-1] + counts[g] + counts[g+1] }
	best, n := 0, 0
	for g := range counts {
		if c := near(g); c > n || (c == n && g < best) {
			best, n = g, c
		}
	}
	if best == 0 {
		return 1.0 / 6
	}
	// (common: more than a few, which a scan's stray marks between the
	// lines make)
	if half := (best + 1) / 2; near(half) >= max(2, n/10) && half >= 9 {
		best = half
	}
	return float64(best) / 100
}
