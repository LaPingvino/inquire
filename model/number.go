package model

import (
	"strconv"
	"strings"
)

// Numbering styles of an ordered list (Block.Number).
const (
	Decimal    = ""
	LowerAlpha = "a"
	UpperAlpha = "A"
	LowerRoman = "i"
	UpperRoman = "I"
)

// NumberLabel is n written in a list's numbering ("" decimal, "a", "A",
// "i", "I"): 3 is "c" or "iii". Letters go on as a spreadsheet's columns
// do (z, aa, ab…); a number roman numerals can't write (0, from 4000) is
// written in digits.
func NumberLabel(number string, n int) string {
	switch number {
	case LowerAlpha, UpperAlpha:
		if n < 1 {
			return strconv.Itoa(n)
		}
		var b []byte
		for k := n; k > 0; k = (k - 1) / 26 {
			b = append([]byte{byte('a' + (k-1)%26)}, b...)
		}
		if number == UpperAlpha {
			return strings.ToUpper(string(b))
		}
		return string(b)
	case LowerRoman, UpperRoman:
		if n < 1 || n >= 4000 {
			return strconv.Itoa(n)
		}
		r := roman(n)
		if number == LowerRoman {
			return strings.ToLower(r)
		}
		return r
	}
	return strconv.Itoa(n)
}

var romanSteps = []struct {
	v int
	s string
}{{1000, "M"}, {900, "CM"}, {500, "D"}, {400, "CD"}, {100, "C"}, {90, "XC"}, {50, "L"}, {40, "XL"},
	{10, "X"}, {9, "IX"}, {5, "V"}, {4, "IV"}, {1, "I"}}

func roman(n int) string {
	var b strings.Builder
	for _, st := range romanSteps {
		for n >= st.v {
			b.WriteString(st.s)
			n -= st.v
		}
	}
	return b.String()
}

// ParseNumberLabel is the number a label stands for in a numbering
// (NumberLabel's inverse; ok false if it isn't one).
func ParseNumberLabel(number, s string) (int, bool) {
	if s == "" {
		return 0, false
	}
	switch number {
	case LowerAlpha, UpperAlpha:
		n := 0
		for _, r := range strings.ToLower(s) {
			if r < 'a' || r > 'z' {
				return 0, false
			}
			n = n*26 + int(r-'a') + 1
		}
		return n, true
	case LowerRoman, UpperRoman:
		vals := map[rune]int{'i': 1, 'v': 5, 'x': 10, 'l': 50, 'c': 100, 'd': 500, 'm': 1000}
		rs := []rune(strings.ToLower(s))
		n := 0
		for i, r := range rs {
			v, ok := vals[r]
			if !ok {
				return 0, false
			}
			if i+1 < len(rs) && vals[rs[i+1]] > v {
				n -= v
			} else {
				n += v
			}
		}
		return n, n > 0
	}
	n, err := strconv.Atoi(s)
	return n, err == nil
}

// ListMark is an ordered list's mark for item number n: its label with
// its marker ("3.", "c)", "(iii)").
func ListMark(l *Block, n int) string {
	label := NumberLabel(l.Number, n)
	switch l.Marker {
	case ")":
		return label + ")"
	case "()":
		return "(" + label + ")"
	}
	return label + "."
}
