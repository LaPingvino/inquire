package braille

import (
	"strings"
	"testing"
)

func translate(t *testing.T, lang string, grade int, s string) string {
	t.Helper()
	tab, err := Lookup(lang, grade)
	if err != nil {
		t.Fatal(err)
	}
	tr := NewTranslator(tab)
	cells := tr.Translate(s)
	if len(tr.Warnings) > 0 {
		t.Fatalf("warnings translating %q: %v", s, tr.Warnings)
	}
	return cells.String()
}

func TestNABCC(t *testing.T) {
	if len(nabcc) != 64 {
		t.Fatalf("nabcc length %d, want 64", len(nabcc))
	}
	for dots, want := range map[string]byte{
		"6": ',', "3456": '#', "256": '4', "2": '1', "1": 'A',
		"36": '-', "23": '2', "25": '3', "26": '5', "235": '6', "3": '\'',
	} {
		if got := ParseDots(dots).ASCII(); got != want {
			t.Errorf("cell %s = %q, want %q", dots, got, want)
		}
	}
}

// The Czech pangram with capitals and digits: the exact sentence
// Olga's BRF test used. Removing a háček assignment, the capital
// sign, or the number sign must fail this test.
func TestCzech(t *testing.T) {
	tab0, _ := Lookup("cs", 1)
	cells := NewTranslator(tab0).Translate("Příliš žluťoučký kůň úpěl ďábelské ódy 123")
	var dots []string
	for _, c := range cells {
		dots = append(dots, c.DotsString())
	}
	want := "6 1234 2456 34 123 24 156 0 2346 123 136 1256 135 136 146 13 12346 0 13 23456 1246 0 346 1234 126 123 0 1456 16 12 15 123 234 13 345 0 246 145 13456 0 3456 1 12 14"
	if got := strings.Join(dots, " "); got != want {
		t.Errorf("cs pangram dots:\n got %s\nwant %s", got, want)
	}
	// BRF bytes: capital sign is ',', number sign is '#'.
	tab, _ := Lookup("cs", 1)
	ascii := NewTranslator(tab).Translate("Praha 10").ASCII()
	if !strings.HasPrefix(ascii, ",P") || !strings.Contains(ascii, "#AJ") {
		t.Errorf("cs BRF bytes %q, want ,P… #AJ", ascii)
	}
}

func TestCapitalsAndNumbers(t *testing.T) {
	// English: capital sign dot 6, caps word 6-6, number sign.
	if got, want := translate(t, "en", 1, "Hello WORLD 42"),
		"⠠⠓⠑⠇⠇⠕⠀⠠⠠⠺⠕⠗⠇⠙⠀⠼⠙⠃"; got != want {
		t.Errorf("en caps/numbers: got %q want %q", got, want)
	}
	// Dutch: capital sign dots 46; ij is i+j since the 2017 standard
	// (liblouis nl harness: "ij" -> dots 24-245).
	if got, want := translate(t, "nl", 1, "IJsland"), "⠨⠊⠨⠚⠎⠇⠁⠝⠙"; got != want {
		t.Errorf("nl IJ: got %q want %q", got, want)
	}
	// Esperanto ĉ ĝ ĥ ĵ ŝ ŭ, capital sign dots 46.
	if got, want := translate(t, "eo", 1, "ĈĜĤĴŜŬ"), "⠨⠨⠩⠻⠳⠺⠮⠬"; got != want {
		// whole-word capitals: 46-46 then the letters
		t.Errorf("eo caps word: got %q want %q", got, want)
	}
	if got, want := translate(t, "eo", 1, "ĉĝĥĵŝŭ"), "⠩⠻⠳⠺⠮⠬"; got != want {
		t.Errorf("eo letters: got %q want %q", got, want)
	}
	// German grade 1 digraphs vs grade 0 letters.
	if got, want := translate(t, "de", 1, "Schule"), "⠨⠱⠥⠇⠑"; got != want {
		t.Errorf("de g1 sch: got %q want %q", got, want)
	}
	if got := translate(t, "de", 0, "Schule"); got == "⠨⠱⠥⠇⠑" {
		t.Errorf("de g0 must not use the sch cell, got %q", got)
	}
}

func TestLiblouisCorrections(t *testing.T) {
	// French BFU: capital 46, number sign dot 6, digits are a-i plus
	// dot 6, zero is 3456 (fr-bfu-comp6 harness).
	if got, want := translate(t, "fr", 1, "A 10"), "⠨⠁⠀⠠⠡⠼"; got != want {
		t.Errorf("fr caps/numbers: got %q want %q", got, want)
	}
	// Portuguese á/à not swapped, í = 34, ú = 23456 (pt-pt-g1.utb).
	if got, want := translate(t, "pt", 1, "áàíú"), "⠷⠫⠌⠾"; got != want {
		t.Errorf("pt letters: got %q want %q", got, want)
	}
	// Czech caps word is dot 56, not 6-6 (cs-translation.cti).
	if got, want := translate(t, "cs", 1, "BRF"), "⠰⠃⠗⠋"; got != want {
		t.Errorf("cs caps word: got %q want %q", got, want)
	}
	// German st is 23456 in Vollschrift (de-g1-core.cti).
	if got, want := translate(t, "de", 1, "Stadt"), "⠨⠾⠁⠙⠞"; got != want {
		t.Errorf("de st: got %q want %q", got, want)
	}
	// Tenji よ is 345, not the number sign 3456.
	if got, want := translate(t, "ja-tenji", 1, "よ"), "⠜"; got != want {
		t.Errorf("tenji yo: got %q want %q", got, want)
	}
}

func TestGrade2Refused(t *testing.T) {
	if _, err := Lookup("en", 2); err == nil {
		t.Error("en grade 2 must be refused, not approximated")
	}
	if _, err := Lookup("xx", 1); err == nil {
		t.Error("unknown language must be refused")
	}
}

func TestTenji(t *testing.T) {
	// かんじ is kana; きゃ is yoon; が dakuten; ずっと sokuon; とうきょう
	// long vowels written out in kana.
	tab1, _ := Lookup("ja-tenji", 1)
	cells1 := NewTranslator(tab1).Translate("かんじ きゃ が ずっと とうきょう")
	var dots1 []string
	for _, c := range cells1 {
		dots1 = append(dots1, c.DotsString())
	}
	want1 := "16 356 5 1256 0 4 16 0 5 16 0 5 1456 2 2345 0 2345 14 4 246 14"
	if got := strings.Join(dots1, " "); got != want1 {
		t.Errorf("tenji dots:\n got %s\nwant %s", got, want1)
	}
	// Katakana folds to the same cells.
	if a, b := translate(t, "ja-tenji", 1, "カタカナ"), translate(t, "ja-tenji", 1, "かたかな"); a != b {
		t.Errorf("katakana %q != hiragana %q", a, b)
	}
	// Kanji warn instead of vanishing.
	tab, _ := Lookup("ja-tenji", 1)
	tr := NewTranslator(tab)
	_ = tr.Translate("漢字")
	if len(tr.Warnings) != 2 {
		t.Errorf("kanji warnings = %v, want 2", tr.Warnings)
	}
}

func TestUnknownCharWarns(t *testing.T) {
	tab, _ := Lookup("en", 1)
	tr := NewTranslator(tab)
	cells := tr.Translate("a☃b")
	if len(tr.Warnings) != 1 || len(cells) != 3 {
		t.Errorf("unknown char: cells %q warnings %v", cells.String(), tr.Warnings)
	}
}
