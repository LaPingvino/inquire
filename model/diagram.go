package model

import "strings"

// A diagram block (Kind Diagram) is a diagram or map InqWire lays out
// when the document is laid out (docs/DIAGRAMS.md). It is written in
// one of two forms, and keeps its form:
//
//   - inline, a fenced block in a diagram language, attributes on the
//     fence line: ``` dot {#deps caption="…"}: Lang the language
//     (DiagramLangs), Text the source;
//   - from a file in the bundle, an empty div: ::: diagram
//     {spec="maps/mts.toml"} :::: Attr spec= the file, Lang "" (the
//     language is the file's), Children what the div holds (drawn under
//     the diagram, its caption's body).
//
// Its other attributes say how it is set: caption, width and height,
// fit, size, give and min-type (DiagramAttrs).

// The languages an inline diagram is written in: InqWire's own (the map
// language, TOML) and Graphviz DOT.
const (
	DiagramInqWire = "inqwire"
	DiagramDOT     = "dot"
)

// DiagramLangs are the languages of an inline diagram block.
var DiagramLangs = []string{DiagramInqWire, DiagramDOT}

// DiagramClass is the div name of a diagram from a file.
const DiagramClass = "diagram"

// ListingClass on a fenced block in a diagram language keeps it a code
// block: DOT shown as text, not drawn (``` dot {.listing}).
const ListingClass = "listing"

// DiagramAttrs are the attributes a diagram block reads, besides id and
// a style: spec, caption, width, height, fit, size, give, min-type,
// margin, reflow and reduce.
var DiagramAttrs = []string{"spec", "caption", "width", "height", "fit", "size", "give", "min-type", "margin", "reflow", "reduce"}

// IsDiagramLang reports whether lang is a language of inline diagrams.
func IsDiagramLang(lang string) bool {
	for _, l := range DiagramLangs {
		if strings.EqualFold(lang, l) {
			return true
		}
	}
	return false
}

// LiftDiagram makes b a diagram block if it is one written as a code
// block (Lang a diagram language, not a listing) or a div (named
// diagram, with a spec); it reports whether it did. A reader calls it
// on each code block and div it reads (and again on a diagram block
// given more attributes: one marked a listing becomes a code block).
func LiftDiagram(b *Block) bool {
	switch b.Kind {
	case Diagram: // lifted before a listing class came from the line above it
		if b.Attr.HasClass(ListingClass) && !b.DiagramFromFile() {
			b.Kind = Code
		}
		return false
	case Code:
		if !IsDiagramLang(b.Lang) || b.Attr.HasClass(ListingClass) {
			return false
		}
		b.Kind, b.Lang = Diagram, strings.ToLower(b.Lang)
		return true
	case Div:
		if b.Attr.Style() != DiagramClass || b.Attr.Get("spec") == "" {
			return false
		}
		b.Kind = Diagram
		b.Attr.Classes = b.Attr.Unstyled()
		return true
	}
	return false
}

// DiagramSpec is a diagram block's file (its spec= attribute), "" for
// an inline one.
func (b *Block) DiagramSpec() string {
	if b.Kind != Diagram || b.Text != "" {
		return ""
	}
	return b.Attr.Get("spec")
}

// DiagramFromFile reports whether a diagram block is written as a div
// naming a file (else as a fenced block).
func (b *Block) DiagramFromFile() bool { return b.DiagramSpec() != "" }
