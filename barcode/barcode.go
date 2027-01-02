// SPDX-License-Identifier: MIT OR GPL-3.0-or-later

// Package barcode encodes a barcode field ({{barcode:5901234123457}},
// {{barcode:code128:HELLO}}) as the bars it prints: EAN-13, UPC-A and
// EAN-8 by their digits (13, 12 or 8 of them, the check digit
// verified; named explicitly — {{barcode:ean13:590123412345}} — the
// check digit may be left for it to compute), and Code 128 (subset B,
// printable ASCII) for anything else or when named. The bars are
// given as modules (true: ink) with their quiet zones, and as an SVG
// a picture can carry; the value itself is the label, printed under
// the bars by whoever places them (a picture's caption, alt text).
package barcode

import (
	"fmt"
	"strings"
)

// Code is an encoded barcode: its kind ("ean13", "upca", "ean8",
// "code128"), the value it encodes (the label), its modules left to
// right with quiet zones (true: a bar), and Guard, which modules are
// guard bars (drawn longer, EAN and UPC only; nil: none).
type Code struct {
	Kind    string
	Value   string
	Modules []bool
	Guard   []bool
}

// Parse reads a field's text as a barcode: ok false when it is no
// barcode field at all, err when it is one that cannot be encoded
// (a wrong check digit, a character Code 128 B has not got).
func Parse(field string) (code Code, ok bool, err error) {
	rest, is := strings.CutPrefix(field, "barcode:")
	if !is {
		return Code{}, false, nil
	}
	kind, value := "", strings.TrimSpace(rest)
	if k, v, cut := strings.Cut(value, ":"); cut {
		switch strings.ToLower(k) {
		case "ean13", "ean-13":
			kind, value = "ean13", v
		case "upca", "upc-a", "upc":
			kind, value = "upca", v
		case "ean8", "ean-8":
			kind, value = "ean8", v
		case "code128", "code-128":
			kind, value = "code128", v
		default:
			return Code{}, true, fmt.Errorf("barcode kind %q is not ean13, upca, ean8 or code128", k)
		}
	}
	value = strings.TrimSpace(value)
	if kind == "" {
		switch {
		case digits(value) && len(value) == 13:
			kind = "ean13"
		case digits(value) && len(value) == 12:
			kind = "upca"
		case digits(value) && len(value) == 8:
			kind = "ean8"
		case digits(value):
			return Code{}, true, fmt.Errorf("%d digits is no EAN-13 (13), UPC-A (12) or EAN-8 (8); "+
				"name the kind ({{barcode:code128:%s}}) for Code 128", len(value), value)
		default:
			kind = "code128"
		}
	}
	switch kind {
	case "ean13":
		return ean(value, 13)
	case "upca":
		return ean(value, 12)
	case "ean8":
		return ean(value, 8)
	default:
		return code128(value)
	}
}

func digits(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// checkDigit is the EAN/UPC check digit of the digits before it
// (weights 3 and 1 alternating from the right).
func checkDigit(s string) int {
	sum := 0
	for i := 0; i < len(s); i++ {
		d := int(s[len(s)-1-i] - '0')
		if i%2 == 0 {
			sum += 3 * d
		} else {
			sum += d
		}
	}
	return (10 - sum%10) % 10
}

// The digit patterns: L (left, odd parity), G (left, even), R (right).
var (
	patL = []string{"0001101", "0011001", "0010011", "0111101", "0100011",
		"0110001", "0101111", "0111011", "0110111", "0001011"}
	patG = []string{"0100111", "0110011", "0011011", "0100001", "0011101",
		"0111001", "0000101", "0010001", "0001001", "0010111"}
	// parity is an EAN-13 first digit's left-hand pattern choice
	parity = []string{"LLLLLL", "LLGLGG", "LLGGLG", "LLGGGL", "LGLLGG",
		"LGGLLG", "LGGGLL", "LGLGLG", "LGLGGL", "LGGLGL"}
)

func patR(d int) string {
	b := []byte(patL[d])
	for i, c := range b {
		if c == '0' {
			b[i] = '1'
		} else {
			b[i] = '0'
		}
	}
	return string(b)
}

// ean encodes an EAN-13 (n 13), UPC-A (12) or EAN-8 (8): value with
// its check digit, or one digit short of it, which is computed.
func ean(value string, n int) (Code, bool, error) {
	kind := map[int]string{13: "ean13", 12: "upca", 8: "ean8"}[n]
	if !digits(value) || len(value) != n && len(value) != n-1 {
		return Code{}, true, fmt.Errorf("%s takes %d digits (or %d, its check digit computed), not %q",
			strings.ToUpper(kind), n, n-1, value)
	}
	if len(value) == n-1 {
		value += string(rune('0' + checkDigit(value)))
	} else if want := checkDigit(value[:n-1]); int(value[n-1]-'0') != want {
		return Code{}, true, fmt.Errorf("%s %s: its check digit is %d, not %c",
			strings.ToUpper(kind), value, want, value[n-1])
	}
	var bars, guard strings.Builder
	quiet := 10
	bars.WriteString(strings.Repeat("0", quiet))
	guard.WriteString(strings.Repeat("0", quiet))
	put := func(s string, g bool) {
		bars.WriteString(s)
		if g {
			guard.WriteString(strings.Repeat("1", len(s)))
		} else {
			guard.WriteString(strings.Repeat("0", len(s)))
		}
	}
	d := func(i int) int { return int(value[i] - '0') }
	half := n / 2
	put("101", true)
	switch n {
	case 13:
		for i := 1; i <= 6; i++ {
			if parity[d(0)][i-1] == 'L' {
				put(patL[d(i)], false)
			} else {
				put(patG[d(i)], false)
			}
		}
	default:
		for i := 0; i < half; i++ {
			put(patL[d(i)], false)
		}
	}
	put("01010", true)
	for i := n - half; i < n; i++ {
		put(patR(d(i)), false)
	}
	put("101", true)
	bars.WriteString(strings.Repeat("0", quiet))
	guard.WriteString(strings.Repeat("0", quiet))
	return Code{Kind: kind, Value: value, Modules: bits(bars.String()), Guard: bits(guard.String())}, true, nil
}

func bits(s string) []bool {
	out := make([]bool, len(s))
	for i, c := range s {
		out[i] = c == '1'
	}
	return out
}

// widths128 are Code 128's bar/space widths by value (0–106; the
// stop pattern, 106, has a seventh width, its final bar).
var widths128 = strings.Fields(`212222 222122 222221 121223 121322 131222 122213 122312 132212 221213
221312 231212 112232 122132 122231 113222 123122 123221 223211 221132
221231 213212 223112 312131 311222 321122 321221 312212 322112 322211
212123 212321 232121 111323 131123 131321 112313 132113 132311 211313
231113 231311 112133 112331 132131 113123 113321 133121 313121 211331
231131 213113 213311 213131 311123 311321 331121 312113 312311 332111
314111 221411 431111 111224 111422 121124 121421 141122 141221 112214
112412 122114 122411 142112 142211 241211 221114 413111 241112 134111
111242 121142 121241 114212 124112 124211 411212 421112 421211 212141
214121 412121 111143 111341 131141 114113 114311 411113 411311 113141
114131 311141 411131 211412 211214 211232 2331112`)

// code128 encodes value in Code 128 subset B (printable ASCII): the
// start code, the characters, the checksum, the stop pattern, quiet
// zones of ten modules.
func code128(value string) (Code, bool, error) {
	if value == "" {
		return Code{}, true, fmt.Errorf("code128 takes a value to encode")
	}
	vals := []int{104} // start B
	sum := 104
	for i, r := range value {
		if r < 32 || r > 126 {
			return Code{}, true, fmt.Errorf("code128 cannot encode %q (subset B is printable ASCII)", r)
		}
		v := int(r) - 32
		vals = append(vals, v)
		sum += (i + 1) * v
	}
	vals = append(vals, sum%103, 106)
	modules := make([]bool, 10)
	for _, v := range vals {
		bar := true
		for _, w := range widths128[v] {
			for k := 0; k < int(w-'0'); k++ {
				modules = append(modules, bar)
			}
			bar = !bar
		}
	}
	modules = append(modules, make([]bool, 10)...)
	return Code{Kind: "code128", Value: value, Modules: modules}, true, nil
}

// SVG is the barcode as an SVG picture: black bars on white, a module
// one unit wide and the bars 50 units tall (guard bars 55), the
// value as its title. Width and height attributes are left to the
// placer (the viewBox carries the proportions).
func (c Code) SVG() string {
	w := len(c.Modules)
	var b strings.Builder
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %d 55" role="img" aria-label="Barcode %s">`,
		w, escAttr(c.Value))
	fmt.Fprintf(&b, `<title>Barcode %s</title><rect width="%d" height="55" fill="#ffffff"/>`, escText(c.Value), w)
	for i := 0; i < w; {
		if !c.Modules[i] {
			i++
			continue
		}
		j, h := i, 50
		for j < w && c.Modules[j] {
			if c.Guard != nil && c.Guard[j] {
				h = 55
			}
			j++
		}
		fmt.Fprintf(&b, `<rect x="%d" width="%d" height="%d" fill="#000000"/>`, i, j-i, h)
		i = j
	}
	b.WriteString(`</svg>`)
	return b.String()
}

func escText(s string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;").Replace(s)
}

func escAttr(s string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;").Replace(s)
}
