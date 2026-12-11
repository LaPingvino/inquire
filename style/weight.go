package style

import (
	"fmt"
	"strconv"
	"strings"
)

// Weight is a font weight, 100–900 (400 regular, 700 bold), written in
// styles.toml as a number or a name ("light", "semibold").
type Weight int

// weightNames are the weights' names, as CSS and font files call them.
var weightNames = map[string]Weight{
	"thin": 100, "hairline": 100, "extralight": 200, "ultralight": 200, "light": 300, "regular": 400, "normal": 400,
	"book": 400, "medium": 500, "semibold": 600, "demibold": 600, "bold": 700, "extrabold": 800, "ultrabold": 800,
	"heavy": 800, "black": 900,
}

// ParseWeight reads a weight: a number from 1 to 1000, or a name.
func ParseWeight(s string) (Weight, error) {
	s = strings.ToLower(strings.TrimSpace(s))
	if n, err := strconv.Atoi(s); err == nil {
		if n < 1 || n > 1000 {
			return 0, fmt.Errorf("weight %d: from 1 to 1000 (400 regular, 700 bold)", n)
		}
		return Weight(n), nil
	}
	if w, ok := weightNames[strings.NewReplacer("-", "", " ", "", "_", "").Replace(s)]; ok {
		return w, nil
	}
	return 0, fmt.Errorf("weight %q: a number (100–900) or thin, extra-light, light, regular, medium, semibold, bold, "+
		"extra-bold, black", s)
}

// UnmarshalTOML reads a number or a name.
func (w *Weight) UnmarshalTOML(v any) error {
	switch x := v.(type) {
	case int64:
		got, err := ParseWeight(strconv.FormatInt(x, 10))
		*w = got
		return err
	case float64:
		got, err := ParseWeight(strconv.Itoa(int(x)))
		*w = got
		return err
	case string:
		got, err := ParseWeight(x)
		*w = got
		return err
	}
	return fmt.Errorf("weight: %v is no number or name", v)
}

// MarshalTOML writes the number.
func (w Weight) MarshalTOML() ([]byte, error) { return []byte(strconv.Itoa(int(w))), nil }

// Name is the weight's usual name ("light"), "" for one between them.
func (w Weight) Name() string {
	return map[Weight]string{100: "thin", 200: "extra-light", 300: "light", 400: "regular", 500: "medium",
		600: "semibold", 700: "bold", 800: "extra-bold", 900: "black"}[w]
}

// FaceName is the name office suites give the family's face of the
// weight ("Lato Light", "Inter SemiBold"): Windows names a family's
// weights other than regular and bold as families of their own.
func (w Weight) FaceName(family string) string {
	n := map[Weight]string{100: "Thin", 200: "ExtraLight", 300: "Light", 500: "Medium", 600: "SemiBold",
		800: "ExtraBold", 900: "Black"}[w]
	if n == "" {
		return family
	}
	return family + " " + n
}
