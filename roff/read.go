package roff

import (
	"io"
	"strings"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/model"
)

// Read reads a man page (groff source for the -man macros) into a
// bundle: .TH is the title, .SH/.SS headings, .PP paragraphs, .TP and
// .IP lists (a .TP's term line is the item's first, bold run), .SY
// synopses as hanging lists, .RS/.RE a grouped div, .nf/.fi and
// .EX/.EE code blocks, tbl tables. Font macros (.B, .I, .BI, .BR,
// .RB, .RI, .IB, .IR) and escapes (\fB, \fI, \fR, \-, \(en and the
// common ones) become emphasis, strong and code runs. An eqn block in
// the small subset of eqn.go is read as text; a bigger one is kept as
// code. A page written for -mdoc (it has .Dd/.Dt) is read by mdoc.go
// instead. What the typesetter owns (spacing, sizes, strings,
// registers) is not modelled either way.
func Read(r io.ReaderAt, size int64) (*bundle.Bundle, error) {
	data, err := io.ReadAll(io.NewSectionReader(r, 0, size))
	if err != nil {
		return nil, err
	}
	p := &parser{}
	if isMdoc(string(data)) {
		p.parseMdoc(string(data))
	} else {
		p.parse(string(data))
	}
	b := bundle.New("document")
	b.Meta = p.meta
	b.Meta.Kind = "document"
	b.SetBlocks(p.finish())
	return b, nil
}

// parser holds the reading state: a stack of block sinks (the document,
// a .RS div), the list and item being built, the paragraph being
// gathered, and a .TP term waiting for its body.
type parser struct {
	meta        bundle.Meta
	stack       []*sink
	para        []model.Inline
	term        []model.Inline // a .TP/.IP term waiting for its body
	termPending bool           // a .TP was seen and its term not yet read
	ordStart    int            // an .IP number tag: the next list is ordered, from here (0: no)

	// -mdoc reading (mdoc.go)
	mdName  string   // the page's command name, from its first .Nm
	mdBF    string   // a .Bf in force: "", "emph", "literal", "symbolic"
	mdLists []string // the .Bl kinds in force, outer first
	mdBdDiv bool     // a filled .Bd is open as a sink
}

type sink struct {
	blocks []*model.Block
	list   *model.Block // the list being built here, if any
	item   *model.Block // its current item
}

func (p *parser) cur() *sink {
	if len(p.stack) == 0 {
		p.stack = append(p.stack, &sink{})
	}
	return p.stack[len(p.stack)-1]
}

// finish unwinds any .RS left open and gives the document's blocks.
func (p *parser) finish() []*model.Block {
	p.flushPara()
	for len(p.stack) > 1 {
		top := p.stack[len(p.stack)-1]
		p.stack = p.stack[:len(p.stack)-1]
		p.cur().blocks = append(p.cur().blocks, &model.Block{Kind: model.Div, Children: top.blocks})
	}
	return p.cur().blocks
}

// add puts a block where blocks go now: the current item, else the
// current sink.
func (p *parser) add(bl *model.Block) {
	s := p.cur()
	if s.item != nil {
		s.item.Children = append(s.item.Children, bl)
		return
	}
	s.blocks = append(s.blocks, bl)
}

// flushPara ends the paragraph being gathered, as the body of a
// waiting term's item or as a block of its own.
func (p *parser) flushPara() {
	if p.termPending || p.term != nil {
		term, ins := p.term, p.para
		p.term, p.para, p.termPending = nil, nil, false
		if len(term) == 0 && len(ins) == 0 {
			return
		}
		it := &model.Block{Kind: model.Item}
		it.Children = append(it.Children, &model.Block{Kind: model.Para, Inlines: termBody(term, ins)})
		p.cur().item = nil
		p.openList().Children = append(p.openList().Children, it)
		return
	}
	if len(p.para) == 0 {
		return
	}
	ins := p.para
	p.para = nil
	p.add(&model.Block{Kind: model.Para, Inlines: ins})
}

// termBody joins a term and its body in one paragraph: a term of one
// run leads it (a plain run made strong, as .TP prints its term
// bold); a term of several runs simply stands before the body in the
// same paragraph, its own fonts kept.
func termBody(term, body []model.Inline) []model.Inline {
	if len(body) > 0 && body[0].Kind == model.Text && !strings.HasPrefix(body[0].Text, " ") &&
		len(term) > 0 && !strings.HasSuffix(plainText(term[len(term)-1:]), " ") {
		body = append([]model.Inline{model.T(" ")}, body...)
	}
	if len(term) == 1 {
		t := term[0]
		if t.Kind == model.Text {
			t = model.Inline{Kind: model.Strong, Children: []model.Inline{t}}
		}
		return append([]model.Inline{t}, body...)
	}
	return append(term, body...)
}

// openList is the list being built in the current sink, made if none.
func (p *parser) openList() *model.Block {
	s := p.cur()
	if s.list == nil {
		s.list = &model.Block{Kind: model.List}
		if p.ordStart > 0 {
			s.list.Ordered = true
			s.list.Start = p.ordStart
			p.ordStart = 0
		}
		s.blocks = append(s.blocks, s.list)
	}
	return s.list
}

// closeList ends the list being built (a heading or a paragraph at the
// list's own level does).
func (p *parser) closeList() {
	s := p.cur()
	s.list, s.item = nil, nil
}

// flushItem ends the current item's gathering.
func (p *parser) flushItem() { p.cur().item = nil }

// text adds a text line's inlines to the paragraph being gathered; a
// waiting term takes the line instead.
func (p *parser) text(line string) {
	ins := parseInlines(line)
	if len(ins) == 0 {
		return
	}
	if p.termPending && p.term == nil {
		p.term = ins
		return
	}
	if len(p.para) > 0 {
		p.para = append(p.para, model.T(" "))
	}
	p.para = append(p.para, ins...)
}

// parse is the line-by-line reading.
//
//nolint:gocyclo,funlen // one case a macro
func (p *parser) parse(src string) {
	lines := strings.Split(src, "\n")
	for i := 0; i < len(lines); i++ {
		line := lines[i]
		if !strings.HasPrefix(line, ".") && !strings.HasPrefix(line, "'") {
			if strings.TrimSpace(line) == "" {
				p.flushPara()
				continue
			}
			p.text(line)
			continue
		}
		name, rest := macroLine(line)
		switch name {
		case "", "\\\"": // a comment
		case "TH":
			p.flushPara()
			args := splitArgs(rest)
			if len(args) > 0 {
				p.meta.Title = plainText(parseInlines(args[0]))
			}
		case "SH", "SS":
			p.flushPara()
			p.closeList()
			level := 1
			if name == "SS" {
				level = 2
			}
			text := plainText(parseInlines(strings.Join(splitArgs(rest), " ")))
			p.add(&model.Block{Kind: model.Heading, Level: level, Inlines: []model.Inline{model.T(text)}})
		case "PP", "LP", "P":
			p.flushPara()
			p.closeList()
		case "sp", "br":
			p.flushPara()
		case "TP", "TQ":
			p.flushPara()
			p.flushItem()
			p.termPending = true // the next line or font macro is the term
		case "IP", "HP":
			p.flushPara()
			p.flushItem()
			args := splitArgs(rest)
			if name == "IP" && len(args) > 0 {
				tag := plainText(parseInlines(args[0]))
				if n, ok := listNumber(tag); ok {
					if s := p.cur(); s.list != nil && !s.list.Ordered {
						p.closeList() // a change of list kind starts a list
					}
					p.ordStart = n
				} else if tag != "•" && tag != "-" && tag != "·" {
					p.term = parseInlines(args[0])
					p.termPending = true
					continue
				}
			}
			it := &model.Block{Kind: model.Item}
			p.openList().Children = append(p.openList().Children, it)
			p.cur().item = it
		case "RS":
			p.flushPara()
			p.closeList()
			p.stack = append(p.stack, &sink{})
		case "RE":
			p.flushPara()
			p.closeList()
			if len(p.stack) > 1 {
				top := p.stack[len(p.stack)-1]
				p.stack = p.stack[:len(p.stack)-1]
				p.add(&model.Block{Kind: model.Div, Children: top.blocks})
			}
		case "nf", "EX":
			p.flushPara()
			var code []string
			for i++; i < len(lines); i++ {
				l := lines[i]
				if n, _ := macroLine(l); n == "fi" || n == "EE" {
					break
				}
				code = append(code, stripEscapes(l))
			}
			p.add(&model.Block{Kind: model.Code, Text: strings.Join(code, "\n") + "\n"})
		case "TS":
			p.flushPara()
			i = p.tbl(lines, i)
		case "EQ":
			p.flushPara()
			var code []string
			for i++; i < len(lines); i++ {
				if n, _ := macroLine(lines[i]); n == "EN" {
					break
				}
				code = append(code, lines[i])
			}
			if ins, ok := eqnText(code); ok {
				p.add(&model.Block{Kind: model.Para, Inlines: ins})
			} else if len(code) > 0 {
				var plain []string
				for _, l := range code {
					plain = append(plain, stripEscapes(l))
				}
				p.add(&model.Block{Kind: model.Code, Text: strings.Join(plain, "\n") + "\n"})
			}
		case "B", "I", "BI", "BR", "RB", "RI", "IB", "IR", "SM", "SB":
			ins := fontMacro(name, rest)
			if p.termPending && p.term == nil {
				p.term = ins
				continue
			}
			if len(p.para) > 0 {
				p.para = append(p.para, model.T(" "))
			}
			p.para = append(p.para, ins...)
		case "UR", "MT":
			p.flushPara()
			args := splitArgs(rest)
			url := ""
			if len(args) > 0 {
				url = args[0]
			}
			var textLines []string
			trail := ""
			for i++; i < len(lines); i++ {
				if n, r := macroLine(lines[i]); n == "UE" || n == "ME" {
					// man passes a link's trailing punctuation as the
					// closing macro's arguments (.UE .): it is text
					// after the link, not part of it
					trail = strings.Join(splitArgs(r), "")
					break
				}
				if !strings.HasPrefix(lines[i], ".") {
					textLines = append(textLines, lines[i])
				}
			}
			linkText := parseInlines(strings.Join(textLines, " "))
			if len(linkText) == 0 {
				linkText = []model.Inline{model.T(url)}
			}
			ins := []model.Inline{{Kind: model.Link, URL: url, Children: linkText}}
			if trail != "" {
				ins = append(ins, parseInlines(trail)...)
			}
			p.add(&model.Block{Kind: model.Para, Inlines: ins})
		case "SY":
			// a synopsis is a hanging list of command forms: the .SY
			// line is the item's term, what follows to .YS its body;
			// the list runs on over the section's forms, and a
			// heading or .PP ends it as elsewhere
			p.flushPara()
			p.flushItem()
			if rest != "" {
				p.term = parseInlines(rest + " ")
			}
			p.termPending = true
		case "YS":
			p.flushPara()
		case "OP":
			p.flushPara()
		default:
			// spacing, fonts' sizes, definitions and the rest of the
			// typesetter's instructions: not the document's text
		}
	}
	p.flushPara()
}

// tbl reads a tbl table from its .TS line to its .TE, and returns the
// .TE line's index. The format section is the lines before the data:
// options end with ;, the column formats are the last ;-separated
// part, ending with a dot.
func (p *parser) tbl(lines []string, i int) int {
	var align []string
	var rows [][][]model.Inline
	var rowFmts [][]string
	header := false
	data := false
	var format []string
	var curFmt []string
	for i++; i < len(lines); i++ {
		l := lines[i]
		if n, _ := macroLine(l); n == "TE" {
			break
		}
		if !data {
			format = append(format, strings.TrimSpace(l))
			if strings.HasSuffix(strings.TrimSpace(l), ".") {
				data = true
				spec := strings.Join(format, " ")
				if at := strings.LastIndex(spec, ";"); at >= 0 {
					spec = spec[at+1:]
				}
				for _, f := range strings.Fields(strings.TrimSuffix(strings.TrimSpace(spec), ".")) {
					curFmt = append(curFmt, f)
					switch f[0] {
					case 'c', 'C':
						align = append(align, "center")
					case 'r', 'R':
						align = append(align, "right")
					default:
						align = append(align, "")
					}
				}
			}
			continue
		}
		if n, _ := macroLine(l); n == "T&" { // a format change for the rows after it
			var nf []string
			for i++; i < len(lines); i++ {
				nf = append(nf, strings.TrimSpace(lines[i]))
				if strings.HasSuffix(strings.TrimSpace(lines[i]), ".") {
					break
				}
			}
			curFmt = strings.Fields(strings.TrimSuffix(strings.Join(nf, " "), "."))
			continue
		}
		if strings.TrimSpace(l) == "_" || strings.TrimSpace(l) == "=" {
			if len(rows) == 1 {
				header = true
			}
			continue
		}
		row, adv := tblRow(lines, i)
		i = adv
		rows = append(rows, row)
		rowFmts = append(rowFmts, curFmt)
	}
	bl := &model.Block{Kind: model.Table, Rows: rows, Align: align, Header: header}
	tblSpans(bl, rowFmts)
	p.add(bl)
	return i
}

// tblSpans reads a tbl table's spans from its rows' format lines: an
// s column is covered by the cell to its left, a ^ column by the cell
// above it; together they give each origin cell its span.
func tblSpans(bl *model.Block, rowFmts [][]string) {
	type cell struct{ r, c int }
	origin := map[cell]cell{}
	marked := false
	for r, row := range bl.Rows {
		for c := range row {
			o := cell{r, c}
			if r < len(rowFmts) && c < len(rowFmts[r]) {
				switch rowFmts[r][c] {
				case "s", "S":
					if c > 0 {
						o, marked = origin[cell{r, c - 1}], true
					}
				case "^":
					if r > 0 && c < len(bl.Rows[r-1]) {
						o, marked = origin[cell{r - 1, c}], true
					}
				}
			}
			origin[cell{r, c}] = o
		}
	}
	if !marked {
		return
	}
	spans := make([][]model.CellSpan, len(bl.Rows))
	for r := range spans {
		spans[r] = make([]model.CellSpan, len(bl.Rows[r]))
	}
	for pos, o := range origin {
		if pos == o {
			continue
		}
		s := spans[o.r][o.c]
		s.Cols = max(s.Cols, pos.c-o.c+1)
		s.Rows = max(s.Rows, pos.r-o.r+1)
		spans[o.r][o.c] = s
		bl.Rows[pos.r][pos.c] = []model.Inline{}
	}
	for _, row := range spans {
		for _, s := range row {
			if s.Cols > 1 || s.Rows > 1 {
				bl.Spans = spans
				return
			}
		}
	}
}

// tblRow reads one row (cells by tabs, a T{ … T} cell over lines).
func tblRow(lines []string, i int) ([][]model.Inline, int) {
	var cells [][]model.Inline
	rest := lines[i]
	for {
		var cell string
		if strings.HasPrefix(rest, "T{") {
			var parts []string
			rest = strings.TrimPrefix(rest, "T{")
			for {
				end := strings.Index(rest, "T}")
				if end >= 0 {
					parts = append(parts, rest[:end])
					rest = rest[end+2:]
					break
				}
				parts = append(parts, rest)
				i++
				if i >= len(lines) {
					break
				}
				rest = lines[i]
			}
			cell = strings.Join(parts, " ")
			rest = strings.TrimPrefix(rest, "\t")
		} else {
			cell, rest, _ = strings.Cut(rest, "\t")
		}
		cells = append(cells, parseInlines(strings.TrimSpace(cell)))
		if rest == "" {
			return cells, i
		}
	}
}

// listNumber is an .IP tag that is a list number ("1.", "2)", "iii.",
// "b)"): the number and true. Roman numerals and letters are the
// marks documents number lists with, as model.ListMark writes them.
func listNumber(tag string) (int, bool) {
	t := strings.TrimSuffix(strings.TrimSuffix(tag, "."), ")")
	if t == "" {
		return 0, false
	}
	n := 0
	for _, c := range t {
		if c < '0' || c > '9' {
			n = -1
			break
		}
		n = n*10 + int(c-'0')
	}
	if n >= 0 {
		return n, true
	}
	if len(t) == 1 { // one character is a letter mark (a, b, c), not a roman 100
		switch {
		case 'a' <= t[0] && t[0] <= 'z':
			return int(t[0]-'a') + 1, true
		case 'A' <= t[0] && t[0] <= 'Z':
			return int(t[0]-'A') + 1, true
		}
	}
	if v, ok := romanNumber(t); ok {
		return v, true
	}
	return 0, false
}

// romanNumber reads a roman numeral, either case ("iv", "IX").
func romanNumber(t string) (int, bool) {
	vals := map[byte]int{'i': 1, 'v': 5, 'x': 10, 'l': 50, 'c': 100, 'd': 500, 'm': 1000,
		'I': 1, 'V': 5, 'X': 10, 'L': 50, 'C': 100, 'D': 500, 'M': 1000}
	n, prev := 0, 0
	for i := len(t) - 1; i >= 0; i-- {
		v, ok := vals[t[i]]
		if !ok {
			return 0, false
		}
		if v < prev {
			n -= v
		} else {
			n += v
			prev = v
		}
	}
	return n, n > 0
}

// macroLine splits a request line into its macro's name and the rest;
// a comment line's name is `\"`.
func macroLine(line string) (string, string) {
	if strings.HasPrefix(line, `.\"`) || strings.HasPrefix(line, `'\"`) {
		return `\"`, ""
	}
	line = strings.TrimLeft(line, ".'")
	name, rest, _ := strings.Cut(line, " ")
	return name, strings.TrimSpace(rest)
}

// splitArgs splits a macro's arguments: quoted strings hold together,
// "" inside one is a quote.
func splitArgs(s string) []string {
	var args []string
	for len(strings.TrimSpace(s)) > 0 {
		s = strings.TrimLeft(s, " \t")
		if s == "" {
			break
		}
		if s[0] == '"' {
			var arg strings.Builder
			s = s[1:]
			for len(s) > 0 {
				if s[0] == '"' {
					if len(s) > 1 && s[1] == '"' {
						arg.WriteByte('"')
						s = s[2:]
						continue
					}
					s = s[1:]
					break
				}
				arg.WriteByte(s[0])
				s = s[1:]
			}
			args = append(args, arg.String())
			continue
		}
		at := strings.IndexAny(s, " \t")
		if at < 0 {
			args = append(args, s)
			break
		}
		args = append(args, s[:at])
		s = s[at+1:]
	}
	return args
}

// fontMacro is a font macro line (.B, .BR, …) as inlines: its
// arguments in turn in the macro's two fonts (R is plain, B strong, I
// italic; a one-font macro sets all its arguments in it).
func fontMacro(name, rest string) []model.Inline {
	args := splitArgs(rest)
	one := map[string]model.InlineKind{"B": model.Strong, "I": model.Emph, "SM": model.Text, "SB": model.Strong}
	if k, ok := one[name]; ok {
		text := strings.Join(args, " ")
		if k == model.Text {
			return parseInlines(text)
		}
		return []model.Inline{{Kind: k, Children: parseInlines(text)}}
	}
	first, second := model.Strong, model.Text // BR
	switch name {
	case "BI":
		second = model.Emph
	case "RB":
		first, second = model.Text, model.Strong
	case "RI":
		first, second = model.Text, model.Emph
	case "IB":
		first, second = model.Emph, model.Strong
	case "IR":
		first = model.Emph
	}
	var out []model.Inline
	for i, a := range args {
		k := first
		if i%2 == 1 {
			k = second
		}
		ins := parseInlines(a)
		if k == model.Text {
			out = append(out, ins...)
		} else {
			out = append(out, model.Inline{Kind: k, Children: ins})
		}
		if i < len(args)-1 {
			out = append(out, model.T(" "))
		}
	}
	return out
}
