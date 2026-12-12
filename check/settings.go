package check

import (
	"fmt"
	"slices"
	"strings"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/layout"
)

// Profiles are the heavier checks a document or the command can switch
// on by name, and what each finds (docs/CHECKS.md).
var Profiles = map[string]string{
	"layout": "how the pages broke: a heading or a table's header row alone at a page's foot, a heading or caption apart " +
		"from its table, widows and orphans that could not be kept off, sparse pages",
	"print": "layout's, pictures under 300 dpi at their placed size, any font substitution, ink outside the safe margin " +
		"or stopping short in the bleed, frames past the trim",
	"kdp": "print's, KDP's margins (0.25in, 0.375in with bleed) as the safe margin, and its least gutter for the " +
		"page count",
}

// Settings are how check checks: layout.toml's [check], with the
// command's flags over it.
type Settings = layout.Check

// SettingsOf are a bundle's [check] settings (none: the zero ones).
func SettingsOf(b *bundle.Bundle) Settings {
	if b != nil && b.Layout != nil && b.Layout.Check != nil {
		return *b.Layout.Check
	}
	return Settings{}
}

// SplitCodes splits a comma-separated list of codes ("a, b").
func SplitCodes(s string) []string {
	var out []string
	for _, c := range strings.Split(s, ",") {
		if c = strings.TrimSpace(c); c != "" {
			out = append(out, c)
		}
	}
	return out
}

// SettingProblems are what is wrong with the settings themselves: a code
// check does not have, a profile that does not exist.
func SettingProblems(s Settings) []Problem {
	var ps []Problem
	for _, list := range []struct {
		name  string
		codes []string
	}{{"error", s.Error}, {"ignore", s.Ignore}} {
		for _, c := range list.codes {
			if _, ok := Codes[c]; !ok {
				ps = append(ps, Problem{Severity: Warning, Code: CodeUnknownCheckCode,
					Message: fmt.Sprintf("%s: %q is no check code (docs/CHECKS.md lists them)%s", list.name, c, nearCode(c))})
			}
		}
	}
	if s.Profile != "" {
		if _, ok := Profiles[s.Profile]; !ok {
			var names []string
			for n := range Profiles {
				names = append(names, n)
			}
			slices.Sort(names)
			ps = append(ps, Problem{Severity: Warning, Code: CodeUnknownProfile,
				Message: fmt.Sprintf("profile %q does not exist: %s", s.Profile, strings.Join(names, ", "))})
		}
	}
	if s.DPI < 0 || s.Bleed < 0 || s.Safe < 0 {
		ps = append(ps, Problem{Severity: Warning, Code: CodeCheckSetting, Message: "[check] dpi, bleed and safe cannot be negative"})
	}
	return ps
}

// nearCode is " (did you mean x?)" for a code like c, else "".
func nearCode(c string) string {
	norm := strings.NewReplacer("-", "_", " ", "_").Replace(strings.ToLower(c))
	if _, ok := Codes[norm]; ok {
		return fmt.Sprintf(" (did you mean %s?)", norm)
	}
	for k := range Codes {
		if strings.Contains(k, norm) || strings.Contains(norm, k) {
			return fmt.Sprintf(" (did you mean %s?)", k)
		}
	}
	return ""
}

// Apply gives the problems the settings' severities: an ignored code
// left out, an --error one raised to an error. Failed is whether check
// fails: an error, or under Strict a warning.
func Apply(ps []Problem, s Settings) (out []Problem, failed bool) {
	for _, p := range ps {
		if slices.Contains(s.Ignore, p.Code) {
			continue
		}
		if slices.Contains(s.Error, p.Code) {
			p.Severity = Error
		}
		failed = failed || p.Severity == Error || s.Strict && p.Severity == Warning
		out = append(out, p)
	}
	return out, failed
}

// PrintProfile reports whether the settings name a print profile.
func PrintProfile(s Settings) bool { return s.Profile == "print" || s.Profile == "kdp" }

// Raise gives the problems the profile's severities: under a print
// profile any font substitution is a warning (a stand-in too).
func Raise(ps []Problem, s Settings) []Problem {
	if !PrintProfile(s) {
		return ps
	}
	for i := range ps {
		if ps[i].Code == CodeFontStandIn {
			ps[i].Severity = Warning
		}
	}
	return ps
}
