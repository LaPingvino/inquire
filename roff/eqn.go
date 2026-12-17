package roff

import (
	"strings"

	"github.com/LaPingvino/inquire/model"
)

// This file is the small part of eqn that reads as text: an .EQ block
// whose whole content is names, numbers and operators, with sub and
// sup, over, sqrt and braces for grouping. Greek names are their
// letters, the named operators (sum, int, times, …) their signs. A
// block with anything else (matrix, pile, from/to, fonts, sizes,
// definitions) is not read as text at all: the caller keeps it as
// code, whole, rather than half-reading it.

var eqnGreek = map[string]string{
	"alpha": "α", "beta": "β", "gamma": "γ", "delta": "δ", "epsilon": "ε",
	"zeta": "ζ", "eta": "η", "theta": "θ", "iota": "ι", "kappa": "κ",
	"lambda": "λ", "mu": "μ", "nu": "ν", "xi": "ξ", "pi": "π",
	"rho": "ρ", "sigma": "σ", "tau": "τ", "upsilon": "υ", "phi": "φ",
	"chi": "χ", "psi": "ψ", "omega": "ω",
	"ALPHA": "Α", "BETA": "Β", "GAMMA": "Γ", "DELTA": "Δ", "THETA": "Θ",
	"LAMBDA": "Λ", "PI": "Π", "SIGMA": "Σ", "PHI": "Φ", "OMEGA": "Ω",
	"partial": "∂", "grad": "∇", "inf": "∞",
}

var eqnSigns = map[string]string{
	"times": "×", "cdot": "·", "sum": "∑", "prod": "∏", "int": "∫",
	"union": "∪", "inter": "∩", "approx": "≈", "cong": "≅",
	"del": "∂", "half": "½",
}

// eqnOps are tokens that print as they stand.
const eqnOps = "+-=<>(),.;:!?/|*'"

// eqnBail are eqn's constructs outside the subset (and its setup
// words): a block using one is kept as code, whole.
var eqnBail = map[string]bool{
	"from": true, "to": true, "above": true, "below": true,
	"matrix": true, "pile": true, "lpile": true, "rpile": true,
	"cpile": true, "stack": true, "lineup": true, "mark": true,
	"left": true, "right": true, "hat": true, "tilde": true,
	"bar": true, "under": true, "vec": true, "dyad": true,
	"dot": true, "dotdot": true, "fat": true, "roman": true,
	"italic": true, "bold": true, "font": true, "size": true,
	"gsize": true, "define": true, "delim": true, "space": true,
	"back": true, "fwd": true, "up": true, "down": true,
	"col": true, "lcol": true, "rcol": true, "ccol": true,
}

// eqnText reads an eqn block's lines as a paragraph's inlines, in the
// subset above; false when the block uses anything outside it.
func eqnText(lines []string) ([]model.Inline, bool) {
	src := strings.Join(lines, " ")
	toks := eqnTokens(src)
	if len(toks) == 0 {
		return nil, false
	}
	var out []model.Inline
	var text strings.Builder
	// afterScript: a sub/superscript was just set, so the next word
	// stands apart from it though the text run is new; hug: what was
	// just set (a √, a /) takes the next word against it.
	afterScript, hug := false, false
	flush := func() {
		if text.Len() > 0 {
			out = append(out, model.T(text.String()))
			text.Reset()
		}
	}
	// spaced writes a word with the spaces eqn's layout implies:
	// words stand apart, operators and marks hug what they follow.
	spaced := func(s string) {
		if (text.Len() > 0 || afterScript) && !hug {
			text.WriteString(" ")
		}
		text.WriteString(s)
		afterScript, hug = false, false
	}
	for i := 0; i < len(toks); i++ {
		t := toks[i]
		if eqnBail[t] {
			return nil, false // a construct outside the subset, or the typesetter's own setup
		}
		switch {
		case t == "{" || t == "}":
			// grouping only: nothing prints
		case t == "sub" || t == "sup":
			if i+1 >= len(toks) {
				return nil, false
			}
			script, n := eqnScript(toks[i+1:])
			if script == "" {
				return nil, false
			}
			flush()
			kind := model.Sub
			if t == "sup" {
				kind = model.Sup
			}
			out = append(out, model.Inline{Kind: kind, Children: []model.Inline{model.T(script)}})
			afterScript, hug = true, false
			i += n
		case t == "over":
			text.WriteString("/")
			hug = true
		case t == "sqrt":
			spaced("√")
			hug = true
		case strings.HasPrefix(t, "\x00"):
			spaced(strings.TrimPrefix(t, "\x00"))
		case eqnGreek[t] != "":
			spaced(eqnGreek[t])
		case eqnSigns[t] != "":
			spaced(eqnSigns[t])
		case t == "==":
			spaced("=")
		case t == "!=":
			spaced("≠")
		case t == "<=":
			spaced("≤")
		case t == ">=":
			spaced("≥")
		case t == "+-":
			spaced("±")
		case eqnWord(t):
			spaced(t)
		default:
			return nil, false
		}
	}
	flush()
	if len(out) == 0 {
		return nil, false
	}
	return out, true
}

// eqnScript is a sub/sup script at the head of toks: one word, or a
// braced group of words; its text and how many tokens it took (0 and
// "" when it is not a script this subset reads).
func eqnScript(toks []string) (string, int) {
	if len(toks) == 0 {
		return "", 0
	}
	if toks[0] != "{" {
		if eqnGreek[toks[0]] != "" {
			return eqnGreek[toks[0]], 1
		}
		if eqnWord(toks[0]) {
			return toks[0], 1
		}
		return "", 0
	}
	var parts []string
	for i := 1; i < len(toks); i++ {
		if toks[i] == "}" {
			if len(parts) == 0 {
				return "", 0
			}
			return strings.Join(parts, " "), i + 1
		}
		if g := eqnGreek[toks[i]]; g != "" {
			parts = append(parts, g)
		} else if eqnWord(toks[i]) {
			parts = append(parts, toks[i])
		} else {
			return "", 0
		}
	}
	return "", 0
}

// eqnWord is a token that prints as it stands: a name or number, or a
// run of operators.
func eqnWord(t string) bool {
	if t == "" {
		return false
	}
	for _, r := range t {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
		case strings.ContainsRune(eqnOps, r):
		default:
			return false
		}
	}
	return true
}

// eqnTokens splits eqn source: braces stand alone, ~ and ^ are the
// spaces eqn lays out with (a token break, no printed space of their
// own beyond the words' own spacing), quoted strings keep together.
func eqnTokens(src string) []string {
	var toks []string
	var cur strings.Builder
	flush := func() {
		if cur.Len() > 0 {
			toks = append(toks, cur.String())
			cur.Reset()
		}
	}
	for i := 0; i < len(src); {
		c := src[i]
		switch c {
		case ' ', '\t', '\n', '~', '^':
			flush()
			i++
		case '{', '}':
			flush()
			toks = append(toks, string(c))
			i++
		case '"':
			flush()
			j := strings.IndexByte(src[i+1:], '"')
			if j < 0 {
				toks = append(toks, "\x00"+src[i+1:])
				i = len(src)
			} else {
				toks = append(toks, "\x00"+src[i+1:i+1+j])
				i += j + 2
			}
		default:
			cur.WriteByte(c)
			i++
		}
	}
	flush()
	return toks
}
