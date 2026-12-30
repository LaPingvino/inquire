package check

import (
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
)

func TestApplySettings(t *testing.T) {
	ps := []Problem{{Severity: Warning, Code: "unknown_property"}, {Severity: Warning, Code: "font_face"},
		{Severity: Info, Code: "font_stand_in"}}
	out, failed := Apply(ps, Settings{})
	if len(out) != 3 || failed {
		t.Errorf("no settings: %v %v", out, failed)
	}
	if _, failed = Apply(ps, Settings{Strict: true}); !failed {
		t.Error("strict: a warning does not fail")
	}
	if _, failed = Apply(ps[2:], Settings{Strict: true}); failed {
		t.Error("strict: an info fails")
	}
	out, failed = Apply(ps, Settings{Error: []string{"font_face"}, Ignore: []string{"unknown_property"}})
	if len(out) != 2 || out[0].Code != "font_face" || out[0].Severity != Error || !failed {
		t.Errorf("error and ignore: %v %v", out, failed)
	}
	if got := Raise([]Problem{{Severity: Info, Code: CodeFontStandIn}}, Settings{Profile: "print"}); got[0].Severity != Warning {
		t.Error("print: a stand-in is not a warning")
	}
}

func TestSettingProblems(t *testing.T) {
	ps := SettingProblems(Settings{Profile: "kpd", Ignore: []string{"font-face", "nonesuch"}})
	var msgs []string
	for _, p := range ps {
		msgs = append(msgs, p.Code+": "+p.Message)
	}
	all := strings.Join(msgs, "\n")
	for _, want := range []string{`unknown_check_code: ignore: "font-face" is no check code (docs/CHECKS.md lists them) (did you mean font_face?)`,
		`unknown_check_code: ignore: "nonesuch"`, `unknown_profile: profile "kpd" does not exist: fogra39, fogra47, ingram, kdp, layout, lulu, print, pt-academic, pt-editora`} {
		if !strings.Contains(all, want) {
			t.Errorf("no %q in\n%s", want, all)
		}
	}
	if got := SplitCodes(" a, b ,,c"); strings.Join(got, "|") != "a|b|c" {
		t.Errorf("SplitCodes: %q", got)
	}
}

// [check] travels with the document: layout.toml's, or the front
// matter's own table.
func TestSettingsOfBundle(t *testing.T) {
	for _, src := range []string{
		"+++\n[check]\nprofile = \"print\"\nstrict = true\nignore = [\"font_face\"]\nbleed = \"0.125in\"\n+++\nText.\n",
		"+++\n[layout.check]\nprofile = \"print\"\nstrict = true\nignore = [\"font_face\"]\nbleed = \"9pt\"\n+++\nText.\n",
	} {
		b, err := bundle.Parse(src)
		if err != nil {
			t.Fatal(err)
		}
		s := SettingsOf(b)
		if s.Profile != "print" || !s.Strict || len(s.Ignore) != 1 || s.Bleed.Pt() != 9 {
			t.Errorf("%q: %+v", src, s)
		}
		if _, ok := b.Data["check"]; ok {
			t.Error("[check] read as data too")
		}
	}
}

// A front matter's own [check] and its comments survive an edit and a
// save: the front matter is kept as written.
func TestFrontCheckSurvivesEdit(t *testing.T) {
	src := "+++\n# print it for KDP\n[check]\nprofile = \"kdp\" # their margins\n+++\nText.\n"
	b, err := bundle.Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	b.Content = strings.Replace(b.Content, "Text.", "Text, edited.", 1)
	out := b.Text()
	if !strings.Contains(out, "# print it for KDP\n[check]\nprofile = \"kdp\" # their margins\n") {
		t.Errorf("front matter not kept:\n%s", out)
	}
	back, err := bundle.Parse(out)
	if err != nil {
		t.Fatal(err)
	}
	if SettingsOf(back).Profile != "kdp" || !strings.Contains(back.Content, "edited") {
		t.Errorf("read back: %+v", SettingsOf(back))
	}
}

// Its layout.toml, when the bundle is a directory, keeps the table as
// written, comments too.
func TestFrontCheckInLayoutText(t *testing.T) {
	b, err := bundle.Parse("+++\n[styles.paragraph.Normal]\nsize = 11 # body\n\n# for KDP\n[check]\nprofile = \"kdp\"\n+++\nText.\n")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(b.LayoutTOML, "# for KDP\n[check]\nprofile = \"kdp\"") || !strings.Contains(b.StylesTOML, "# body") {
		t.Errorf("layers:\n%s\n--\n%s", b.StylesTOML, b.LayoutTOML)
	}
}
