package office

import (
	"bytes"
	"math"
	"strconv"
	"strings"

	"github.com/BurntSushi/toml"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/units"
)

// SetData puts the field values an import read into the bundle:
// data.x into data.toml, title, author and date into meta when the
// package's metadata had none; data.toml gets [meta] too.
func SetData(b *bundle.Bundle, values map[string]string) {
	data := map[string]any{}
	for name, v := range values {
		switch name {
		case "title", "author", "date":
			m := map[string]*string{"title": &b.Meta.Title, "author": &b.Meta.Author, "date": &b.Meta.Date}[name]
			if *m == "" {
				*m = v
			}
			continue
		}
		key, ok := strings.CutPrefix(name, "data.")
		if !ok {
			continue
		}
		cur := data
		parts := strings.Split(key, ".")
		for _, p := range parts[:len(parts)-1] {
			next, ok := cur[p].(map[string]any)
			if !ok {
				next = map[string]any{}
				cur[p] = next
			}
			cur = next
		}
		cur[parts[len(parts)-1]] = v
	}
	b.Data = data
	all := map[string]any{}
	for k, v := range data {
		all[k] = v
	}
	meta := map[string]any{} // every field the import found (empty ones left out)
	var mb bytes.Buffer
	if err := toml.NewEncoder(&mb).Encode(b.Meta); err == nil {
		_, _ = toml.Decode(mb.String(), &meta)
	}
	if len(meta) > 0 {
		all["meta"] = meta
	}
	b.DataTOML = ""
	if len(all) > 0 {
		var buf bytes.Buffer
		enc := toml.NewEncoder(&buf)
		enc.Indent = ""
		_ = enc.Encode(all)
		b.DataTOML = buf.String()
	}
}

// Pt is a length in points as styles.toml writes it ("12.5pt").
func Pt(f float64) string { return strconv.FormatFloat(math.Round(f*100)/100, 'f', -1, 64) + "pt" }

// PaperName is a page size by name when it is a known paper, else W×H.
func PaperName(w, h float64) string {
	for _, n := range []string{"a4", "letter", "a5"} {
		pw, ph, _ := units.Paper(n)
		if math.Abs(pw-w) < 2 && math.Abs(ph-h) < 2 {
			return n
		}
		if math.Abs(pw-h) < 2 && math.Abs(ph-w) < 2 {
			return n + " landscape"
		}
	}
	return Pt(w) + "×" + Pt(h)
}

// Margins is four margins as styles.toml writes them (one value when
// they are the same).
func Margins(top, right, bottom, left float64) string {
	box := []string{units.Readable(top), units.Readable(right), units.Readable(bottom), units.Readable(left)}
	if box[0] == box[1] && box[1] == box[2] && box[2] == box[3] {
		return box[0]
	}
	return strings.Join(box, " ")
}
