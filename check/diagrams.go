package check

import (
	"errors"
	"fmt"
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
	// CodeDiagramFit is InqWire's fit note, which InQuire says for every
	// diagram (success included), with the frame's changes.
	CodeDiagramFit = DiagramPrefix + iwcheck.CodeFit
)

// DiagramProblems are what check says of a drawn diagram at address addr:
// InqWire's problems and failed assertions under their codes (each
// with what it is about), and the fit note, always: size class,
// scale, type size as printed, what gave way, every name left out, and
// how the frame was settled. A spec missing from the bundle is said by
// check.Run (missing_asset), not here.
func DiagramProblems(d *diagram.Drawn, addr string) []Problem {
	if d == nil {
		return nil
	}
	if d.Err != nil {
		if errors.Is(d.Err, diagram.ErrNoSpec) {
			return nil
		}
		return []Problem{{Severity: Error, Code: CodeDiagramUnreadable, Address: addr,
			Message: "not drawn: " + strings.Join(strings.Fields(d.Err.Error()), " ")}}
	}
	var ps []Problem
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
	floorSaid := false
	for _, p := range ps {
		floorSaid = floorSaid || p.Code == DiagramPrefix+iwcheck.CodeFitFloor
	}
	if !floorSaid && d.Floor > 0 && d.Type < d.Floor-0.01 { // shrunk to its room after InqWire fitted it
		ps = append(ps, Problem{Severity: Warning, Code: DiagramPrefix + iwcheck.CodeFitFloor, Address: addr,
			Message: fmt.Sprintf("shrunk to its column, its type prints at %.2f pt, under the %.4g pt floor; a wider column, "+
				"fit=width, or a smaller drawing", d.Type, d.Floor)})
	}
	if !fitSaid {
		ps = append(ps, Problem{Severity: Info, Code: CodeDiagramFit, Address: addr, Message: d.FitNote()})
	}
	return ps
}
