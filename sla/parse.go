package sla

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"hash"
	"io"
	"strconv"
	"strings"

	"github.com/LaPingvino/inquire/internal/office"
)

// Source is where a bundle keeps the .sla it was read from, for a
// faithful export (docs/DESIGN.md §7).
const Source = "passthrough/source.sla"

// doc is a Scribus document as read.
type doc struct {
	src     []byte
	root    *office.Node // DOCUMENT
	colors  map[string]color
	pstyles map[string]*office.Node
	porder  []string
	cstyles map[string]*office.Node
	corder  []string
	masters []*page
	pages   []*page
	objs    []*obj // in the file's order
	byID    map[int]*obj
	inline  map[int]*obj // FRAMEOBJECTs by InID
	notes   map[string]string
}

// page is a page or a master page.
type page struct {
	n                  *office.Node
	x, y, w, h         float64
	name, master       string
	top, right, bottom float64
	left               float64
	num                int
	isMaster           bool
}

// obj is an item: a frame, a picture, a shape, a table.
type obj struct {
	n              *office.Node
	kind           string // PAGEOBJECT, MASTEROBJECT, FRAMEOBJECT
	ptype          int
	x, y, w, h     float64 // on the canvas
	page           int
	id, next, back int
	inID           int
	name, master   string
	story          *office.Node
	attrs          map[string][2]string // ItemAttribute: name → value, parameter
	cols           int
	gap            float64
}

// The kinds of item (PTYPE).
const (
	ptImage   = 2
	ptText    = 4
	ptLine    = 5
	ptPolygon = 6
	ptGroup   = 12
	ptTable   = 16
)

func attr(n *office.Node, k string) string { return n.Get("", k) }

func fl(n *office.Node, k string) float64 {
	v, _ := strconv.ParseFloat(strings.TrimSpace(attr(n, k)), 64)
	return v
}

func in(n *office.Node, k string, def int) int {
	v, err := strconv.Atoi(strings.TrimSpace(attr(n, k)))
	if err != nil {
		return def
	}
	return v
}

// unzip is a gzipped file's content (Scribus saves .sla.gz); other data
// as it is.
func unzip(data []byte) ([]byte, error) {
	if len(data) < 2 || data[0] != 0x1f || data[1] != 0x8b {
		return data, nil
	}
	zr, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	return io.ReadAll(zr)
}

// ErrNotSLA is a file that is not a Scribus document.
var ErrNotSLA = errors.New("sla: not a Scribus document (no SCRIBUSUTF8NEW and DOCUMENT)")

func parse(data []byte) (*doc, error) {
	tree, err := office.Parse(data)
	if err != nil {
		return nil, err
	}
	top := tree.Root()
	if top == nil || !strings.HasPrefix(top.Name.Local, "SCRIBUS") {
		return nil, ErrNotSLA
	}
	root := top.Child("", "DOCUMENT")
	if root == nil {
		return nil, ErrNotSLA
	}
	d := &doc{src: data, root: root, colors: map[string]color{}, pstyles: map[string]*office.Node{},
		cstyles: map[string]*office.Node{}, byID: map[int]*obj{}, inline: map[int]*obj{}, notes: map[string]string{}}
	for _, k := range root.Elements() {
		switch k.Name.Local {
		case "COLOR":
			if c, ok := parseColor(func(a string) string { return attr(k, a) }); ok {
				d.colors[attr(k, "NAME")] = c
			}
		case "STYLE":
			name := attr(k, "NAME")
			if _, ok := d.pstyles[name]; !ok {
				d.porder = append(d.porder, name)
			}
			d.pstyles[name] = k
		case "CHARSTYLE":
			name := attr(k, "CNAME")
			if _, ok := d.cstyles[name]; !ok {
				d.corder = append(d.corder, name)
			}
			d.cstyles[name] = k
		case "MASTERPAGE", "PAGE":
			p := &page{n: k, x: fl(k, "PAGEXPOS"), y: fl(k, "PAGEYPOS"), w: fl(k, "PAGEWIDTH"), h: fl(k, "PAGEHEIGHT"),
				top: fl(k, "BORDERTOP"), right: fl(k, "BORDERRIGHT"), bottom: fl(k, "BORDERBOTTOM"), left: fl(k, "BORDERLEFT"),
				num: in(k, "NUM", 0), isMaster: k.Name.Local == "MASTERPAGE"}
			if p.isMaster {
				p.name = attr(k, "NAM")
				d.masters = append(d.masters, p)
			} else {
				p.master = attr(k, "MNAM")
				d.pages = append(d.pages, p)
			}
		case "PAGEOBJECT", "MASTEROBJECT", "FRAMEOBJECT":
			d.addObj(k)
		case "Notes":
			for _, n := range k.Children("", "Note") {
				d.notes[attr(n, "Master")] = attr(n, "Text")
			}
		}
	}
	return d, nil
}

func (d *doc) addObj(k *office.Node) {
	o := &obj{n: k, kind: k.Name.Local, ptype: in(k, "PTYPE", 0), x: fl(k, "XPOS"), y: fl(k, "YPOS"),
		w: fl(k, "WIDTH"), h: fl(k, "HEIGHT"), page: in(k, "OwnPage", 0), id: in(k, "ItemID", 0),
		next: in(k, "NEXTITEM", -1), back: in(k, "BACKITEM", -1), inID: in(k, "InID", -1),
		name: attr(k, "ANNAME"), master: attr(k, "OnMasterPage"), cols: in(k, "COLUMNS", 1), gap: fl(k, "COLGAP"),
		attrs: map[string][2]string{}}
	if attr(k, "isGroupControl") == "1" {
		o.ptype = ptGroup
	}
	o.story = k.Child("", "StoryText")
	if o.story == nil && o.ptype == ptText && o.back == -1 && k.Child("", "ITEXT") != nil {
		o.story = k // Scribus 1.4: the text right in the item
	}
	if pa := k.Child("", "PageItemAttributes"); pa != nil {
		for _, a := range pa.Children("", "ItemAttribute") {
			o.attrs[attr(a, "Name")] = [2]string{attr(a, "Value"), attr(a, "Parameter")}
		}
	}
	d.objs = append(d.objs, o)
	if o.id != 0 {
		if _, dup := d.byID[o.id]; !dup {
			d.byID[o.id] = o
		}
	}
	if o.kind == "FRAMEOBJECT" && o.inID >= 0 {
		d.inline[o.inID] = o
	}
	for _, g := range k.Children("", "PAGEOBJECT") { // a group's items
		d.addObj(g)
	}
	for _, g := range k.Children("", "ITEM") {
		d.addObj(g)
	}
}

// fingerprint is short hashes of the document's text (every story, in
// the file's order, and the document's title, author, date and
// language), of its colours and styles, and of its pages and items'
// places: what tells which parts of a file InQuire wrote Scribus has
// changed since ("t… s… l…").
func (d *doc) fingerprint() string {
	t, s, l := sha256.New(), sha256.New(), sha256.New()
	for _, k := range []string{"TITLE", "AUTHOR", "DOCDATE", "DOCLANGINFO"} {
		_, _ = io.WriteString(t, attr(d.root, k)+"\x00")
	}
	for _, o := range d.objs {
		if o.story == nil {
			continue
		}
		t.Write([]byte{0})
		storyBytes(t, o.story)
		if td := o.n.Child("", "TableData"); td != nil {
			for _, c := range td.Children("", "Cell") {
				t.Write([]byte{3})
				storyBytes(t, c.Child("", "StoryText"))
			}
		}
	}
	for _, k := range d.root.Elements() {
		switch k.Name.Local {
		case "COLOR", "STYLE", "CHARSTYLE":
			_, _ = io.WriteString(s, k.Name.Local+"\x00"+canonical(k)+"\x01")
		case "PAGE", "MASTERPAGE":
			_, _ = io.WriteString(l, k.Name.Local+"\x00"+canonical(k)+"\x01")
		}
	}
	for _, o := range d.objs {
		if o.kind == "FRAMEOBJECT" {
			continue
		}
		for _, a := range []string{"PTYPE", "XPOS", "YPOS", "WIDTH", "HEIGHT", "OwnPage", "NEXTITEM", "BACKITEM",
			"OnMasterPage", "ANNAME", "COLUMNS", "COLGAP", "PCOLOR", "PFILE", "ImageData"} {
			_, _ = io.WriteString(l, attr(o.n, a)+"\x00")
		}
	}
	sum := func(h hash.Hash) string { return hex.EncodeToString(h.Sum(nil))[:12] }
	return "t" + sum(t) + " s" + sum(s) + " l" + sum(l)
}

// fingerprintPart is one part of a fingerprint ("t", "s" or "l").
func fingerprintPart(f, part string) string {
	for _, w := range strings.Fields(f) {
		if strings.HasPrefix(w, part) {
			return w
		}
	}
	return ""
}

func storyBytes(w io.Writer, st *office.Node) {
	if st == nil {
		return
	}
	for _, k := range st.Elements() {
		switch k.Name.Local {
		case "ITEXT":
			_, _ = io.WriteString(w, attr(k, "CH")+attr(k, "Unicode"))
		case "DefaultStyle", "PageItemAttributes":
		default:
			_, _ = io.WriteString(w, "\x01"+k.Name.Local+attr(k, "name")+attr(k, "label"))
		}
	}
}

// pageOf is the page an item is on: by OwnPage, else by where it is.
func (d *doc) pageOf(o *obj) *page {
	list := d.pages
	if o.kind == "MASTEROBJECT" {
		for _, m := range d.masters {
			if m.name == o.master {
				return m
			}
		}
		list = d.masters
	}
	if o.page >= 0 && o.page < len(list) {
		return list[o.page]
	}
	for _, p := range list {
		if o.x >= p.x && o.x < p.x+p.w && o.y >= p.y && o.y < p.y+p.h {
			return p
		}
	}
	return nil
}
