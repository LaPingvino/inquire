package edit

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/BurntSushi/toml"

	"github.com/LaPingvino/inquire/bundle"
)

// ErrInvalid is an edits file that cannot be read, or a step that lacks
// what its op needs.
var ErrInvalid = errors.New("invalid_edits")

// Step is one edit of a batch (docs/DESIGN.md §13). In TOML:
//
//	[[step]]
//	op = "set"
//	at = "#intro"
//	text = """
//	The new paragraph.
//	"""
//
// In JSON a list of steps, or {"steps": [...]}.
type Step struct {
	Op     string   `json:"op" toml:"op"`           // set, insert, delete, id, accept, reject
	At     string   `json:"at,omitempty" toml:"at"` // set, delete, id: the block
	After  string   `json:"after,omitempty" toml:"after"`
	Before string   `json:"before,omitempty" toml:"before"`
	End    bool     `json:"end,omitempty" toml:"end"` // insert at the end of the document
	Text   *string  `json:"text,omitempty" toml:"text"`
	ID     string   `json:"id,omitempty" toml:"id"`   // id: the id to pin
	IDs    []string `json:"ids,omitempty" toml:"ids"` // accept, reject: the changes
	All    bool     `json:"all,omitempty" toml:"all"` // accept, reject: every change
	Pin    bool     `json:"pin,omitempty" toml:"pin"` // insert, set: new blocks without an id get one (PinWritten)
	// Inqs: text is an s-expression subtree (.inqs forms), not Djot
	Inqs bool `json:"inqs,omitempty" toml:"inqs"`
}

// StepResult is a step done.
type StepResult struct {
	Step int      `json:"step"` // from 1
	Op   string   `json:"op"`
	At   string   `json:"at,omitempty"`
	IDs  []string `json:"ids,omitempty"` // the changes accept and reject settled
	// Positional: At named its block by place (at this step)
	Positional bool `json:"positional,omitempty"`
	// Written are the addresses of the blocks the step wrote, as they
	// were right after it
	Written []string `json:"written,omitempty"`
}

// StepError is the step a batch failed at (from 1).
type StepError struct {
	Step int
	Op   string
	Err  error
}

func (e *StepError) Error() string { return fmt.Sprintf("step %d (%s): %v", e.Step, e.Op, e.Err) }
func (e *StepError) Unwrap() error { return e.Err }

// ParseSteps reads a batch of edits: format "json", "toml", or "" to
// tell them apart by the text (JSON starts with [ or { and parses).
func ParseSteps(data []byte, format string) ([]Step, error) {
	if format == "" {
		format = "toml"
		if t := bytes.TrimSpace(data); len(t) > 0 && (t[0] == '[' || t[0] == '{') && json.Valid(t) {
			format = "json"
		}
	}
	var steps []Step
	if format == "json" {
		t := bytes.TrimSpace(data)
		var err error
		if len(t) > 0 && t[0] == '[' {
			err = strictJSON(t, &steps)
		} else {
			var doc struct {
				Steps []Step `json:"steps"`
				Step  []Step `json:"step"`
			}
			err = strictJSON(t, &doc)
			steps = append(doc.Steps, doc.Step...)
		}
		if err != nil {
			return nil, fmt.Errorf("%w: %v", ErrInvalid, err)
		}
	} else {
		var doc struct {
			Step  []Step `toml:"step"`
			Steps []Step `toml:"steps"`
		}
		md, err := toml.Decode(string(data), &doc)
		if err != nil {
			return nil, fmt.Errorf("%w: %v", ErrInvalid, err)
		}
		if u := md.Undecoded(); len(u) > 0 {
			return nil, fmt.Errorf("%w: unknown key %s", ErrInvalid, u[0])
		}
		steps = append(doc.Step, doc.Steps...)
	}
	if len(steps) == 0 {
		return nil, fmt.Errorf("%w: no steps", ErrInvalid)
	}
	return steps, nil
}

func strictJSON(data []byte, v any) error {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	return dec.Decode(v)
}

// Apply runs the steps in order on the content in memory, each on what
// the ones before it left. It stops at the first that fails (an address
// that names nothing, an id that would be there twice, a step that
// lacks what it needs): the error is a *StepError, and the caller
// writes nothing.
func Apply(b *bundle.Bundle, steps []Step) ([]StepResult, error) {
	var out []StepResult
	for i, st := range steps {
		before := IDCounts(b.Doc)
		oldC, old := b.Content, b.Doc
		r, err := applyStep(b, st)
		if err == nil && st.Pin {
			_, err = PinWritten(b, oldC, old)
		}
		if err == nil {
			err = newDuplicate(before, IDCounts(b.Doc))
		}
		if err == nil && st.Op != "accept" && st.Op != "reject" {
			r.Written = Affected(oldC, old, b).Written
		}
		r.Positional = st.Op != "id" && Positional(r.At)
		if err != nil {
			return out, &StepError{Step: i + 1, Op: st.Op, Err: err}
		}
		r.Step = i + 1
		out = append(out, r)
	}
	return out, nil
}

// newDuplicate is an id a step made a duplicate of.
func newDuplicate(before, after map[string]int) error {
	for id, n := range after {
		if n > 1 && n > before[id] {
			return fmt.Errorf("%w: #%s would be used %d times", ErrDuplicateID, id, n)
		}
	}
	return nil
}

//nolint:gocyclo // one case an op
func applyStep(b *bundle.Bundle, st Step) (StepResult, error) {
	r := StepResult{Op: st.Op, At: st.At}
	need := func(ok bool, what string) error {
		if ok {
			return nil
		}
		return fmt.Errorf("%w: %s needs %s", ErrInvalid, st.Op, what)
	}
	text := ""
	if st.Text != nil {
		text = *st.Text
	}
	if st.Inqs && st.Text != nil {
		var err error
		if text, err = ReadInqs(b, text); err != nil {
			return r, fmt.Errorf("%w: %v", ErrInvalid, err)
		}
	}
	switch st.Op {
	case "set":
		if err := need(st.At != "" && st.Text != nil, "at and text"); err != nil {
			return r, err
		}
		return r, Set(b, st.At, text)
	case "insert":
		n := 0
		for _, set := range []bool{st.After != "", st.Before != "", st.End} {
			if set {
				n++
			}
		}
		if err := need(n == 1 && st.Text != nil, "text and one of after, before or end"); err != nil {
			return r, err
		}
		switch {
		case st.End:
			Append(b, text)
			return r, nil
		case st.After != "":
			r.At = st.After
			return r, Insert(b, st.After, text, true)
		default:
			r.At = st.Before
			return r, Insert(b, st.Before, text, false)
		}
	case "delete":
		if err := need(st.At != "", "at"); err != nil {
			return r, err
		}
		return r, Delete(b, st.At)
	case "id":
		if err := need(st.At != "" && st.ID != "", "at and id"); err != nil {
			return r, err
		}
		return r, Pin(b, st.At, strings.TrimPrefix(st.ID, "#"))
	case "accept", "reject":
		if err := need((len(st.IDs) > 0) != st.All, "ids or all = true"); err != nil {
			return r, err
		}
		var cs []TrackedChange
		if st.All {
			cs = SettleAll(b, st.Op == "accept")
		} else {
			var err error
			if cs, err = Settle(b, st.IDs, st.Op == "accept"); err != nil {
				return r, err
			}
		}
		for _, c := range cs {
			r.IDs = append(r.IDs, c.ID)
		}
		return r, nil
	}
	return r, fmt.Errorf("%w: unknown op %q (set, insert, delete, id, accept, reject)", ErrInvalid, st.Op)
}
