package check

import (
	"errors"
	"strings"

	iwcheck "github.com/LaPingvino/inqwire/check"

	"github.com/LaPingvino/inquire/diagram"
)

// Codes. What InqWire finds keeps InqWire's code behind "diagram."
// (DiagramPrefix: diagram.label_overlap, diagram.fit), its
// severity its own; InQuire's own codes for a diagram block start
// "diagram_".
const (
	// CodeDiagramUnreadable: the spec does not read (bad TOML, DOT that
	// does not parse, an attribute that does not read); nothing is drawn.
	CodeDiagramUnreadable = "diagram_unreadable"
	// CodeDiagramStyle: a diagram's style sheet cannot be used (a name
	// InqWire does not ship, a sheet that does not read); the diagram is
	// drawn without it. A sheet file the bundle lacks is missing_asset.
	CodeDiagramStyle = "diagram_style"
	// CodeDiagramFit is InqWire's fit note, which InQuire says for every
	// diagram (success included), with the frame's changes.
	CodeDiagramFit = DiagramPrefix + iwcheck.CodeFit
)

// HouseSheetProblems are what check says of the document's house
// diagram sheet (meta's diagram-style), once for every diagram drawn
// in it: diagram_style when it cannot be used (a file the bundle lacks
// is missing_asset, said by Run).
func HouseSheetProblems(name string, files map[string][]byte) []Problem {
	sh := diagram.ResolveSheet(name, diagram.SheetDoc, files)
	if sh.Err == nil || errors.Is(sh.Err, diagram.ErrNoFile) {
		return nil
	}
	return []Problem{{Severity: Error, Code: CodeDiagramStyle, Address: "meta diagram-style",
		Message: "style " + sh.Name + ": every diagram it would style is drawn without it: " + diagram.SheetMessage(sh.Err)}}
}

// DiagramProblems are what check says of a drawn diagram at address addr:
// InqWire's problems and failed assertions under their codes (each
// with what it is about), and the fit note, always: size class,
// scale, type size as printed, what gave way, every name left out, how
// the frame was settled and how the document placed it. A drawing
// shrunk to its room after InqWire fitted it is judged again as printed
// by InqWire (Result.ShrinkTo), so its floor is InqWire's fit_floor. A spec missing from the bundle is said by
// check.Run (missing_asset), not here.
func DiagramProblems(d *diagram.Drawn, addr string) []Problem {
	if d == nil {
		return nil
	}
	if d.Err != nil {
		if errors.Is(d.Err, diagram.ErrNoFile) {
			return nil
		}
		return []Problem{{Severity: Error, Code: CodeDiagramUnreadable, Address: addr,
			Message: "not drawn: " + strings.Join(strings.Fields(d.Err.Error()), " ")}}
	}
	var ps []Problem
	var missing *diagram.NoFileError
	switch sh := d.Sheet; {
	case sh.Err == nil, sh.From == diagram.SheetDoc: // (the house sheet's is said once, by Run)
	case errors.As(sh.Err, &missing):
		if !sh.Listed { // (else Run says it, with the bundle's files)
			ps = append(ps, Problem{Severity: Error, Code: "missing_asset", Address: addr,
				Message: "diagram style sheet " + missing.Name + " is not in the bundle"})
		}
	default:
		ps = append(ps, Problem{Severity: Error, Code: CodeDiagramStyle, Address: addr,
			Message: "style " + sh.Name + " (" + sh.From + "), drawn without it: " + diagram.SheetMessage(sh.Err)})
	}
	fitSaid := false
	for _, p := range d.Result.Problems {
		msg := p.Message
		if p.Subject != "" {
			msg = p.Subject + ": " + msg
		}
		if p.Code == iwcheck.CodeFit {
			msg, fitSaid = d.FitNote(), true
		}
		ps = append(ps, Problem{Severity: p.Severity, Code: DiagramPrefix + p.Code, Address: addr, Message: msg})
	}
	if !fitSaid {
		ps = append(ps, Problem{Severity: Info, Code: CodeDiagramFit, Address: addr, Message: d.FitNote()})
	}
	return ps
}
