// SPDX-License-Identifier: MIT

// Package metaview gives a writer the bundle it writes with the
// metafile pictures (WMF, EMF, SVM) its format cannot show drawn as
// PNGs.
package metaview

import (
	"path"
	"strconv"
	"strings"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/metafile"
	"github.com/LaPingvino/inquire/model"
	"github.com/LaPingvino/inquire/units"
)

// Any is every kind: for a format that shows no metafile.
func Any(metafile.Kind) bool { return true }

// View is b with the pictures that are metafiles of a kind the format
// cannot show (cannot) put in as their PNG drawings: each such asset
// drawn once (metafile.StandIn, for the widest the document shows it),
// the PNG an asset beside it (its name + ".png") that the pictures name
// instead, with the metafile's own width when they give none; the
// metafile itself left out. A metafile that draws nothing here (EMF+
// only, damaged) stays as it is. b itself when nothing changes; else a
// copy (b is not changed).
func View(b *bundle.Bundle, cannot func(metafile.Kind) bool) *bundle.Bundle {
	if b == nil || b.Doc == nil {
		return b
	}
	pics := map[string]*metafile.Picture{} // the assets to draw
	widest := map[string]float64{}
	skip := map[string]bool{}
	model.WalkInlines(b.Doc.Blocks, func(in *model.Inline) {
		if in.Kind != model.Image || skip[in.URL] {
			return
		}
		p, ok := pics[in.URL]
		if !ok {
			data := b.Files[in.URL]
			if k := metafile.KindOf(data); k == "" || !cannot(k) {
				skip[in.URL] = true
				return
			}
			if p = metafile.Drawable(data); p == nil {
				skip[in.URL] = true
				return
			}
			pics[in.URL] = p
		}
		widest[in.URL] = max(widest[in.URL], width(in, p))
	})
	if len(pics) == 0 {
		return b
	}
	nb := *b
	nb.Files = make(map[string][]byte, len(b.Files)+len(pics))
	for k, v := range b.Files {
		nb.Files[k] = v
	}
	drawn := map[string]string{}
	for u, p := range pics {
		data, err := p.StandIn(widest[u])
		if err != nil {
			continue
		}
		name := u + ".png"
		for n := 2; nb.Files[name] != nil; n++ {
			name = strings.TrimSuffix(u, path.Ext(u)) + "-" + strconv.Itoa(n) + ".png"
		}
		nb.Files[name] = data
		delete(nb.Files, u)
		drawn[u] = name
	}
	if len(drawn) == 0 {
		return b
	}
	nb.Doc = &model.Doc{Blocks: model.CloneBlocks(b.Doc.Blocks)}
	model.WalkInlines(nb.Doc.Blocks, func(in *model.Inline) {
		name, ok := drawn[in.URL]
		if in.Kind != model.Image || !ok {
			return
		}
		if in.Attr.Get("width") == "" {
			in.Attr.Set("width", cm(pics[in.URL].W))
		}
		in.URL = name
	})
	return &nb
}

// width is the width a picture is shown at, in points: its width
// attribute, else the metafile's own.
func width(in *model.Inline, p *metafile.Picture) float64 {
	if pt, err := units.ParseLength(in.Attr.Get("width")); err == nil && pt > 0 {
		return pt
	}
	return p.W
}

// cm is a length in points as centimetres, as the readers write widths.
func cm(pt float64) string {
	return strconv.FormatFloat(float64(int(pt/72*2.54*100+0.5))/100, 'f', -1, 64) + "cm"
}
