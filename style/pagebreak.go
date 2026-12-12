package style

import (
	"fmt"
	"strconv"
	"strings"
)

// PageBreak is page-break-before: true (on a new page), false, or the
// side of the spread the block starts on, "recto" (a right-hand page)
// or "verso" (a left-hand page), a blank page put in when the next page
// is on the other side.
type PageBreak string

// The page breaks.
const (
	BreakAuto  PageBreak = "auto"  // false: no break of its own
	BreakPage  PageBreak = "page"  // true
	BreakRecto PageBreak = "recto" // on a right-hand (odd) page
	BreakVerso PageBreak = "verso" // on a left-hand (even) page
)

// ParseBreak reads a page break as written: true, false, "page",
// "recto" ("right", "odd"), "verso" ("left", "even").
func ParseBreak(s string) (PageBreak, bool) {
	if b, err := strconv.ParseBool(s); err == nil {
		if b {
			return BreakPage, true
		}
		return BreakAuto, true
	}
	switch strings.ToLower(s) {
	case "page":
		return BreakPage, true
	case "auto", "none":
		return BreakAuto, true
	case "recto", "right", "odd":
		return BreakRecto, true
	case "verso", "left", "even":
		return BreakVerso, true
	}
	return "", false
}

// BreakOf is the page break a flag says.
func BreakOf(on bool) *PageBreak {
	b := BreakAuto
	if on {
		b = BreakPage
	}
	return &b
}

// On reports whether there is a break (nil: none said).
func (b *PageBreak) On() bool { return b != nil && *b != BreakAuto && *b != "" }

// Side is the side a break starts on ("recto", "verso"; "" for a plain
// page break or none).
func (b *PageBreak) Side() PageBreak {
	if b != nil && (*b == BreakRecto || *b == BreakVerso) {
		return *b
	}
	return ""
}

// String is the break as an attribute writes it: true, false, recto, verso.
func (b PageBreak) String() string {
	switch b {
	case BreakPage:
		return "true"
	case BreakAuto, "":
		return "false"
	}
	return string(b)
}

// UnmarshalTOML reads true, false or a side.
func (b *PageBreak) UnmarshalTOML(v any) error {
	switch x := v.(type) {
	case bool:
		*b = *BreakOf(x)
		return nil
	case string:
		if p, ok := ParseBreak(x); ok {
			*b = p
			return nil
		}
	}
	return fmt.Errorf("page-break-before: %v is not true, false, \"recto\" or \"verso\"", v)
}

// MarshalTOML writes true and false as booleans, a side as a string.
func (b PageBreak) MarshalTOML() ([]byte, error) {
	if b == BreakPage || b == BreakAuto || b == "" {
		return []byte(b.String()), nil
	}
	return []byte(strconv.Quote(string(b))), nil
}
