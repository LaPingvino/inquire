package render

import (
	"bytes"
	"image/png"
	"os"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/canvas"

	"github.com/LaPingvino/inquire/bundle"
)

func texts(p canvas.DrawnPage) []canvas.Text {
	var out []canvas.Text
	for _, m := range p.Marks {
		if t, ok := m.(canvas.Text); ok {
			out = append(out, t)
		}
	}
	return out
}

func find(ts []canvas.Text, s string) *canvas.Text {
	for i := range ts {
		if strings.Contains(ts[i].Text, s) {
			return &ts[i]
		}
	}
	return nil
}

const styled = `+++
[meta]
title = "T"
[data]
client = "Acme"
[styles.paragraph.Lead]
based-on = "Body"
size = 15
color = "#aa0000"
align = "center"
+++
# Report for {{data.client}}

{.Lead}
Leading words.

Kept {++new++} and {--old--} text.{>>a note<<}
`

func TestStylesAndFields(t *testing.T) {
	b, err := bundle.Parse(styled)
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	res, err := PDF(b, &buf, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(buf.Bytes(), []byte("%PDF")) || len(res.Drawing.Pages) != 1 {
		t.Fatalf("not a one-page PDF")
	}
	ts := texts(res.Drawing.Pages[0])
	if find(ts, "Acme") == nil {
		t.Error("field not filled in")
	}
	lead := find(ts, "Leading")
	if lead == nil || lead.Size != 15 || lead.Color.R != 0xaa || lead.X < 150 {
		t.Errorf("Lead style not applied: %+v", lead)
	}
	if find(ts, "old") == nil || find(ts, "note") == nil {
		t.Error("tracked deletion or comment not shown")
	}
	res, err = PDF(b, &buf, Options{Final: true})
	if err != nil {
		t.Fatal(err)
	}
	ts = texts(res.Drawing.Pages[0])
	if find(ts, "old") != nil || find(ts, "note") != nil || find(ts, "new") == nil {
		t.Error("--final did not accept the changes")
	}
}

// layout.toml's master frames: two columns and a running foot with the
// page count.
func TestMasterFrames(t *testing.T) {
	b, err := bundle.Load("testdata/columns.dj")
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	res, err := PDF(b, &buf, Options{})
	if err != nil {
		t.Fatal(err)
	}
	ts := texts(res.Drawing.Pages[0])
	if f := find(ts, "Columns"); f == nil || f.Y < 550 {
		t.Error("running foot with {{page}}/{{pages}} missing")
	}
	p14 := find(ts, "14")
	if p14 == nil || p14.X < 200 {
		t.Errorf("text did not flow into the right column: %+v", p14)
	}
	var png1 bytes.Buffer
	if err := PNG(res, 1, 1, &png1); err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(&png1)
	if err != nil || img.Bounds().Dx() < 400 {
		t.Fatalf("png: %v %v", err, img.Bounds())
	}
	if err := PNG(res, 2, 1, &png1); err == nil {
		t.Error("page 2 of 1 rendered")
	}
	if os.Getenv("INQUIRE_KEEP") != "" {
		_ = os.WriteFile("columns.pdf", buf.Bytes(), 0o644)
	}
}
