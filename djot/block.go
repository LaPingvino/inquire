package djot

import (
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/LaPingvino/inquire/model"
)

// line is a line of the source without its newline; off is where its
// text starts in the source.
type line struct {
	text string
	off  int
}

func splitLines(src string) []line {
	var ls []line
	off := 0
	for off < len(src) {
		j := strings.IndexByte(src[off:], '\n')
		if j < 0 {
			ls = append(ls, line{strings.TrimSuffix(src[off:], "\r"), off})
			break
		}
		ls = append(ls, line{strings.TrimSuffix(src[off:off+j], "\r"), off})
		off += j + 1
	}
	return ls
}

func blank(s string) bool { return strings.Trim(s, " \t\r") == "" } // a no-break space is text

func (l line) end() int { return l.off + len(l.text) }

// strip is the line without its first n bytes (as many as it has).
func (l line) strip(n int) line {
	n = min(n, len(l.text))
	return line{l.text[n:], l.off + n}
}

// indent is the number of leading spaces (a tab as 4).
func indent(s string) int {
	n := 0
	for _, c := range s {
		switch c {
		case ' ':
			n++
		case '\t':
			n += 4
		default:
			return n
		}
	}
	return n
}

var (
	headingRE   = regexp.MustCompile(`^(#{1,6})(?:[ \t]+(.*?))?[ \t]*$`)
	breakRE     = regexp.MustCompile(`^ {0,3}(?:(?:\*[ \t]*){3,}|(?:-[ \t]*){3,})$`)
	listRE      = regexp.MustCompile(`^( {0,3})([-*+]|` + listLabel + `[.)]|\(` + listLabel + `\))([ \t]+|$)`)
	fenceRE     = regexp.MustCompile("^( {0,3})(`{3,}|~{3,})[ \t]*([^`]*?)[ \t]*$")
	divRE       = regexp.MustCompile(`^(:{3,})[ \t]*([\p{L}\p{N}_-]*)[ \t]*(\{.*\})?[ \t]*$`)
	footnoteRE  = regexp.MustCompile(`^\[\^([^\]\s]+)\]:[ \t]?(.*)$`)
	tableSepRE  = regexp.MustCompile(`^\|?[ \t]*:?-+:?[ \t]*(\|[ \t]*:?-+:?[ \t]*)*\|?[ \t]*$`)
	pauseRE     = regexp.MustCompile(`^\. \. \.[ \t]*$`)
	attrOnlyRE  = regexp.MustCompile(`^[ \t]*\{.*\}[ \t]*$`)
	headingAttr = regexp.MustCompile(`[ \t]+(\{[^{}]*\})[ \t]*$`)
)

// Parse reads content text into blocks; top-level blocks keep their
// byte ranges in src.
func Parse(src string) *model.Doc {
	d := &model.Doc{Blocks: parseBlocks(splitLines(src), true, false)}
	AssignAutoIDs(d)
	return d
}

// AssignAutoIDs gives every heading without an id one from its text,
// unique in the document (explicit ids are never taken).
func AssignAutoIDs(d *model.Doc) {
	used := map[string]bool{}
	model.Walk(d.Blocks, func(b, _ *model.Block) bool {
		if b.Attr.ID != "" {
			used[b.Attr.ID] = true
		}
		return true
	})
	model.Walk(d.Blocks, func(b, _ *model.Block) bool {
		b.AutoID = ""
		if b.Kind == model.Heading && b.Attr.ID == "" {
			base := model.Slug(model.PlainText(b.Inlines))
			id := base
			for n := 2; used[id]; n++ {
				id = base + "-" + strconv.Itoa(n)
			}
			used[id] = true
			b.AutoID = id
		}
		return true
	})
}

// startsBlock reports whether a line would start a block other than a
// paragraph (and so ends a paragraph before it).
func startsBlock(s string) bool {
	t := strings.TrimLeft(s, " ")
	if indent(s) > 3 {
		return false
	}
	switch {
	case headingRE.MatchString(t) && strings.HasPrefix(t, "#"),
		breakRE.MatchString(s),
		fenceRE.MatchString(s),
		strings.HasPrefix(t, ">"),
		divRE.MatchString(t),
		pauseRE.MatchString(t):
		return true
	}
	if m := listRE.FindStringSubmatch(s); m != nil && m[3] != "" {
		// a bullet list interrupts a paragraph, an ordered one only from 1
		// (lettered and roman ones never: "I. M. Pei" in a line stays text)
		return !isAlnum(m[2][0]) && m[2][0] != '(' || strings.TrimRight(m[2], ".)") == "1"
	}
	return false
}

// listLabel is an ordered list mark's number: digits, a letter, a roman
// numeral.
const listLabel = `(?:\d{1,9}|[a-zA-Z]|[ivxlcdm]+|[IVXLCDM]+)`

func isDigit(c byte) bool { return c >= '0' && c <= '9' }

func isAlnum(c byte) bool { return isDigit(c) || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' }

// listStyle is one reading of an ordered list's mark: its numbering
// (model.Block.Number) and marker ("." ")" "()").
type listStyle struct{ number, marker string }

// markStyles are the readings of an ordered list mark (none for a bullet),
// the preferred first: "i." is a roman numeral before it is a letter
// (Djot's rule; the next marks may settle it the other way).
func markStyles(mark string) []listStyle {
	marker := mark[len(mark)-1:]
	label := strings.TrimSuffix(mark[:len(mark)-1], ".")
	if mark[0] == '(' {
		marker, label = "()", mark[1:len(mark)-1]
	}
	if label == "" || !isAlnum(label[0]) {
		return nil
	}
	if isDigit(label[0]) {
		return []listStyle{{model.Decimal, marker}}
	}
	var out []listStyle
	switch {
	case strings.Trim(label, "ivxlcdm") == "":
		out = append(out, listStyle{model.LowerRoman, marker})
	case strings.Trim(label, "IVXLCDM") == "":
		out = append(out, listStyle{model.UpperRoman, marker})
	}
	if len(label) == 1 {
		if label[0] >= 'a' {
			out = append(out, listStyle{model.LowerAlpha, marker})
		} else {
			out = append(out, listStyle{model.UpperAlpha, marker})
		}
	}
	return out
}

// numberAs reads a list's marks in the numbering an attribute names
// ({number=a} over "c. d.", which would otherwise be roman), if they can
// be read so; the attribute is the text's way of saying it, not the
// list's own.
func numberAs(b *model.Block, number string) {
	if b.Number == model.Decimal || number != "a" && number != "A" && number != "i" && number != "I" {
		return
	}
	label := model.NumberLabel(b.Number, b.Start)
	if n, ok := model.ParseNumberLabel(number, label); ok && model.NumberLabel(number, n) == label {
		b.Number, b.Start = number, n
		b.Attr.Delete("number")
	}
}

// narrow are the readings of a list's marks left with one more mark.
func narrow(styles []listStyle, mark string) []listStyle {
	var keep []listStyle
	for _, st := range markStyles(mark) {
		if slices.Contains(styles, st) {
			keep = append(keep, st)
		}
	}
	return keep
}

// continuing are the readings under which an ordered item's label goes
// on from the one before it: the next number, or the same one again when
// every item so far repeats it (the "1. 1. 1." way of writing a list).
// None: at the same level, a mark that does not go on from the last
// starts a list of its own ("1. 2." then "4.", "a. b." then "i. ii."),
// where Djot reads only a list's first number (docs/DESIGN.md §3.1).
func continuing(styles []listStyle, prev, label string, repeat bool) []listStyle {
	var keep []listStyle
	for _, st := range styles {
		p, ok := model.ParseNumberLabel(st.number, prev)
		n, ok2 := model.ParseNumberLabel(st.number, label)
		if ok && ok2 && (n == p+1 || repeat && n == p) {
			keep = append(keep, st)
		}
	}
	return keep
}

// markLabel is the label in an ordered list's mark: "iv" of "(iv)".
func markLabel(mark string) string {
	if mark[0] == '(' {
		return mark[1 : len(mark)-1]
	}
	return mark[:len(mark)-1]
}

// parseBlocks reads blocks; top: the document's own (they get their
// source ranges), item: a list item's (where any list mark under the
// item's first line starts a sublist).
//
//nolint:gocyclo,funlen // one case a kind of block
func parseBlocks(ls []line, top, item bool) []*model.Block {
	var out []*model.Block
	var pending model.Attr
	hasPending, pendingStart := false, 0
	add := func(b *model.Block, from, to int) {
		if hasPending {
			b.Attr = mergeAttr(pending, b.Attr)
		}
		if b.Kind == model.Code || b.Kind == model.Div {
			model.LiftDiagram(b)
		}
		if b.Kind == model.List && b.Ordered && b.Attr.Has("number") {
			numberAs(b, b.Attr.Get("number"))
		}
		if top {
			start := ls[from].off
			if hasPending {
				start = pendingStart
			}
			b.Src = model.Range{Start: start, End: ls[to-1].end()}
		}
		out = append(out, b)
		pending, hasPending = model.Attr{}, false
	}
	i := 0
	for i < len(ls) {
		l := ls[i]
		t := l.text
		if blank(t) {
			i++
			continue
		}
		trimmed := strings.TrimSpace(t)
		// an attribute line: for the block under it, or a raw block
		if attrOnlyRE.MatchString(t) {
			if a, format, n, ok := ParseAttr(trimmed); ok && n == len(trimmed) {
				if format != "" {
					a.Delete("text")
					b := &model.Block{Kind: model.Raw, Attr: a, Lang: format}
					if raw, _, _, _ := ParseAttr(trimmed); raw.Has("text") {
						b.Text = raw.Get("text")
					}
					add(b, i, i+1)
					i++
					continue
				}
				if !hasPending {
					pendingStart = l.off
				}
				pending = mergeAttr(pending, a)
				hasPending = true
				i++
				continue
			}
		}
		ind := indent(t)
		lt := strings.TrimLeft(t, " \t")
		switch {
		case ind < 4 && strings.HasPrefix(lt, "#") && headingRE.MatchString(lt):
			m := headingRE.FindStringSubmatch(lt)
			text := m[2]
			b := &model.Block{Kind: model.Heading, Level: len(m[1])}
			if am := headingAttr.FindStringSubmatchIndex(text); am != nil {
				if a, format, n, ok := ParseAttr(text[am[2]:am[3]]); ok && format == "" && n == am[3]-am[2] {
					b.Attr = a
					text = text[:am[0]]
				}
			}
			b.Inlines = parseInlines(text)
			add(b, i, i+1)
			i++
		case breakRE.MatchString(t):
			add(&model.Block{Kind: model.Break}, i, i+1)
			i++
		case pauseRE.MatchString(lt):
			add(&model.Block{Kind: model.Pause}, i, i+1)
			i++
		case fenceRE.MatchString(t):
			m := fenceRE.FindStringSubmatch(t)
			fence := m[2]
			b := &model.Block{Kind: model.Code, Lang: m[3]}
			if lang, a, ok := DiagramInfo(m[3]); ok { // ``` dot {#id caption="…"}: a diagram's attributes
				b.Lang, b.Attr = lang, a
			}
			j := i + 1
			var body []string
			for j < len(ls) {
				ct := strings.TrimSpace(ls[j].text)
				if strings.HasPrefix(ct, fence[:3]) && strings.Trim(ct, fence[:1]) == "" && len(ct) >= len(fence) {
					break
				}
				body = append(body, strings.TrimPrefix(ls[j].text, m[1]))
				j++
			}
			b.Text = strings.Join(body, "\n")
			if len(body) > 0 {
				b.Text += "\n"
			}
			end := min(j+1, len(ls))
			add(b, i, end)
			i = end
		case divRE.MatchString(lt) && ind < 4:
			m := divRE.FindStringSubmatch(lt)
			b := &model.Block{Kind: model.Div}
			if m[2] != "" {
				b.Attr.Classes = []string{m[2]}
			}
			if m[3] != "" {
				if a, _, _, ok := ParseAttr(m[3]); ok {
					b.Attr = mergeAttr(b.Attr, a)
				}
			}
			depth, j := 1, i+1
			for ; j < len(ls); j++ {
				dm := divRE.FindStringSubmatch(strings.TrimLeft(ls[j].text, " "))
				if dm == nil || len(dm[1]) < len(m[1]) && dm[2] == "" {
					continue
				}
				if dm[2] == "" && dm[3] == "" {
					depth--
					if depth == 0 {
						break
					}
				} else {
					depth++
				}
			}
			b.Children = parseBlocks(ls[i+1:min(j, len(ls))], false, false)
			end := min(j+1, len(ls))
			add(b, i, end)
			i = end
		case ind < 4 && footnoteRE.MatchString(lt):
			m := footnoteRE.FindStringSubmatch(lt)
			b := &model.Block{Kind: model.Footnote, Label: m[1]}
			first := line{m[2], l.off + len(t) - len(m[2])}
			body := []line{first}
			j := i + 1
			cont := -1 // the body's indent: its first indented line's (code keeps what is more)
			for j < len(ls) {
				if blank(ls[j].text) {
					if j+1 < len(ls) && indent(ls[j+1].text) >= 2 && !blank(ls[j+1].text) {
						body = append(body, ls[j])
						j++
						continue
					}
					break
				}
				if indent(ls[j].text) >= 2 {
					if cont < 0 {
						cont = min(indent(ls[j].text), 4)
					}
					body = append(body, ls[j].strip(min(indent(ls[j].text), cont)))
				} else if !startsBlock(ls[j].text) && !footnoteRE.MatchString(ls[j].text) {
					body = append(body, ls[j])
				} else {
					break
				}
				j++
			}
			b.Children = parseBlocks(body, false, false)
			add(b, i, j)
			i = j
		case strings.HasPrefix(lt, "|") && ind < 4:
			j := i
			var rows []line
			for j < len(ls) && strings.HasPrefix(strings.TrimSpace(ls[j].text), "|") {
				rows = append(rows, ls[j])
				j++
			}
			add(parseTable(rows), i, j)
			i = j
		case strings.HasPrefix(lt, ">") && ind < 4:
			j := i
			var body []line
			for j < len(ls) {
				qt := strings.TrimLeft(ls[j].text, " ")
				if !strings.HasPrefix(qt, ">") {
					break
				}
				skip := len(ls[j].text) - len(qt) + 1
				if strings.HasPrefix(qt, "> ") {
					skip++
				}
				body = append(body, ls[j].strip(skip))
				j++
			}
			add(&model.Block{Kind: model.Quote, Children: parseBlocks(body, false, false)}, i, j)
			i = j
		case listRE.MatchString(t):
			b, j := parseList(ls, i)
			add(b, i, j)
			i = j
		default:
			j := i + 1
			for j < len(ls) && !blank(ls[j].text) && !startsBlock(ls[j].text) && !isAttrLine(ls[j].text) &&
				(!item || !listRE.MatchString(ls[j].text)) {
				j++
			}
			var parts []string
			for _, pl := range ls[i:j] {
				parts = append(parts, strings.TrimLeft(pl.text, " \t"))
			}
			text := strings.Join(parts, "\n")
			add(&model.Block{Kind: model.Para, Inlines: parseInlines(text)}, i, j)
			i = j
		}
	}
	return out
}

// parseList reads the list starting at ls[i]: its items while their marks
// are of its kind; j is the line after it.
//
//nolint:gocyclo,funlen // marks (and their readings), continuation lines, laziness and looseness
func parseList(ls []line, i int) (*model.Block, int) {
	m := listRE.FindStringSubmatch(ls[i].text)
	mark := m[2]
	b := &model.Block{Kind: model.List}
	styles := markStyles(mark)
	if len(styles) > 0 {
		b.Ordered = true
		defer func() { // the reading the marks settled on
			b.Number, b.Marker = styles[0].number, styles[0].marker
			b.Start, _ = model.ParseNumberLabel(b.Number, markLabel(mark))
		}()
	} else {
		b.Marker = mark
	}
	var next []listStyle      // the readings left if the item read by same joins
	prev, repeats := "", true // the last item's label; every label so far the first's
	same := func(s string) (int, bool) {
		mm := listRE.FindStringSubmatch(s)
		if mm == nil {
			return 0, false
		}
		if b.Ordered {
			if next = narrow(styles, mm[2]); len(next) == 0 {
				return 0, false
			}
			if prev != "" {
				if next = continuing(next, prev, markLabel(mm[2]), repeats && markLabel(mm[2]) == prev); len(next) == 0 {
					return 0, false // a mark that does not go on from the last starts a list of its own
				}
			}
		} else if mm[2] != b.Marker {
			return 0, false
		}
		w := len(mm[1]) + len(mm[2]) + len(mm[3])
		if len(mm[3]) > 4 {
			w = len(mm[1]) + len(mm[2]) + 1
		}
		if mm[3] == "" {
			w = len(mm[1]) + len(mm[2]) + 1
		}
		return w, true
	}
	j := i
	for j < len(ls) {
		w, ok := same(ls[j].text)
		if !ok || indent(ls[j].text) > indent(ls[i].text)+1 {
			break
		}
		if b.Ordered {
			styles = next
			label := markLabel(listRE.FindStringSubmatch(ls[j].text)[2])
			repeats = repeats && (prev == "" || label == prev)
			prev = label
		}
		body := []line{ls[j].strip(min(w, len(ls[j].text)))}
		k := j + 1
		for k < len(ls) {
			t := ls[k].text
			switch {
			case blank(t):
				body = append(body, line{"", ls[k].off})
			case indent(t) >= w:
				body = append(body, ls[k].strip(w))
			case !blank(body[len(body)-1].text) && !startsBlock(t) && !isAttrLine(t) && !listRE.MatchString(t):
				body = append(body, ls[k].strip(indent(t))) // a lazy continuation
			default:
				k = -k // done
			}
			if k < 0 {
				k = -k
				break
			}
			k++
		}
		trailing := 0
		for len(body) > 1 && blank(body[len(body)-1].text) {
			body = body[:len(body)-1]
			trailing++
		}
		item := &model.Block{Kind: model.Item, Children: parseBlocks(body, false, true)}
		for x := 1; x < len(body); x++ {
			if blank(body[x].text) && len(item.Children) > 1 {
				b.Loose = true
			}
		}
		b.Children = append(b.Children, item)
		if k < len(ls) {
			if _, ok := same(ls[k].text); ok && indent(ls[k].text) <= indent(ls[i].text)+1 {
				if trailing > 0 {
					b.Loose = true
				}
				j = k
				continue
			}
		}
		j = k - trailing
		break
	}
	return b, j
}

// parseTable reads pipe-table rows; a separator row under the first makes
// it the header and gives the columns' alignment, and a separator row
// first gives the alignment of a table without a header.
func parseTable(rows []line) *model.Block {
	b := &model.Block{Kind: model.Table}
	var rawRows [][]string
	for n, r := range rows {
		t := strings.TrimSpace(r.text)
		if n <= 1 && tableSepRE.MatchString(t) { // under the first row: a header; first: alignment alone
			b.Header = n == 1
			for _, c := range splitCells(t) {
				c = strings.TrimSpace(c)
				switch {
				case strings.HasPrefix(c, ":") && strings.HasSuffix(c, ":"):
					b.Align = append(b.Align, "center")
				case strings.HasSuffix(c, ":"):
					b.Align = append(b.Align, "right")
				case strings.HasPrefix(c, ":"):
					b.Align = append(b.Align, "left")
				default:
					b.Align = append(b.Align, "")
				}
			}
			continue
		}
		var row [][]model.Inline
		var raw []string
		var bgs []string
		for _, c := range splitCells(t) {
			c = strings.Trim(c, " \t") // a no-break space is the cell's text
			bg := ""
			if a, format, n, ok := ParseAttr(c); ok && format == "" && len(a.Classes) == 0 && a.ID == "" &&
				len(a.KV) == 1 && a.KV[0].Key == "background" {
				bg, c = a.KV[0].Value, strings.Trim(c[n:], " \t") // {background=#dceeff} at a cell's head: its fill
			}
			row = append(row, parseInlines(c))
			raw = append(raw, c)
			bgs = append(bgs, bg)
		}
		b.Rows = append(b.Rows, row)
		rawRows = append(rawRows, raw)
		b.CellBackgrounds = append(b.CellBackgrounds, bgs)
	}
	if !b.HasCellBackgrounds() {
		b.CellBackgrounds = nil
	}
	spanMarkers(b, rawRows)
	return b
}

// spanMarkers reads a pipe table's span markers: a cell that is only
// ">" is covered by the cell to its left, one that is only "^" by the
// cell above it; together they give each origin cell its span (a
// rectangle: the widest and deepest its covered cells reach). A marker
// with nothing to its left or above it is the text it says.
func spanMarkers(b *model.Block, raw [][]string) {
	type cell struct{ r, c int }
	origin := map[cell]cell{}
	marked := false
	for r, row := range raw {
		for c, s := range row {
			o := cell{r, c}
			switch strings.TrimSpace(s) {
			case ">":
				if c > 0 {
					o, marked = origin[cell{r, c - 1}], true
				}
			case "^":
				if r > 0 && c < len(raw[r-1]) {
					o, marked = origin[cell{r - 1, c}], true
				}
			}
			origin[cell{r, c}] = o
		}
	}
	if !marked {
		return
	}
	spans := make([][]model.CellSpan, len(b.Rows))
	for r := range spans {
		spans[r] = make([]model.CellSpan, len(b.Rows[r]))
	}
	for pos, o := range origin {
		if pos == o {
			continue
		}
		s := spans[o.r][o.c]
		s.Cols = max(s.Cols, pos.c-o.c+1)
		s.Rows = max(s.Rows, pos.r-o.r+1)
		spans[o.r][o.c] = s
		b.Rows[pos.r][pos.c] = []model.Inline{} // covered: no text of its own
	}
	for _, row := range spans {
		for _, s := range row {
			if s.Cols > 1 || s.Rows > 1 {
				b.Spans = spans
				return
			}
		}
	}
}

// splitCells splits a table row at its unescaped pipes outside code.
func splitCells(t string) []string {
	t = strings.TrimPrefix(t, "|")
	if strings.HasSuffix(t, "|") && !strings.HasSuffix(t, `\|`) {
		t = t[:len(t)-1]
	}
	var cells []string
	var cur strings.Builder
	code := 0
	for i := 0; i < len(t); i++ {
		c := t[i]
		switch {
		case c == '\\' && i+1 < len(t) && t[i+1] == '|':
			cur.WriteString(`\|`)
			i++
		case c == '\\' && i+1 < len(t) && code == 0: // \` is a backtick, no code span
			cur.WriteString(t[i : i+2])
			i++
		case c == '`':
			code ^= 1
			cur.WriteByte(c)
		case c == '|' && code == 0:
			cells = append(cells, cur.String())
			cur.Reset()
		default:
			cur.WriteByte(c)
		}
	}
	return append(cells, cur.String())
}

// isAttrLine reports whether a line is an attribute block alone.
func isAttrLine(s string) bool {
	t := strings.TrimSpace(s)
	if !strings.HasPrefix(t, "{") {
		return false
	}
	_, _, n, ok := ParseAttr(t)
	return ok && n == len(t)
}

// DiagramInfo reads a fence's info string in a diagram language with
// attributes after it ("dot {#deps}"): the language and attributes.
func DiagramInfo(info string) (string, model.Attr, bool) {
	lang, rest, _ := strings.Cut(info, " ")
	rest = strings.TrimSpace(rest)
	if !model.IsDiagramLang(lang) || rest == "" {
		return "", model.Attr{}, false
	}
	a, format, n, ok := ParseAttr(rest)
	if !ok || format != "" || n != len(rest) {
		return "", model.Attr{}, false
	}
	return lang, a, true
}
