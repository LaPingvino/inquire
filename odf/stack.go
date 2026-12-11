package odf

import (
	"html"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/LaPingvino/inquire/internal/office"
)

// Stacking (docs/DESIGN.md §5.2, z): a word processor keeps one stack
// of the drawing objects in a document (frames, shapes, pictures; those
// of its headers and footers too), and an ODT's draw:z-index is each
// object's place in it. LibreOffice 24.2 was seen to stack a page frame
// wrongly when the indices InQuire wrote were its frames' z as such,
// gaps and ties among them, with a rounded frame (a shape, which
// LibreOffice sorts after its import, where text frames take their
// place as they come) late in the document: the white reserve of a
// masthead came out over the frames on it. So a fresh document leaves
// the importer nothing to sort: its frames are written with a
// placeholder for their index (zAttr), and once the document is put
// together each gets its rank in InQuire's own order (z, the document's
// order breaking ties, as InQuire's layout stacks them) as its index,
// unique and dense from 0, the page frames written in that order too
// (body); what is not a frame of InQuire's (a picture in a line, the
// box in a rounded frame that holds its text) stands above them all in
// the document's order, where it is. An index that is not the frame's z
// is kept beside its rank in a custom property, and reading back gives
// the z again while the frame is still at that rank.

// zToken stands for a draw:z-index until the document's ranks are known:
// the frame's z, or zInline for an object that is no frame of InQuire's.
const (
	zToken  = "@@z:"
	zInline = "in"
)

var zTokenRE = regexp.MustCompile(`draw:z-index="` + zToken + `(-?\d+|` + zInline + `)@@"`)

// zAttr is a drawing object's draw:z-index, placeholder for its rank:
// z is a frame's, nil an object that is no frame of InQuire's.
func zAttr(z *int) string {
	v := zInline
	if z != nil {
		v = strconv.Itoa(*z)
	}
	return ` draw:z-index="` + zToken + v + `@@"`
}

// ZProp is the custom property keeping a frame's z where its index is
// its rank: "z rank".
func ZProp(name string) string { return office.PropPrefix + "z:" + name }

// stackRanks gives every drawing object in parts, in their order, its
// rank as its draw:z-index (above), and the custom properties keeping
// the z of those whose rank it is not.
func stackRanks(parts ...*string) []office.Prop {
	type obj struct {
		part, at int
		inline   bool
		z        int
		name     string
	}
	var objs []obj
	for i, p := range parts {
		for _, m := range zTokenRE.FindAllStringSubmatchIndex(*p, -1) {
			o := obj{part: i, at: m[0]}
			v := (*p)[m[2]:m[3]]
			if v == zInline {
				o.inline = true
			} else {
				o.z, _ = strconv.Atoi(v)
				o.name = startTagName(*p, m[0])
			}
			objs = append(objs, o)
		}
	}
	order := make([]int, len(objs))
	for i := range order {
		order[i] = i
	}
	slices.SortStableFunc(order, func(a, b int) int {
		oa, ob := objs[a], objs[b]
		switch {
		case oa.inline != ob.inline:
			if oa.inline {
				return 1
			}
			return -1
		case oa.inline:
			return 0
		}
		return oa.z - ob.z
	})
	rank := make([]int, len(objs))
	var props []office.Prop
	for r, i := range order {
		rank[i] = r
		if o := objs[i]; !o.inline && o.name != "" && o.z != r {
			props = append(props, office.Prop{Name: ZProp(o.name), Value: strconv.Itoa(o.z) + " " + strconv.Itoa(r)})
		}
	}
	n := 0
	for i, p := range parts {
		*p = zTokenRE.ReplaceAllStringFunc(*p, func(string) string {
			for objs[n].part != i {
				n++
			}
			x := `draw:z-index="` + strconv.Itoa(rank[n]) + `"`
			n++
			return x
		})
	}
	slices.SortFunc(props, func(a, b office.Prop) int { return strings.Compare(a.Name, b.Name) })
	return props
}

// plainZ writes each placeholder as the index InQuire wrote before
// ranks (into a document it patches, whose objects keep theirs): a
// frame's z (zIndex), 0 for another object.
func plainZ(s string) string {
	return zTokenRE.ReplaceAllStringFunc(s, func(m string) string {
		v := zTokenRE.FindStringSubmatch(m)[1]
		z, _ := strconv.Atoi(v) // zInline: 0
		return `draw:z-index="` + strconv.Itoa(zIndex(z)) + `"`
	})
}

// startTagName is the draw:name of the start tag s has around at.
func startTagName(s string, at int) string {
	lt := strings.LastIndexByte(s[:at], '<')
	if lt < 0 {
		return ""
	}
	tag := s[lt:at]
	const key = ` draw:name="`
	i := strings.Index(tag, key)
	if i < 0 {
		return ""
	}
	v := tag[i+len(key):]
	if j := strings.IndexByte(v, '"'); j >= 0 {
		return html.UnescapeString(v[:j])
	}
	return ""
}

// zOf is a frame's z as InQuire wrote it, from its draw:z-index and the
// custom property keeping it (stackRanks), the index as such when the
// property is not there or the frame is no longer at its rank (moved in
// a word processor).
func zOf(props map[string]string, name, index string) (int, bool) {
	f := strings.Fields(props[ZProp(name)])
	if len(f) != 2 || f[1] != index {
		return 0, false
	}
	z, err := strconv.Atoi(f[0])
	return z, err == nil
}
