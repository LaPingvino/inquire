package rtf

import (
	"strings"
)

// math reads an \mmath group (Office Math, as RTF writes OMML) as LaTeX.
func (rd *reader) math(g *node) string {
	return strings.TrimSpace(rd.omml(g))
}

// mathArg is the LaTeX of a group's child destination (\me, \mnum, …).
func (rd *reader) mathArg(g *node, name string) string {
	for _, k := range g.kids {
		if n, _ := k.destination(); k.kind == group && n == name {
			return rd.omml(k)
		}
	}
	return ""
}

// mathProp is a property's value in a group's …Pr group: \mchr, \mbegChr.
func (rd *reader) mathProp(g *node, pr, name string) (string, bool) {
	for _, k := range g.kids {
		if n, _ := k.destination(); k.kind != group || n != pr {
			continue
		}
		for _, p := range k.kids {
			if n, _ := p.destination(); p.kind == group && n == name {
				return strings.TrimSpace(rd.plain(p)), true
			}
		}
	}
	return "", false
}

var naryOps = map[string]string{"∑": `\sum`, "∏": `\prod`, "∫": `\int`, "∬": `\iint`, "∮": `\oint`, "⋃": `\bigcup`, "⋂": `\bigcap`}

// omml is the LaTeX of a math group's content.
//
//nolint:gocyclo // one case an OMML element
func (rd *reader) omml(g *node) string {
	var sb strings.Builder
	for _, k := range g.kids {
		if k.kind != group {
			continue
		}
		name, _ := k.destination()
		switch name {
		case "mr":
			sb.WriteString(rd.plain(k))
		case "mf":
			sb.WriteString(`\frac{` + rd.mathArg(k, "mnum") + `}{` + rd.mathArg(k, "mden") + `}`)
		case "msSup":
			sb.WriteString(`{` + rd.mathArg(k, "me") + `}^{` + rd.mathArg(k, "msup") + `}`)
		case "msSub":
			sb.WriteString(`{` + rd.mathArg(k, "me") + `}_{` + rd.mathArg(k, "msub") + `}`)
		case "msSubSup":
			sb.WriteString(`{` + rd.mathArg(k, "me") + `}_{` + rd.mathArg(k, "msub") + `}^{` + rd.mathArg(k, "msup") + `}`)
		case "msPre":
			sb.WriteString(`{}_{` + rd.mathArg(k, "msub") + `}^{` + rd.mathArg(k, "msup") + `}{` + rd.mathArg(k, "me") + `}`)
		case "mrad":
			if deg := rd.mathArg(k, "mdeg"); strings.TrimSpace(deg) != "" {
				sb.WriteString(`\sqrt[` + deg + `]{` + rd.mathArg(k, "me") + `}`)
			} else {
				sb.WriteString(`\sqrt{` + rd.mathArg(k, "me") + `}`)
			}
		case "md":
			sb.WriteString(rd.delimited(k))
		case "meqArr", "mm":
			sb.WriteString(rd.array(k))
		case "mnary":
			sb.WriteString(rd.nary(k))
		case "mfunc":
			sb.WriteString(rd.mathArg(k, "mfName") + ` ` + rd.mathArg(k, "me"))
		case "mbar", "macc", "mgroupChr", "mborderBox", "mbox", "mphant", "mlimLow", "mlimUpp", "msSubSupPr":
			sb.WriteString(rd.omml(k))
		default:
			if strings.HasSuffix(name, "Pr") {
				continue // properties
			}
			sb.WriteString(rd.omml(k)) // \moMath, \moMathPara, \me, \mlim, … and formatting groups
		}
	}
	return sb.String()
}

// delim is a delimiter character as LaTeX writes it after \left or \right.
func delim(c string) string {
	switch c {
	case "":
		return "."
	case "{":
		return `\{`
	case "}":
		return `\}`
	}
	return c
}

// delimited is \md: its parts between delimiters.
func (rd *reader) delimited(k *node) string {
	var out strings.Builder
	beg, ok := rd.mathProp(k, "mdPr", "mbegChr")
	if !ok {
		beg = "("
	}
	end, ok := rd.mathProp(k, "mdPr", "mendChr")
	if !ok {
		end = ")"
	}
	var parts []string
	for _, e := range k.kids {
		if n, _ := e.destination(); e.kind == group && n == "me" {
			parts = append(parts, rd.omml(e))
		}
	}
	out.WriteString(`\left` + delim(beg) + strings.Join(parts, ",") + `\right` + delim(end))
	return out.String()
}

// array is \meqArr or \mm: rows (of cells) as a matrix.
func (rd *reader) array(k *node) string {
	var out strings.Builder
	var rows []string
	for _, e := range k.kids {
		switch n, _ := e.destination(); {
		case e.kind != group:
		case n == "me":
			rows = append(rows, rd.omml(e))
		case n == "mmr":
			var cells []string
			for _, c := range e.kids {
				if n, _ := c.destination(); c.kind == group && n == "me" {
					cells = append(cells, rd.omml(c))
				}
			}
			rows = append(rows, strings.Join(cells, " & "))
		}
	}
	out.WriteString(`\begin{matrix}` + strings.Join(rows, `\\`) + `\end{matrix}`)
	return out.String()
}

// nary is \mnary: an operator with its limits and operand.
func (rd *reader) nary(k *node) string {
	var out strings.Builder
	op := `\int`
	if c, ok := rd.mathProp(k, "mnaryPr", "mchr"); ok {
		if o, ok := naryOps[c]; ok {
			op = o
		} else if c != "" {
			op = c
		}
	}
	out.WriteString(op)
	if s := rd.mathArg(k, "msub"); s != "" {
		out.WriteString(`_{` + s + `}`)
	}
	if s := rd.mathArg(k, "msup"); s != "" {
		out.WriteString(`^{` + s + `}`)
	}
	out.WriteString(`{` + rd.mathArg(k, "me") + `}`)
	return out.String()
}
