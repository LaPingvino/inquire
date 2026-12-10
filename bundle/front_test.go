package bundle

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A front matter as people write it: comments, keys out of alphabetical
// order, parent tables left out, an array of tables, an inline table.
const written = `+++
# The program for the evening
[meta]
title = "Evening program"
lang = "pt-PT"
kind = "document"

[data]
place = "Garden room"  # where
date = "12 December"
team = { lead = "Ana", size = 3 }

[data.contact]
phone = "000"

# the quotes, indented
[styles.paragraph.Quote]
italic = true
indent-left = "1cm"
size = 10.5

[styles.paragraph.Lead]
size = 13
based-on = "Body"
background = "#fff3cd"

[styles.character.Term]
color = "#225588"

[layout.page]
paper = "a5"

[[layout.sequence]]
master = "Default"
+++
# Evening {#top}

At {{data.place}} on {{data.date}}.
`

func TestFrontMatterBundleRoundTrip(t *testing.T) {
	dir := t.TempDir()
	single := filepath.Join(dir, "p.dj")
	if err := os.WriteFile(single, []byte(written), 0o644); err != nil {
		t.Fatal(err)
	}
	b, err := Load(single)
	if err != nil {
		t.Fatal(err)
	}
	folder := filepath.Join(dir, "p")
	if err := b.SaveAs(folder, Folder); err != nil {
		t.Fatal(err)
	}
	st, _ := os.ReadFile(filepath.Join(folder, StylesFile))
	if !strings.HasPrefix(string(st), "# the quotes, indented\n[paragraph.Quote]\nitalic = true\nindent-left") {
		t.Errorf("styles.toml is not the front matter's text:\n%s", st)
	}
	data, _ := os.ReadFile(filepath.Join(folder, DataFile))
	if !strings.HasPrefix(string(data), "place = \"Garden room\"  # where\n") || !strings.Contains(string(data), "[meta]\ntitle") ||
		!strings.Contains(string(data), "[contact]\n") {
		t.Errorf("data.toml:\n%s", data)
	}
	back, err := Load(folder)
	if err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "back.dj")
	if err := back.SaveAs(out, Single); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(out)
	if string(got) != written {
		t.Fatalf(".dj → bundle → .dj changed the bytes:\n%s", got)
	}
	// one style edited in the bundle: only its table changes
	edited := strings.Replace(string(st), "size = 10.5", "size = 11", 1)
	if err := os.WriteFile(filepath.Join(folder, StylesFile), []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}
	back, _ = Load(folder)
	_ = back.SaveAs(out, Single)
	got, _ = os.ReadFile(out)
	if want := strings.Replace(written, "size = 10.5", "size = 11", 1); string(got) != want {
		t.Errorf("an edited style changed more than its table:\n%s", got)
	}
	// meta changed in the model: only [meta] is written again
	back, _ = Load(folder)
	back.Meta.Kind = "slides"
	_ = back.SaveAs(out, Single)
	got, _ = os.ReadFile(out)
	if !strings.Contains(string(got), `kind = "slides"`) || !strings.Contains(string(got), "[data]\nplace = \"Garden room\"  # where\n") ||
		!strings.Contains(string(got), "[styles.paragraph.Lead]\nsize = 13\nbased-on") {
		t.Errorf("meta changed:\n%s", got)
	}
	// the zip holds the model (content.inqs), not the TOML's spelling:
	// the same bundle comes back, its comments left to the text forms
	zipped := filepath.Join(dir, "p.inq")
	b, _ = Load(single)
	if err := b.SaveAs(zipped, Zip); err != nil {
		t.Fatal(err)
	}
	z, _ := Load(zipped)
	sameBundle(t, ".dj → .inq", b, z)
	_ = z.SaveAs(out, Single)
	back, _ = Load(out)
	sameBundle(t, ".dj → .inq → .dj", b, back)
}

// Front matter the text moves cannot follow is still read: its values
// encoded.
func TestFrontMatterFallback(t *testing.T) {
	odd := "+++\ntop = 1\n[meta]\ntitle = \"x\"\n[styles.paragraph.Lead]\nsize = 13\n+++\nText.\n"
	b, err := Parse(odd)
	if err != nil {
		t.Fatal(err)
	}
	if !b.Styles.Has("paragraph", "Lead") || b.Meta.Title != "x" || b.Text() != odd {
		t.Errorf("fallback: %+v %q", b.Meta, b.StylesTOML)
	}
	if !strings.Contains(b.StylesTOML, "[paragraph.Lead]") {
		t.Errorf("styles: %q", b.StylesTOML)
	}
}
