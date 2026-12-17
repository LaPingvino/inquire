package roff

import (
	"strings"

	"github.com/LaPingvino/inquire/model"
)

// This file reads a man page written for the -mdoc macros (a page
// with .Dd/.Dt) into the same model read.go reads -man into: .Dt is
// the title, .Sh/.Ss sections, .Nm/.Nd the name, the content macros
// (.Fl, .Ar, .Cm, .Ic, .Pa, .Ev, .Va, .Vt, .Em, .Sy, .Li, .Er, .Fa,
// .Fn, .An, .Ad, .St, .Xr, .Sx) the fonts and kinds they mean, the
// quote macros (.Dq, .Sq, .Pq, .Bq, .Ql, .Op, .Oo/.Oc) their marks,
// .Bl/.It/.El lists (-tag a term list, -bullet a bullet list, -enum a
// numbered one; -column and -ohang read as -tag), .Bd -literal code,
// .Bf fonts in force. -mdoc's own punctuation rules are kept: a
// punctuation argument stands against what it follows, an opening
// bracket against what follows it. Reference blocks (.Rs/.Re) are
// left out, as -man's typesetter instructions are.

// isMdoc says whether a page is written for -mdoc: it opens with a
// .Dd (date) or .Dt (title) line, which -man never uses.
func isMdoc(src string) bool {
	for _, line := range strings.Split(src, "\n") {
		if line == ".Dd" || line == ".Dt" ||
			strings.HasPrefix(line, ".Dd ") || strings.HasPrefix(line, ".Dt ") {
			return true
		}
		if strings.HasPrefix(line, ".TH") {
			return false // a -man page, decided
		}
	}
	return false
}

// mdocContent are the macros whose arguments are a paragraph's text.
var mdocContent = map[string]bool{
	"Fl": true, "Ar": true, "Cm": true, "Ic": true, "Pa": true,
	"Ev": true, "Va": true, "Vt": true, "Em": true, "Sy": true,
	"Li": true, "Er": true, "Fa": true, "Fn": true, "An": true,
	"Ad": true, "St": true, "Xr": true, "Sx": true, "Dq": true,
	"Sq": true, "Pq": true, "Bq": true, "Ql": true, "Op": true,
	"Oo": true, "Oc": true, "Pf": true, "Ns": true, "No": true,
	"Nm": true, "Nd": true,
}

// parseMdoc is the -mdoc line-by-line reading.
//
//nolint:gocyclo,funlen // one case a macro
func (p *parser) parseMdoc(src string) {
	lines := strings.Split(src, "\n")
	for i := 0; i < len(lines); i++ {
		line := lines[i]
		if !strings.HasPrefix(line, ".") && !strings.HasPrefix(line, "'") {
			if strings.TrimSpace(line) == "" {
				p.flushPara()
				continue
			}
			p.mdocText(line)
			continue
		}
		name, rest := macroLine(line)
		args := splitArgs(rest)
		switch name {
		case "", "\\\"": // a comment
		case "Dd", "Os":
			// the date and the system: not the document's text
		case "Dt":
			if len(args) > 0 {
				p.meta.Title = plainText(parseInlines(args[0]))
			}
		case "Sh", "Ss":
			p.flushPara()
			p.closeList()
			p.mdLists = nil
			level := 1
			if name == "Ss" {
				level = 2
			}
			text := plainText(parseInlines(strings.Join(args, " ")))
			p.add(&model.Block{Kind: model.Heading, Level: level, Inlines: []model.Inline{model.T(text)}})
		case "Pp":
			p.flushPara()
		case "Bl":
			p.flushPara()
			p.flushItem()
			p.closeList()
			kind := "item"
			for _, a := range args {
				switch a {
				case "-tag", "-column", "-ohang":
					kind = "tag"
				case "-bullet", "-dash", "-hyphen":
					kind = "bullet"
				case "-enum":
					kind = "enum"
				}
			}
			p.mdLists = append(p.mdLists, kind)
		case "It":
			p.flushPara()
			p.flushItem()
			kind := "tag"
			if len(p.mdLists) > 0 {
				kind = p.mdLists[len(p.mdLists)-1]
			}
			switch kind {
			case "tag":
				if len(args) > 0 {
					p.term = p.mdocLine(args)
				}
				p.termPending = true
			case "enum":
				if s := p.cur(); s.list == nil || !s.list.Ordered {
					p.ordStart = 1
				}
				it := &model.Block{Kind: model.Item}
				p.openList().Children = append(p.openList().Children, it)
				p.cur().item = it
			default: // bullet, item
				it := &model.Block{Kind: model.Item}
				p.openList().Children = append(p.openList().Children, it)
				p.cur().item = it
			}
		case "El":
			p.flushPara()
			p.flushItem()
			p.closeList()
			if len(p.mdLists) > 0 {
				p.mdLists = p.mdLists[:len(p.mdLists)-1]
			}
		case "Bd":
			p.flushPara()
			literal := false
			for _, a := range args {
				if a == "-literal" || a == "-unfilled" {
					literal = true
				}
			}
			if literal {
				var code []string
				for i++; i < len(lines); i++ {
					if n, _ := macroLine(lines[i]); n == "Ed" {
						break
					}
					code = append(code, stripEscapes(lines[i]))
				}
				if len(code) > 0 {
					p.add(&model.Block{Kind: model.Code, Text: strings.Join(code, "\n") + "\n"})
				}
			} else {
				p.closeList()
				p.stack = append(p.stack, &sink{})
				p.mdBdDiv = true
			}
		case "Ed":
			if p.mdBdDiv {
				p.flushPara()
				p.closeList()
				if len(p.stack) > 1 {
					top := p.stack[len(p.stack)-1]
					p.stack = p.stack[:len(p.stack)-1]
					p.add(&model.Block{Kind: model.Div, Children: top.blocks})
				}
				p.mdBdDiv = false
			}
		case "Bf":
			p.mdBF = ""
			for _, a := range args {
				switch strings.TrimPrefix(a, "-") {
				case "emphasis", "Em":
					p.mdBF = "emph"
				case "literal", "Li":
					p.mdBF = "literal"
				case "symbolic", "Sy":
					p.mdBF = "symbolic"
				}
			}
		case "Ef":
			p.mdBF = ""
		case "Dl":
			p.flushPara()
			if rest != "" {
				p.add(&model.Block{Kind: model.Code, Text: stripEscapes(rest) + "\n"})
			}
		case "D1":
			p.flushPara()
			p.addInlines(p.mdocLine(args))
			p.flushPara()
		default:
			if mdocContent[name] {
				toks := append([]string{name}, args...)
				if name == "Nm" && len(args) > 0 && p.mdName == "" {
					p.mdName = plainText(parseInlines(args[0]))
				}
				if name == "Nd" {
					p.addInlines([]model.Inline{model.T("—")})
				}
				p.addInlines(p.mdocLine(toks))
			}
			// .Rs/.Re references, .Ta cells and the rest: left out
		}
	}
	p.flushPara()
}

// mdocText adds a text line, in the .Bf font in force if any.
func (p *parser) mdocText(line string) {
	ins := parseInlines(line)
	if p.mdBF != "" {
		for i, in := range ins {
			if in.Kind != model.Text {
				continue
			}
			switch p.mdBF {
			case "emph":
				ins[i] = model.Inline{Kind: model.Emph, Children: []model.Inline{in}}
			case "symbolic":
				ins[i] = model.Inline{Kind: model.Strong, Children: []model.Inline{in}}
			case "literal":
				ins[i] = model.Inline{Kind: model.CodeSpan, Text: in.Text}
			}
		}
	}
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

// addInlines adds inlines to the paragraph being gathered (a waiting
// term takes them instead), with the space a new line of text gets.
func (p *parser) addInlines(ins []model.Inline) {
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

// mdocOut gathers a rendered argument list: pieces stand a space
// apart, unless one hugs what it follows (an opening bracket, a .Pf
// prefix, a .Ns join).
type mdocOut struct {
	ins []model.Inline
	hug bool
}

func (o *mdocOut) add(ins []model.Inline) {
	if len(ins) == 0 {
		return
	}
	if len(o.ins) > 0 && !o.hug {
		o.ins = append(o.ins, model.T(" "))
	}
	o.ins = append(o.ins, ins...)
	o.hug = false
}

// punct sets a closing mark against what precedes it.
func (o *mdocOut) punct(s string) {
	if n := len(o.ins); n > 0 && o.ins[n-1].Kind == model.Text {
		o.ins[n-1].Text += s
	} else {
		o.ins = append(o.ins, model.T(s))
	}
	o.hug = false
}

// open sets an opening bracket: spaced before it, hugging after it.
func (o *mdocOut) open(s string) {
	o.add([]model.Inline{model.T(s)})
	o.hug = true
}

// mdocLine renders a whole argument list (a macro name first, for a
// content line), placing the punctuation arguments it meets.
func (p *parser) mdocLine(toks []string) []model.Inline {
	o := &mdocOut{}
	for len(toks) > 0 {
		ins, n := p.mdocRender(toks)
		o.add(ins)
		toks = toks[n:]
		if len(toks) > 0 && mdocPunct(toks[0]) {
			o.punct(toks[0])
			toks = toks[1:]
		} else if n == 0 {
			break
		}
	}
	return o.ins
}

// mdocRender renders tokens until a punctuation argument, which it
// leaves for the caller to place; it gives the tokens it took.
func (p *parser) mdocRender(toks []string) ([]model.Inline, int) {
	o := &mdocOut{}
	i := 0
	for i < len(toks) {
		t := toks[i]
		switch {
		case mdocPunct(t):
			return o.ins, i
		case t == "(" || t == "[":
			o.open(t)
			i++
		case t == ")" || t == "]":
			o.punct(t)
			i++
		case mdocContent[t]:
			ins, n, hug := p.mdocMacro(t, toks[i+1:])
			o.add(ins)
			if hug {
				o.hug = true
			}
			i += 1 + n
		default:
			o.add(parseInlines(t))
			i++
		}
	}
	return o.ins, i
}

// mdocPunct is a closing punctuation argument.
func mdocPunct(t string) bool {
	switch t {
	case ".", ",", ";", ":", "!", "?":
		return true
	}
	return false
}

// mdocMacro renders one content macro over the tokens after it: the
// inlines, how many tokens it took, and whether what follows hugs it
// (.Pf, .Ns, .Oo). Most macros take their arguments greedily, to the
// next macro, bracket or punctuation mark.
func (p *parser) mdocMacro(name string, toks []string) ([]model.Inline, int, bool) {
	switch name {
	case "Ns":
		return nil, 0, true
	case "Pf":
		if len(toks) == 0 {
			return nil, 0, false
		}
		return parseInlines(toks[0]), 1, true
	case "Oo":
		return []model.Inline{model.T("[")}, 0, true
	case "Oc":
		return []model.Inline{model.T("]")}, 0, false
	case "Xr":
		if len(toks) < 2 {
			return styled(toks, model.Text), len(toks), false
		}
		return []model.Inline{model.T(toks[0] + "(" + toks[1] + ")")}, 2, false
	case "Dq", "Sq", "Pq", "Bq", "Op":
		var inner []model.Inline
		n := 0
		if len(toks) > 0 && toks[0] == ":" {
			// the Op : idiom of synopses: a lone colon is the
			// content's first, literal mark, not punctuation
			rest, m := p.mdocRender(toks[1:])
			inner = append(inner, model.T(":"))
			inner = append(inner, rest...)
			n = 1 + m
		} else {
			inner, n = p.mdocRender(toks)
		}
		pair := map[string][2]string{
			"Dq": {"“", "”"}, "Sq": {"‘", "’"}, "Pq": {"(", ")"},
			"Bq": {"[", "]"}, "Op": {"[", "]"},
		}[name]
		out := []model.Inline{model.T(pair[0])}
		out = append(out, inner...)
		out = append(out, model.T(pair[1]))
		return out, n, false
	case "Ql":
		args, n := mdocArgs(toks)
		out := []model.Inline{model.T("‘"),
			{Kind: model.CodeSpan, Text: strings.Join(args, " ")},
			model.T("’")}
		return out, n, false
	}
	args, n := mdocArgs(toks)
	switch name {
	case "Fl":
		var out []model.Inline
		if len(args) == 0 {
			args = []string{""}
		}
		for i, a := range args {
			if i > 0 {
				out = append(out, model.T(" "))
			}
			out = append(out, model.Inline{Kind: model.Strong, Children: parseInlines("-" + a)})
		}
		return out, n, false
	case "Ar":
		if len(args) == 0 {
			args = []string{"file", "..."}
		}
		return styled(args, model.Emph), n, false
	case "Cm", "Ic", "Sy":
		return styled(args, model.Strong), n, false
	case "Pa", "Va", "Vt", "Fa", "Ad":
		return styled(args, model.Emph), n, false
	case "Em":
		return styled(args, model.Emph), n, false
	case "Ev", "Er", "Li":
		return []model.Inline{{Kind: model.CodeSpan, Text: strings.Join(args, " ")}}, n, false
	case "Fn":
		if len(args) == 0 {
			return nil, n, false
		}
		out := []model.Inline{{Kind: model.Strong, Children: parseInlines(args[0])}, model.T("(")}
		if len(args) > 1 {
			out = append(out, model.Inline{Kind: model.Emph, Children: parseInlines(strings.Join(args[1:], ", "))})
		}
		out = append(out, model.T(")"))
		return out, n, false
	case "An":
		for len(args) > 0 && (args[0] == "-split" || args[0] == "-nosplit") {
			args = args[1:]
			n--
		}
		return styled(args, model.Text), n, false
	case "St":
		if len(args) > 0 {
			if s, ok := mdocStandards[args[0]]; ok {
				return []model.Inline{model.T(s)}, 1, false
			}
		}
		return styled(args, model.Text), n, false
	case "Nm":
		if len(args) > 0 {
			if p.mdName == "" {
				p.mdName = plainText(parseInlines(args[0]))
			}
			return styled(args, model.Strong), n, false
		}
		return styled([]string{p.mdName}, model.Strong), n, false
	case "Sx", "Nd", "No":
		return styled(args, model.Text), n, false
	}
	return styled(args, model.Text), n, false
}

// mdocArgs takes a macro's plain arguments: the tokens to the next
// macro, bracket or punctuation mark.
func mdocArgs(toks []string) ([]string, int) {
	n := 0
	for n < len(toks) {
		t := toks[n]
		if mdocContent[t] || mdocPunct(t) || t == "(" || t == "[" || t == ")" || t == "]" {
			break
		}
		n++
	}
	return toks[:n], n
}

// styled is arguments as one run of a kind (roman for plain text),
// their escapes read.
func styled(args []string, kind model.InlineKind) []model.Inline {
	if len(args) == 0 {
		return nil
	}
	ins := parseInlines(strings.Join(args, " "))
	if kind == model.Text {
		return ins
	}
	return []model.Inline{{Kind: kind, Children: ins}}
}

// mdocStandards are the -std names a page most often leans on; a name
// not here prints as it stands.
var mdocStandards = map[string]string{
	"-ansiC":        "ANSI X3.159-1989",
	"-ansiC-89":     "ANSI X3.159-1989",
	"-isoC":         "ISO/IEC 9899:1990",
	"-isoC-99":      "ISO/IEC 9899:1999",
	"-isoC-2011":    "ISO/IEC 9899:2011",
	"-p1003.1-2008": "IEEE Std 1003.1-2008",
	"-p1003.1-2001": "IEEE Std 1003.1-2001",
	"-p1003.1-2004": "IEEE Std 1003.1-2004",
	"-p1003.1":      "IEEE Std 1003.1",
	"-p1003.2":      "IEEE Std 1003.2",
	"-xpg4":         "X/Open Portability Guide Issue 4",
	"-xpg4.2":       "X/Open Portability Guide Issue 4.2",
	"-susv2":        "Version 2 of the Single UNIX Specification",
	"-susv3":        "Version 3 of the Single UNIX Specification",
	"-susv4":        "Version 4 of the Single UNIX Specification",
}
