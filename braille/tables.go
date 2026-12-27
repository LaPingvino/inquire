package braille

import (
	"fmt"
	"strings"
	"unicode"
)

// Table is one language's grade-1 braille assignments.
// Letters maps a lowercase rune to its dot string ("146").
// Digraphs maps a lowercase two/three-letter sequence written as one
// cell (German sch, Dutch ij) to its dot string; longest match wins.
// Indicators are dot strings: Caps (single capital), CapsWord (whole
// word capitals; "" = repeat Caps), Num (number sign), Letter (grade-1
// / letter sign after digits; "" = none), Emph (emphasis prefix).
type Table struct {
	Code        string // "cs", "en", "ja-tenji"
	Name        string
	Letters     map[rune]string
	Digraphs    map[string]string
	Caps        string
	CapsWord    string
	CapsWordEnd string // terminator after a caps word in one token
	EmphEnd     string
	Digits      map[rune]string // per-table digit cells (French BFU); nil = a-j
	Num         string
	Letter      string
	Emph        string
	// DecimalSep is the print decimal separator kept inside a number
	// without a fresh number sign ("," for most of Europe, "." for en).
	DecimalSep rune
}

// latin is the international base alphabet a–z.
func latin() map[rune]string {
	return map[rune]string{
		'a': "1", 'b': "12", 'c': "14", 'd': "145", 'e': "15", 'f': "124",
		'g': "1245", 'h': "125", 'i': "24", 'j': "245", 'k': "13", 'l': "123",
		'm': "134", 'n': "1345", 'o': "135", 'p': "1234", 'q': "12345",
		'r': "1235", 's': "234", 't': "2345", 'u': "136", 'v': "1236",
		'w': "2456", 'x': "1346", 'y': "13456", 'z': "1356",
		',': "2", ';': "23", ':': "25", '.': "256", '?': "26", '!': "235",
		'\'': "3", '-': "36", '(': "236", ')': "356", '/': "34",
		'"': "2356", '*': "35", '+': "235", '=': "2356", '%': "346",
		'&': "12346", '@': "345", '«': "2356", '»': "2356",
		'“': "2356", '”': "2356", '‘': "236", '’': "3", '–': "36", '—': "36",
		'…': "256", '[': "236", ']': "356",
	}
}

func with(base map[rune]string, extra map[rune]string) map[rune]string {
	out := map[rune]string{}
	for k, v := range base {
		out[k] = v
	}
	for k, v := range extra {
		out[k] = v
	}
	return out
}

// Tables are the starter set. Letter assignments follow the liblouis
// grade-1 tables (cs-translation.cti, nl-NL-g0.utb,
// eo-g1.ctb, de-chardefs6.cti, fr-bfu-comp6.utb, Es-Es-G0.utb /
// Spanish Braille, Portuguese Braille). They are data, generated-table
// shaped: a generator reading liblouis .ctb/.uti files can replace
// this file wholesale (see docs/BRAILLE.md). Indicators verified
// against liblouis master f1aacd8 (2026-12-27): cs caps 6, caps-word
// 56 (cs-translation.cti); nl caps 46, caps-word 45, ij written i+j
// since the 2017 standard (nl-NL-g0.utb, harness vector); de caps 46, caps-word 45
// (de-g0-core.uti); fr caps 46, caps-word 46-46 (fr-bfu-comp6.utb);
// eo/es/pt caps 46, caps-word 46-46; en caps 6, caps-word 6-6;
// numsign 3456 everywhere.
var Tables = map[string]*Table{
	"en": {
		Code: "en", Name: "English (UEB grade 1)", Letters: latin(),
		Caps: "6", CapsWord: "6-6", CapsWordEnd: "6-3", Num: "3456", Letter: "56", Emph: "46-2", EmphEnd: "46-3",
		DecimalSep: '.',
	},
	"nl": {
		Code: "nl", Name: "Nederlands (zes punts, 2017)",
		Letters: with(latin(), map[rune]string{
			'à': "12356", 'á': "12356", 'â': "16", 'ä': "345", 'ç': "12346",
			'è': "2346", 'é': "123456", 'ê': "126", 'ë': "1246", 'í': "34",
			'î': "146", 'ï': "12456", 'ñ': "12456", 'ò': "346", 'ó': "346",
			'ô': "1456", 'ö': "246", 'ù': "23456", 'ú': "23456", 'û': "156",
			'ü': "1256", 'ß': "2346",
		}),
		Caps: "46", CapsWord: "45", CapsWordEnd: "6", Num: "3456", Letter: "6", Emph: "456", EmphEnd: "6",
		DecimalSep: ',',
	},
	"cs": {
		Code: "cs", Name: "Čeština (6bodové)",
		Letters: with(latin(), map[rune]string{
			// Czech reassigns v/w/ř: v=1236, w=12356, ř=2456.
			'v': "1236", 'w': "12356",
			'á': "16", 'č': "146", 'ď': "1456", 'é': "345", 'ě': "126",
			'í': "34", 'ľ': "123456", 'ň': "1246", 'ó': "246", 'ř': "2456",
			'š': "156", 'ť': "1256", 'ú': "346", 'ů': "23456", 'ý': "12346",
			'ž': "2346", '.': "3", '\'': "4", '/': "12456",
		}),
		Caps: "6", CapsWord: "56", CapsWordEnd: "5", Num: "3456", Letter: "5", Emph: "456",
		DecimalSep: ',',
	},
	"eo": {
		Code: "eo", Name: "Esperanto",
		Letters: with(latin(), map[rune]string{
			'ĉ': "146", 'ĝ': "12456", 'ĥ': "1256", 'ĵ': "2456", 'ŝ': "2346",
			'ŭ': "346", 'w': "23456", 'ä': "345", 'ö': "246", 'ü': "12356",
		}),
		Caps: "46", CapsWord: "46-46", CapsWordEnd: "46-3", Num: "3456", Letter: "", Emph: "456",
		DecimalSep: ',',
	},
	"de": {
		Code: "de", Name: "Deutsch (Basisschrift; Vollschrift digraphs with grade 1)",
		Letters: with(latin(), map[rune]string{
			'ä': "345", 'ö': "246", 'ü': "1256", 'ß': "2346", '.': "3",
		}),
		Caps: "46", CapsWord: "45", CapsWordEnd: "6", Num: "3456", Letter: "6", Emph: "456", EmphEnd: "6-3",
		DecimalSep: ',',
	},
	"fr": {
		Code: "fr", Name: "Français (braille français uniformisé, intégral)",
		Letters: with(latin(), map[rune]string{
			'à': "12356", 'â': "16", 'ç': "12346", 'é': "123456", 'è': "2346",
			'ê': "126", 'ë': "1246", 'î': "146", 'ï': "12456", 'ô': "1456",
			'œ': "246", 'ù': "23456", 'û': "156", 'ü': "1256",
			'æ': "345",
		}),
		Caps: "46", CapsWord: "46-46", CapsWordEnd: "6-3", Num: "6", Letter: "", Emph: "456", EmphEnd: "6-3",
		Digits: map[rune]string{'1': "16", '2': "126", '3': "146", '4': "1456", '5': "156",
			'6': "1246", '7': "12456", '8': "1256", '9': "246", '0': "3456"},
		DecimalSep: ',',
	},
	"es": {
		Code: "es", Name: "Español (grado 1)",
		Letters: with(latin(), map[rune]string{
			'á': "12356", 'é': "2346", 'í': "34", 'ó': "346", 'ú': "23456",
			'ñ': "12456", 'ü': "1256", '.': "3", '¿': "26", '¡': "235",
		}),
		Caps: "46", CapsWord: "46-46", Num: "3456", Letter: "5", Emph: "35", EmphEnd: "35",
		DecimalSep: ',',
	},
	"pt": {
		Code: "pt", Name: "Português (grau 1)",
		Letters: with(latin(), map[rune]string{
			'á': "12356", 'à': "1246", 'â': "16", 'ã': "345", 'ç': "12346",
			'é': "123456", 'ê': "126", 'í': "34", 'ó': "346", 'ô': "1456",
			'õ': "246", 'ú': "23456", 'ù': "23456", 'è': "2346", 'ì': "34",
			'ò': "346", '.': "3",
		}),
		Caps: "46", CapsWord: "46-46", CapsWordEnd: "5", Num: "3456", Letter: "5", Emph: "35", EmphEnd: "35",
		DecimalSep: ',',
	},
}

// germanDigraphs are the Vollschrift one-cell letter groups, used
// when grade 1 is asked for German (grade 0 = Basisschrift letters).
var germanDigraphs = map[string]string{
	"sch": "156", "ch": "1456", "au": "16", "eu": "126", "ei": "146",
	"äu": "34", "ie": "346", "st": "23456",
}

// Lookup returns the table for a language/grade pair. Grade 2
// (contracted) is refused loudly rather than silently approximated:
// contractions are exactly where a hand table would lie.
func Lookup(lang string, grade int) (*Table, error) {
	lang = strings.ToLower(strings.TrimSpace(lang))
	if lang == "ja" || lang == "ja-tenji" || lang == "tenji" {
		if grade > 1 {
			return nil, fmt.Errorf("Japanese tenji has no grade %d", grade)
		}
		return TenjiTable, nil
	}
	t, ok := Tables[lang]
	if !ok {
		return nil, fmt.Errorf("no braille table for %q yet (have en nl cs eo de fr es pt ja-tenji; "+
			"more come from liblouis tables, see docs/BRAILLE.md)", lang)
	}
	if grade > 1 {
		return nil, fmt.Errorf("%s grade %d (contracted) is not built yet: "+
			"it needs the liblouis table engine, not a hand table", t.Name, grade)
	}
	if lang == "de" && grade == 1 {
		cp := *t
		cp.Digraphs = germanDigraphs
		return &cp, nil
	}
	return t, nil
}

// Translator turns print text into cells in one table, collecting
// warnings for characters the table cannot say (never silent loss).
type Translator struct {
	Table    *Table
	Warnings []string
	seen     map[rune]bool
}

func NewTranslator(t *Table) *Translator {
	return &Translator{Table: t, seen: map[rune]bool{}}
}

func (tr *Translator) warn(r rune) {
	if !tr.seen[r] {
		tr.seen[r] = true
		tr.Warnings = append(tr.Warnings,
			fmt.Sprintf("character %q (U+%04X) has no %s braille cell; written as dots 26", r, r, tr.Table.Code))
	}
}

func dotsCells(s string) Cells {
	if s == "" {
		return nil
	}
	var out Cells
	for _, part := range strings.Split(s, "-") {
		out = append(out, ParseDots(part))
	}
	return out
}

var digitCells = map[rune]string{
	'1': "1", '2': "12", '3': "14", '4': "145", '5': "15",
	'6': "124", '7': "1245", '8': "125", '9': "24", '0': "245",
}

// Translate converts one run of text (a paragraph's worth). Words are
// kept whole for capital-word and number handling; spaces become
// blank cells. Proper capital and number signs are used throughout —
// no dot-7/8 computer-braille hacks.
func (tr *Translator) Translate(text string) Cells {
	if tr.Table.Code == "ja-tenji" {
		return tr.translateTenji(text)
	}
	var out Cells
	words := splitKeepSpaces(text)
	for _, w := range words {
		if strings.TrimSpace(w) == "" {
			for range w {
				out = append(out, 0)
			}
			continue
		}
		out = append(out, tr.word(w)...)
	}
	return out
}

func splitKeepSpaces(s string) []string {
	var out []string
	start := 0
	inSpace := false
	for i, r := range s {
		sp := r == ' ' || r == '\t' || r == '\n'
		if i == 0 {
			inSpace = sp
			continue
		}
		if sp != inSpace {
			out = append(out, s[start:i])
			start, inSpace = i, sp
		}
	}
	if start < len(s) {
		out = append(out, s[start:])
	}
	return out
}

func (tr *Translator) word(w string) Cells {
	runes := []rune(w)
	// Whole-word capitals: at least two letters, all uppercase.
	letters, upper := 0, 0
	for _, r := range runes {
		if unicode.IsLetter(r) {
			letters++
			if unicode.IsUpper(r) {
				upper++
			}
		}
	}
	capsWord := letters >= 2 && upper == letters
	var out Cells
	if capsWord {
		cw := tr.Table.CapsWord
		if cw == "" {
			cw = tr.Table.Caps + "-" + tr.Table.Caps
		}
		out = append(out, dotsCells(cw)...)
	}
	inNumber := false
	for i := 0; i < len(runes); i++ {
		r := runes[i]
		if unicode.IsDigit(r) {
			if !inNumber {
				out = append(out, dotsCells(tr.Table.Num)...)
				inNumber = true
			}
			out = append(out, ParseDots(tr.digitCell(r)))
			continue
		}
		if inNumber && (r == tr.Table.DecimalSep || r == '.' || r == ',') &&
			i+1 < len(runes) && unicode.IsDigit(runes[i+1]) {
			// Decimal/thousands separator inside the number: the
			// number sign carries the whole number.
			if d, ok := tr.Table.Letters[r]; ok {
				out = append(out, ParseDots(d))
			}
			continue
		}
		wasNumber := inNumber
		inNumber = false
		// Digraphs (longest first), case-insensitively.
		if tr.Table.Digraphs != nil {
			matched := false
			for _, n := range []int{3, 2} {
				if i+n <= len(runes) {
					seq := strings.ToLower(string(runes[i : i+n]))
					if d, ok := tr.Table.Digraphs[seq]; ok {
						if !capsWord && unicode.IsUpper(runes[i]) {
							out = append(out, dotsCells(tr.Table.Caps)...)
						}
						out = append(out, ParseDots(d))
						i += n - 1
						matched = true
						break
					}
				}
			}
			if matched {
				continue
			}
		}
		lower := unicode.ToLower(r)
		d, ok := tr.Table.Letters[lower]
		if !ok {
			if unicode.IsSpace(r) {
				out = append(out, 0)
				continue
			}
			tr.warn(r)
			out = append(out, ParseDots("26"))
			continue
		}
		if wasNumber && unicode.IsLetter(r) && tr.Table.Letter != "" &&
			lower >= 'a' && lower <= 'j' && !unicode.IsUpper(r) {
			// A letter straight after digits needs the letter sign,
			// or a–j would read as more digits.
			out = append(out, dotsCells(tr.Table.Letter)...)
		}
		if !capsWord && unicode.IsUpper(r) {
			out = append(out, dotsCells(tr.Table.Caps)...)
		}
		out = append(out, dotsCells(d)...)
	}
	return out
}

func (tr *Translator) digitCell(r rune) string {
	if tr.Table.Digits != nil {
		return tr.Table.Digits[r]
	}
	return digitCells[r]
}

// Number renders an integer as braille: number sign + digit cells.
// Used for page numbers and TOC entries, so they read as numbers,
// not as letters.
func (tr *Translator) Number(n int) Cells {
	out := dotsCells(tr.Table.Num)
	for _, r := range fmt.Sprint(n) {
		out = append(out, ParseDots(tr.digitCell(r)))
	}
	return out
}

// Roman renders a small roman numeral as braille letters (preliminary
// page numbers), lower case, no capital sign.
func (tr *Translator) Roman(n int) Cells {
	vals := []struct {
		v int
		s string
	}{{10, "x"}, {9, "ix"}, {5, "v"}, {4, "iv"}, {1, "i"}}
	s := ""
	for _, p := range vals {
		for n >= p.v {
			s += p.s
			n -= p.v
		}
	}
	return tr.Translate(s)
}
