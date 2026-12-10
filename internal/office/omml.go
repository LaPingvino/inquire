package office

import "strings"

// NSMath is Office Math's namespace (OMML, in DOCX and in PPTX's a14:m).
const NSMath = "http://schemas.openxmlformats.org/officeDocument/2006/math"

var naryOps = map[string]string{"∑": `\sum`, "∏": `\prod`, "∫": `\int`, "∬": `\iint`, "∭": `\iiint`, "∮": `\oint`,
	"⋃": `\bigcup`, "⋂": `\bigcap`}

var accents = map[string]string{"̂": `\hat`, "^": `\hat`, "̃": `\tilde`, "~": `\tilde`, "̄": `\bar`, "‾": `\overline`,
	"¯": `\bar`, "̇": `\dot`, "̈": `\ddot`, "⃗": `\vec`, "→": `\vec`, "̆": `\breve`, "̌": `\check`, "́": `\acute`, "̀": `\grave`}

// OMML is the LaTeX of Office Math: an m:oMath or m:oMathPara element or
// any part of one (without $ delimiters).
func OMML(n *Node) string { return strings.TrimSpace(omml(n)) }

// mathArg is the LaTeX of n's child m:name.
func mathArg(n *Node, name string) string { return omml(n.Child(NSMath, name)) }

// mathProp is the m:val of the property n's m:pr/m:name, and whether it
// is set.
func mathProp(n *Node, pr, name string) (string, bool) {
	p := n.Child(NSMath, pr).Child(NSMath, name)
	if p == nil {
		return "", false
	}
	return p.Get(NSMath, "val"), true
}

//nolint:gocyclo // one case an OMML element
func omml(n *Node) string {
	if n == nil {
		return ""
	}
	var sb strings.Builder
	for _, k := range n.Elements() {
		if k.Name.Space != NSMath {
			continue // run properties of the host format, …
		}
		switch k.Name.Local {
		case "r":
			sb.WriteString(mathText(k.Child(NSMath, "t").InnerText()))
		case "f":
			sb.WriteString(`\frac{` + mathArg(k, "num") + `}{` + mathArg(k, "den") + `}`)
		case "sSup":
			sb.WriteString(`{` + mathArg(k, "e") + `}^{` + mathArg(k, "sup") + `}`)
		case "sSub":
			sb.WriteString(`{` + mathArg(k, "e") + `}_{` + mathArg(k, "sub") + `}`)
		case "sSubSup":
			sb.WriteString(`{` + mathArg(k, "e") + `}_{` + mathArg(k, "sub") + `}^{` + mathArg(k, "sup") + `}`)
		case "sPre":
			sb.WriteString(`{}_{` + mathArg(k, "sub") + `}^{` + mathArg(k, "sup") + `}{` + mathArg(k, "e") + `}`)
		case "rad":
			if deg := mathArg(k, "deg"); strings.TrimSpace(deg) != "" {
				sb.WriteString(`\sqrt[` + deg + `]{` + mathArg(k, "e") + `}`)
			} else {
				sb.WriteString(`\sqrt{` + mathArg(k, "e") + `}`)
			}
		case "d":
			sb.WriteString(delimited(k))
		case "eqArr", "m":
			sb.WriteString(array(k))
		case "nary":
			sb.WriteString(nary(k))
		case "func":
			sb.WriteString(mathArg(k, "fName") + ` ` + mathArg(k, "e"))
		case "acc":
			c, ok := mathProp(k, "accPr", "chr")
			if !ok {
				c = "̂"
			}
			sb.WriteString(accent(c, mathArg(k, "e")))
		case "bar":
			if p, _ := mathProp(k, "barPr", "pos"); p == "top" {
				sb.WriteString(`\overline{` + mathArg(k, "e") + `}`)
			} else {
				sb.WriteString(`\underline{` + mathArg(k, "e") + `}`)
			}
		case "limLow":
			sb.WriteString(`{` + mathArg(k, "e") + `}_{` + mathArg(k, "lim") + `}`)
		case "limUpp":
			sb.WriteString(`{` + mathArg(k, "e") + `}^{` + mathArg(k, "lim") + `}`)
		default:
			if strings.HasSuffix(k.Name.Local, "Pr") {
				continue // properties
			}
			sb.WriteString(omml(k)) // oMath, oMathPara, e, groupChr, box, borderBox, phant, …
		}
	}
	return sb.String()
}

// mathText is a run's text: LaTeX's special characters escaped.
func mathText(s string) string {
	r := strings.NewReplacer(`\`, `\backslash `, `{`, `\{`, `}`, `\}`, `#`, `\#`, `%`, `\%`, `&`, `\&`, `$`, `\$`, `_`, `\_`)
	return r.Replace(s)
}

func accent(c, e string) string {
	if cmd, ok := accents[c]; ok {
		return cmd + `{` + e + `}`
	}
	return e + c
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

// delimited is m:d: its parts between delimiters.
func delimited(k *Node) string {
	beg, ok := mathProp(k, "dPr", "begChr")
	if !ok {
		beg = "("
	}
	end, ok := mathProp(k, "dPr", "endChr")
	if !ok {
		end = ")"
	}
	sep, ok := mathProp(k, "dPr", "sepChr")
	if !ok {
		sep = "|"
	}
	var parts []string
	for _, e := range k.Children(NSMath, "e") {
		parts = append(parts, omml(e))
	}
	return `\left` + delim(beg) + strings.Join(parts, sep) + `\right` + delim(end)
}

// array is m:eqArr or m:m: rows (of cells) as a matrix.
func array(k *Node) string {
	var rows []string
	for _, e := range k.Elements() {
		switch {
		case e.Is(NSMath, "e"):
			rows = append(rows, omml(e))
		case e.Is(NSMath, "mr"):
			var cells []string
			for _, c := range e.Children(NSMath, "e") {
				cells = append(cells, omml(c))
			}
			rows = append(rows, strings.Join(cells, " & "))
		}
	}
	return `\begin{matrix}` + strings.Join(rows, `\\`) + `\end{matrix}`
}

// nary is m:nary: an operator with its limits and operand.
func nary(k *Node) string {
	var out strings.Builder
	op := `\int`
	if c, ok := mathProp(k, "naryPr", "chr"); ok {
		if o, ok := naryOps[c]; ok {
			op = o
		} else if c != "" {
			op = c
		}
	}
	out.WriteString(op)
	if s := mathArg(k, "sub"); s != "" {
		out.WriteString(`_{` + s + `}`)
	}
	if s := mathArg(k, "sup"); s != "" {
		out.WriteString(`^{` + s + `}`)
	}
	out.WriteString(`{` + mathArg(k, "e") + `}`)
	return out.String()
}
