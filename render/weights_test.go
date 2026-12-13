package render

import (
	"bytes"
	"strings"
	"testing"

	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/goregular"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/typeset"
)

// findings 091 §8: a family's faces are found by weight (the weight
// property, or the name's style words: "Lato Light"); a face that is not
// the one asked, a stand-in, a family not there are each said.
func TestFontWeights(t *testing.T) {
	var asked []string
	was := Face
	defer func() { Face = was }()
	Face = func(name string, weight int, italic bool) (typeset.FaceFound, bool) {
		asked = append(asked, name+"@"+itoa(weight)+map[bool]string{true: "i"}[italic])
		switch {
		case strings.HasPrefix(name, "Lato"): // Regular, Light and Bold only, no italics
			w := 400
			switch {
			case weight <= 350:
				w = 300
			case weight >= 600:
				w = 700
			}
			data := goregular.TTF
			if w == 700 {
				data = gobold.TTF
			}
			return typeset.FaceFound{Data: data, Family: "Lato", Sub: map[int]string{300: "Light", 400: "Regular", 700: "Bold"}[w],
				Weight: w}, true
		case name == "Arial":
			return typeset.FaceFound{Data: goregular.TTF, Family: "Liberation Sans", Sub: "Regular", Weight: 400, StandIn: true}, true
		case name == "Broken Serif": // on the computer, but its file cannot be read
			return typeset.FaceFound{Problem: "its Type 1 font broken.pfb cannot be read: no CharStrings"}, false
		}
		return typeset.FaceFound{}, false
	}
	b, err := bundle.Parse(`+++
[styles.paragraph.Plain]
font = "Lato"
[styles.paragraph.Light]
font = "Lato Light"
[styles.paragraph.Thin]
font = "Lato"
weight = "thin"
[styles.paragraph.Arial]
font = "Arial"
[styles.paragraph.Missing]
font = "Nonesuch Sans"
[styles.paragraph.Broken]
font = "Broken Serif"
+++
{.Plain}
Plain with _italic_.

{.Light}
Light.

{.Thin}
Thin.

{.Arial}
Arial.

{.Missing}
Missing.

{.Broken}
Broken.
`)
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	res, err := PDF(b, &buf, Options{})
	if err != nil {
		t.Fatal(err)
	}
	all := strings.Join(asked, " ")
	for _, want := range []string{"Lato@400", "Lato@700", "Lato Light@300", "Lato@100"} {
		if !strings.Contains(" "+all+" ", " "+want+" ") {
			t.Errorf("not asked %s: %s", want, all)
		}
	}
	var got []string
	for _, w := range res.Warnings {
		got = append(got, w.Code+": "+w.Message)
	}
	warned := strings.Join(got, "\n")
	for _, want := range []string{
		"font_face: Lato at weight 400 italic is not on this computer: prints in Lato Regular (weight 400)",
		"font_face: Lato at weight 100 is not on this computer: prints in Lato Light (weight 300)",
		`font_stand_in: font "Arial" is not on this computer: it prints in Liberation Sans`,
		`font_substituted: font "Nonesuch Sans" is not on this computer`,
		`font_substituted: font "Broken Serif" is on this computer but cannot be printed (its Type 1 font broken.pfb ` +
			`cannot be read: no CharStrings)`,
	} {
		if !strings.Contains(warned, want) {
			t.Errorf("no %q in\n%s", want, warned)
		}
	}
	if strings.Contains(warned, "Lato Light at") || strings.Contains(warned, "weight 700 is not") {
		t.Errorf("warned of a face that is the one asked:\n%s", warned)
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	s := ""
	for ; n > 0; n /= 10 {
		s = string(rune('0'+n%10)) + s
	}
	return s
}
