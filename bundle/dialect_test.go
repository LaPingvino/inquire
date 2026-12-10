package bundle

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/model"
)

const yamlMD = `---
title: Pilot
author:
  - Ana
  - Ben
date: 2026-12-10
audience: the team
styles:
  paragraph:
    Lead:
      size: 13
      italic: true
---

# Pilot

{.Lead}
For {{data.audience}}, *briefly*.
`

// A .md's YAML front matter gives meta, data and styles, and is
// written back as it was.
func TestMarkdownYAMLFront(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "p.md")
	if err := os.WriteFile(p, []byte(yamlMD), 0o644); err != nil {
		t.Fatal(err)
	}
	b, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	if b.Dialect != Markdown || b.Meta.Title != "Pilot" || b.Meta.Author != "Ana, Ben" || b.Meta.Date != "2026-12-10" {
		t.Errorf("meta %+v", b.Meta)
	}
	if v, _ := b.Field("data.audience"); v != "the team" {
		t.Errorf("data %v", b.Data)
	}
	if !b.Styles.Own["paragraph"]["Lead"] {
		t.Errorf("styles %q", b.StylesTOML)
	}
	if b.Doc.Blocks[1].Attr.Style() != "Lead" || b.Doc.Blocks[1].Inlines[3].Children[0].Text != "briefly" {
		t.Errorf("blocks: %s", b.Content)
	}
	b.Content = strings.Replace(b.Content, "briefly", "in short", 1)
	b.Reparse()
	if err := b.Save(); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(p)
	if want := strings.Replace(yamlMD, "briefly", "in short", 1); string(got) != want {
		t.Errorf("saved:\n%s", got)
	}
	// as a .dj: the same blocks, the front matter TOML
	if err := b.SaveAs(filepath.Join(dir, "p.dj"), Single); err != nil {
		t.Fatal(err)
	}
	dj, err := Load(filepath.Join(dir, "p.dj"))
	if err != nil {
		t.Fatal(err)
	}
	if dj.Meta != b.Meta || !strings.Contains(dj.Content, "For {{data.audience}}, _in short_.") || !dj.Styles.Own["paragraph"]["Lead"] {
		t.Errorf("dj %+v:\n%s", dj.Meta, dj.Text())
	}
	if v, _ := dj.Field("data.audience"); v != "the team" {
		t.Errorf("dj data %v", dj.Data)
	}
}

// A folder may hold content.md instead of content.dj; it stays so.
func TestFolderContentMD(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, ContentFileMD), []byte("# A\n\nSome *emph*.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	b, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if b.Dialect != Markdown || b.Doc.Blocks[1].Inlines[1].Kind != model.Emph {
		t.Fatalf("%v %+v", b.Dialect, b.Doc.Blocks[1].Inlines)
	}
	b.Content += "\nMore.\n"
	b.Reparse()
	if err := b.Save(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, ContentFile)); err == nil {
		t.Error("content.dj written")
	}
	got, _ := os.ReadFile(filepath.Join(dir, ContentFileMD))
	if string(got) != "# A\n\nSome *emph*.\n\nMore.\n" {
		t.Errorf("content.md: %q", got)
	}
}
