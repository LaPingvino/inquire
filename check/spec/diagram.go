package spec

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/LaPingvino/inqwire"
	iwcheck "github.com/LaPingvino/inqwire/check"
	"github.com/LaPingvino/inqwire/scene"

	"github.com/LaPingvino/inquire/check"
	"github.com/LaPingvino/inquire/render"
)

// Diagram tests a diagram block as it was laid out in its frame
// (docs/DIAGRAMS.md, "Testing diagrams"), in the general terms of
// InqWire's result: nodes, edges, groups and labels, a map's lines and
// stops among them. Every assertion the diagram's spec holds is an
// outcome too, with its source text.
type Diagram struct {
	// Block is the diagram: "#id", or its address as check gives it
	Block string `toml:"block"`
	// Asserts are more assertions in InqWire's language, run on the
	// diagram as laid out without editing its spec (Result.Assert)
	Asserts []string `toml:"asserts,omitempty"`
	// LabelsPlaced is how many labels must have a place: "all" (none
	// left out or unplaced), or at least a number
	LabelsPlaced any `toml:"labels-placed,omitempty"`
	// MaxDropped is how many names fitting may leave out at most
	MaxDropped *int `toml:"max-dropped,omitempty"`
	// Problems are codes it must have (InqWire's, diagram. before them
	// or not), NoProblems codes it must not
	Problems   []string `toml:"problems,omitempty"`
	NoProblems []string `toml:"no-problems,omitempty"`
	// Size is the size class it was drawn for (pocket, page, poster)
	Size string `toml:"size,omitempty"`
	// Style is the style sheet it must be drawn in (by the name the
	// document gives it, "pocket-guide" or "styles/guide.toml", or the
	// sheet's own [style] name), every one of that sheet's assertions
	// holding
	Style string `toml:"style,omitempty"`
	// MinType is the least ordinary type size it may print at, in points
	MinType float64 `toml:"min-type,omitempty"`
	// Legend are its legend's rows' text, in order: a scale's heading
	// and its swatches among them
	Legend []string `toml:"legend,omitempty"`
	// Node, Label, Edge, Group, Line, Area and Connection ask about one
	// each
	Node       []NodeQuery       `toml:"node,omitempty"`
	Label      []LabelQuery      `toml:"label,omitempty"`
	Edge       []EdgeQuery       `toml:"edge,omitempty"`
	Group      []GroupQuery      `toml:"group,omitempty"`
	Line       []LineQuery       `toml:"line,omitempty"`
	Area       []AreaQuery       `toml:"area,omitempty"`
	Connection []ConnectionQuery `toml:"connection,omitempty"`
}

// AreaQuery asks about an area of a map (a region, a group of regions,
// a sector, water, a park) by its id or name.
type AreaQuery struct {
	ID string `toml:"id"`
	// Name is its name; Kind its kind ("region", "group", "sector",
	// "water", …)
	Name string `toml:"name,omitempty"`
	Kind string `toml:"kind,omitempty"`
	// Group is the group a region is drawn in (its id or name)
	Group string `toml:"group,omitempty"`
	// Members are regions a group must hold (others may be too)
	Members []string `toml:"members,omitempty"`
	// Value is its value: a number, or a range [lo, hi]
	Value any `toml:"value,omitempty"`
	// Placed asks its name placed (true) or not (false); Leader on a
	// leader line from inside it
	Placed *bool `toml:"placed,omitempty"`
	Leader *bool `toml:"leader,omitempty"`
}

// ConnectionQuery asks about a map's connection (InqWire's
// [connection.ID]) by its id: its ends (an area's or group's id or name,
// or a station's id), its label, the label placed.
type ConnectionQuery struct {
	ID     string `toml:"id"`
	From   string `toml:"from,omitempty"`
	To     string `toml:"to,omitempty"`
	Label  string `toml:"label,omitempty"`
	Placed *bool  `toml:"placed,omitempty"`
}

// NodeQuery asks about a node (a station, a box, a state) by its id.
type NodeQuery struct {
	ID string `toml:"id"`
	// Name is the text beside or in it
	Name string `toml:"name,omitempty"`
	// Placed asks its label placed (true) or not (false)
	Placed *bool `toml:"placed,omitempty"`
	// Lines and Groups it must be on and in (others may be too)
	Lines  []string `toml:"lines,omitempty"`
	Groups []string `toml:"groups,omitempty"`
}

// LabelQuery asks about a label by its text.
type LabelQuery struct {
	Text    string `toml:"text"`
	Placed  *bool  `toml:"placed,omitempty"`
	Dropped *bool  `toml:"dropped,omitempty"`
	Leader  *bool  `toml:"leader,omitempty"`
	// Side is the compass side of its anchor it sits on ("ne")
	Side string `toml:"side,omitempty"`
	// Owner is what it belongs to ("node docks")
	Owner string `toml:"owner,omitempty"`
}

// EdgeQuery asks for an edge from a node to another (ids); Label its
// label's text, Line the line it is a piece of.
type EdgeQuery struct {
	From  string `toml:"from"`
	To    string `toml:"to"`
	Label string `toml:"label,omitempty"`
	Line  string `toml:"line,omitempty"`
}

// GroupQuery asks about a group (a cluster, a hub, a box) by its id:
// its title, the nodes it must contain.
type GroupQuery struct {
	ID       string   `toml:"id"`
	Title    string   `toml:"title,omitempty"`
	Contains []string `toml:"contains,omitempty"`
}

// LineQuery asks about a line (a metro line, a DOT line= chain) by its
// id: its stops in drawn order, whether the legend lists it.
type LineQuery struct {
	ID     string   `toml:"id"`
	Stops  []string `toml:"stops,omitempty"`
	Listed *bool    `toml:"listed,omitempty"`
}

// checkDiagram is a [[diagram]] table's errors that Parse can find.
func checkDiagram(d Diagram) error {
	if d.Block == "" {
		return fmt.Errorf("block: which diagram (\"#id\")")
	}
	switch v := d.LabelsPlaced.(type) {
	case nil, int64:
	case string:
		if v != "all" {
			return fmt.Errorf("labels-placed: %q is neither \"all\" nor a number", v)
		}
	default:
		return fmt.Errorf("labels-placed: %v is neither \"all\" nor a number", v)
	}
	for _, a := range d.Area {
		if a.ID == "" {
			return fmt.Errorf("area: which area (id = \"…\", its id or name)")
		}
		if _, _, err := valueOf(a.Value); err != nil {
			return fmt.Errorf("area %s: value: %w", a.ID, err)
		}
	}
	for _, c := range d.Connection {
		if c.ID == "" {
			return fmt.Errorf("connection: which connection (id = \"…\")")
		}
	}
	return nil
}

// diagramOutcomes test one [[diagram]] table.
func diagramOutcomes(res *render.Result, q Diagram) []Outcome {
	var d *render.Diagram
	for i := range res.Diagrams {
		x := &res.Diagrams[i]
		if x.Address == q.Block || "#"+x.Block.ID() == q.Block {
			d = x
			break
		}
	}
	name := "diagram " + q.Block
	if d == nil {
		return []Outcome{{Name: name, Detail: "no diagram block drawn at that address"}}
	}
	if d.Drawn.Err != nil {
		return []Outcome{{Name: name, Detail: "not drawn: " + d.Drawn.Err.Error()}}
	}
	r := d.Drawn.Result
	var out []Outcome
	say := func(what string, ok bool, detail string, args ...any) {
		out = append(out, Outcome{Name: name + ": " + what, OK: ok, Detail: fmt.Sprintf(detail, args...)})
	}
	for _, o := range r.Assertions { // its own assertions
		say("assert "+o.Source, o.OK, "%s", outcomeDetail(o.OK, o.Problems))
	}
	for _, o := range r.Assert(q.Asserts...) {
		say("assert "+o.Source, o.OK, "%s", outcomeDetail(o.OK, o.Problems))
	}
	out = append(out, diagramCounts(name, d, q)...)
	for _, nq := range q.Node {
		out = append(out, nodeOutcome(name, r, nq))
	}
	for _, lq := range q.Label {
		out = append(out, labelOutcome(name, r, lq))
	}
	for _, eq := range q.Edge {
		out = append(out, edgeOutcome(name, r, eq))
	}
	for _, gq := range q.Group {
		out = append(out, groupOutcome(name, r, gq))
	}
	for _, lq := range q.Line {
		out = append(out, lineOutcome(name, r, lq))
	}
	for _, aq := range q.Area {
		out = append(out, areaOutcome(name, r, aq))
	}
	for _, cq := range q.Connection {
		out = append(out, connectionOutcome(name, r, cq))
	}
	return out
}

// diagramCounts are a [[diagram]] table's outcomes on the whole drawing:
// labels placed, names dropped, problem codes, size, type, legend.
func diagramCounts(name string, d *render.Diagram, q Diagram) []Outcome {
	r := d.Drawn.Result
	var out []Outcome
	say := func(what string, ok bool, detail string, args ...any) {
		out = append(out, Outcome{Name: name + ": " + what, OK: ok, Detail: fmt.Sprintf(detail, args...)})
	}
	if q.LabelsPlaced != nil {
		placed, missing := 0, []string{}
		for _, l := range r.Labels {
			if l.Placed && !l.Dropped {
				placed++
			} else if l.Text != "" {
				missing = append(missing, l.Text)
			}
		}
		if v, ok := q.LabelsPlaced.(string); ok && v == "all" {
			say("labels placed: all", len(missing) == 0, "%d placed%s", placed, without(missing))
		} else if n, ok := q.LabelsPlaced.(int64); ok {
			say(fmt.Sprintf("labels placed: at least %d", n), int64(placed) >= n, "%d placed%s", placed, without(missing))
		}
	}
	if q.MaxDropped != nil {
		var dropped []string
		if r.Fit != nil {
			dropped = r.Fit.Dropped
		}
		say(fmt.Sprintf("dropped: at most %d", *q.MaxDropped), len(dropped) <= *q.MaxDropped, "%d dropped%s", len(dropped), named(dropped))
	}
	codes := map[string]int{}
	for _, p := range check.DiagramProblems(d.Drawn, d.Address) {
		codes[p.Code]++
	}
	code := func(c string) string {
		if strings.HasPrefix(c, check.DiagramPrefix) || strings.HasPrefix(c, "diagram_") {
			return c
		}
		return check.DiagramPrefix + c
	}
	for _, c := range q.Problems {
		say("has "+code(c), codes[code(c)] > 0, "%s", codeList(codes))
	}
	for _, c := range q.NoProblems {
		say("has no "+code(c), codes[code(c)] == 0, "%d found", codes[code(c)])
	}
	if q.Style != "" {
		ok, detail := styleOutcome(d, q.Style)
		say("style "+q.Style, ok, "%s", detail)
	}
	if q.Size != "" {
		say("size "+q.Size, string(r.Size.Class) == q.Size, "drawn for %q", r.Size.Class)
	}
	if q.MinType > 0 {
		say(fmt.Sprintf("type at least %s pt", strconv.FormatFloat(q.MinType, 'f', -1, 64)), d.Drawn.Type >= q.MinType-0.005,
			"prints at %s pt", strconv.FormatFloat(d.Drawn.Type, 'f', 2, 64))
	}
	if q.Legend != nil {
		var got, shown []string
		for _, e := range r.Legend {
			got = append(got, e.Text)
			if e.Kind == "heading" { // (a scale's title: said as one)
				shown = append(shown, e.Text+" (heading)")
			} else {
				shown = append(shown, e.Text)
			}
		}
		say("legend "+strings.Join(q.Legend, ", "), slices.Equal(got, q.Legend), "legend: %s", strings.Join(shown, ", "))
	}
	return out
}

// styleOutcome reports whether a diagram was drawn in the sheet named,
// and that sheet's assertions all held: what it was drawn in otherwise,
// or the assertions that failed, each with its first problem.
func styleOutcome(d *render.Diagram, name string) (bool, string) {
	sh := d.Drawn.Sheet
	switch {
	case sh.Name == "":
		return false, "drawn in no style sheet"
	case sh.Err != nil:
		return false, "style " + sh.String()
	case sh.Name != name && sh.Sheet.Name != name:
		return false, "drawn in " + sh.String()
	}
	var failed []string
	held, checked := 0, 0
	for _, o := range d.Drawn.Result.Assertions {
		switch {
		case o.Origin != scene.OriginSheet:
		case o.OK:
			held++
		default:
			failed = append(failed, o.Source+": "+outcomeDetail(false, o.Problems))
		}
		if o.Origin == scene.OriginSheet {
			checked++
		}
	}
	if n := len(sh.Sheet.Asserts); checked < n {
		failed = append(failed, fmt.Sprintf("%d of its %d assertions not checked", n-checked, n))
	}
	if len(failed) > 0 {
		return false, strings.Join(failed, "; ")
	}
	return true, fmt.Sprintf("%d of its assertions held", held)
}

func outcomeDetail(ok bool, ps []iwcheck.Problem) string {
	if ok || len(ps) == 0 {
		return ""
	}
	return ps[0].String()
}

func without(names []string) string {
	if len(names) == 0 {
		return ""
	}
	return "; without a place: " + strings.Join(names, ", ")
}

func named(names []string) string {
	if len(names) == 0 {
		return ""
	}
	return ": " + strings.Join(names, ", ")
}

func codeList(codes map[string]int) string {
	var cs []string
	for c := range codes {
		cs = append(cs, c)
	}
	slices.Sort(cs)
	return "found: " + strings.Join(cs, ", ")
}

func nodeOutcome(name string, r *inqwire.Result, q NodeQuery) Outcome {
	o := Outcome{Name: name + ": node " + q.ID}
	n := r.Node(q.ID)
	if n == nil {
		o.Detail = "no such node"
		return o
	}
	var bad []string
	if q.Name != "" && n.Name != q.Name {
		bad = append(bad, fmt.Sprintf("named %q", n.Name))
	}
	if q.Placed != nil {
		placed := n.Label != nil && n.Label.Placed && !n.Label.Dropped
		if placed != *q.Placed {
			bad = append(bad, map[bool]string{true: "its label placed", false: "its label not placed"}[placed])
		}
	}
	for _, l := range q.Lines {
		if !slices.Contains(n.Lines, l) {
			bad = append(bad, "not on line "+l+" (on "+strings.Join(n.Lines, ", ")+")")
		}
	}
	for _, g := range q.Groups {
		if !slices.Contains(n.Groups, g) {
			bad = append(bad, "not in group "+g+" (in "+strings.Join(n.Groups, ", ")+")")
		}
	}
	o.OK, o.Detail = len(bad) == 0, strings.Join(bad, "; ")
	return o
}

func labelOutcome(name string, r *inqwire.Result, q LabelQuery) Outcome {
	o := Outcome{Name: name + ": label " + strconv.Quote(q.Text)}
	l := r.Label(q.Text)
	if l == nil {
		o.Detail = "no such label"
		return o
	}
	var bad []string
	flag := func(want *bool, got bool, yes, no string) {
		if want != nil && *want != got {
			bad = append(bad, map[bool]string{true: yes, false: no}[got])
		}
	}
	flag(q.Placed, l.Placed && !l.Dropped, "placed", "not placed")
	flag(q.Dropped, l.Dropped, "left out", "not left out")
	flag(q.Leader, l.Leader, "on a leader line", "without a leader line")
	if q.Side != "" && l.Side != q.Side {
		bad = append(bad, "on side "+strconv.Quote(l.Side))
	}
	if q.Owner != "" && l.Owner != q.Owner {
		bad = append(bad, "of "+l.Owner)
	}
	if len(l.DisplacedBy) > 0 && len(bad) > 0 {
		bad = append(bad, "displaced by "+strings.Join(l.DisplacedBy, ", "))
	}
	o.OK, o.Detail = len(bad) == 0, strings.Join(bad, "; ")
	return o
}

func edgeOutcome(name string, r *inqwire.Result, q EdgeQuery) Outcome {
	o := Outcome{Name: fmt.Sprintf("%s: edge %s → %s", name, q.From, q.To)}
	for _, e := range r.Edges {
		if e.From != q.From || e.To != q.To {
			continue
		}
		if q.Line != "" && e.Line != q.Line {
			continue
		}
		if q.Label != "" && (e.Label == nil || e.Label.Text != q.Label) {
			continue
		}
		o.OK = true
		return o
	}
	o.Detail = "no such edge"
	return o
}

func groupOutcome(name string, r *inqwire.Result, q GroupQuery) Outcome {
	o := Outcome{Name: name + ": group " + q.ID}
	for _, g := range r.Groups {
		if g.ID != q.ID {
			continue
		}
		var bad []string
		if q.Title != "" && g.Title != q.Title {
			bad = append(bad, fmt.Sprintf("titled %q", g.Title))
		}
		for _, m := range q.Contains {
			if !slices.Contains(g.Members, m) {
				bad = append(bad, "without "+m)
			}
		}
		if len(bad) > 0 {
			bad = append(bad, "holds "+strings.Join(g.Members, ", "))
		}
		o.OK, o.Detail = len(bad) == 0, strings.Join(bad, "; ")
		return o
	}
	o.Detail = "no such group"
	return o
}

func lineOutcome(name string, r *inqwire.Result, q LineQuery) Outcome {
	o := Outcome{Name: name + ": line " + q.ID}
	l := r.Line(q.ID)
	if l == nil {
		o.Detail = "no such line"
		return o
	}
	var bad []string
	if q.Stops != nil && !slices.Equal(l.Stops, q.Stops) {
		bad = append(bad, "stops "+strings.Join(l.Stops, ", "))
	}
	if q.Listed != nil && l.Listed != *q.Listed {
		bad = append(bad, map[bool]string{true: "listed in the legend", false: "not in the legend"}[l.Listed])
	}
	o.OK, o.Detail = len(bad) == 0, strings.Join(bad, "; ")
	return o
}

// valueOf reads an area query's value: a number, or a range [lo, hi];
// ok false for none.
func valueOf(v any) (lo, hi float64, err error) {
	num := func(x any) (float64, bool) {
		switch n := x.(type) {
		case int64:
			return float64(n), true
		case float64:
			return n, true
		}
		return 0, false
	}
	switch x := v.(type) {
	case nil:
		return 0, 0, nil
	case []any:
		if len(x) == 2 {
			a, ok1 := num(x[0])
			b, ok2 := num(x[1])
			if ok1 && ok2 {
				return a, b, nil
			}
		}
	default:
		if n, ok := num(x); ok {
			return n, n, nil
		}
	}
	return 0, 0, fmt.Errorf("%v is neither a number nor a range [lo, hi]", v)
}

// area finds a map's area by id, else by name.
func area(r *inqwire.Result, key string) *inqwire.Area {
	for i := range r.Areas {
		if r.Areas[i].ID == key {
			return &r.Areas[i]
		}
	}
	for i := range r.Areas {
		if r.Areas[i].Name == key {
			return &r.Areas[i]
		}
	}
	return nil
}

// isArea reports whether key names the area (or station) id: its id,
// or the area's name.
func isArea(r *inqwire.Result, id, key string) bool {
	if id == key {
		return true
	}
	for _, a := range r.Areas {
		if a.ID == id {
			return a.Name == key
		}
	}
	return false
}

func num(f float64) string { return strconv.FormatFloat(f, 'f', -1, 64) }

func areaOutcome(name string, r *inqwire.Result, q AreaQuery) Outcome {
	o := Outcome{Name: name + ": area " + q.ID}
	a := area(r, q.ID)
	if a == nil {
		o.Detail = "no such area"
		return o
	}
	sa := r.Scene.Area(a.ID) // (the group, the value: the scene's)
	var bad []string
	if q.Name != "" && a.Name != q.Name {
		bad = append(bad, fmt.Sprintf("named %q", a.Name))
	}
	if q.Kind != "" && a.Kind != q.Kind {
		bad = append(bad, fmt.Sprintf("of kind %q", a.Kind))
	}
	bad = append(bad, areaMembership(r, sa, q)...)
	if q.Value != nil {
		bad = append(bad, areaValue(sa, q.Value)...)
	}
	bad = append(bad, nameFlags(a.Label, q.Placed, q.Leader)...)
	o.OK, o.Detail = len(bad) == 0, strings.Join(bad, "; ")
	return o
}

// areaMembership is what is wrong with an area's group (a region's) and
// members (a group's) for q.
func areaMembership(r *inqwire.Result, sa *scene.Area, q AreaQuery) []string {
	var bad []string
	if q.Group != "" && (sa == nil || !isArea(r, sa.In, q.Group)) {
		in := "no group"
		if sa != nil && sa.In != "" {
			in = "group " + sa.In
		}
		bad = append(bad, "in "+in)
	}
	for _, m := range q.Members {
		found := false
		if sa != nil {
			for _, id := range sa.Members {
				found = found || isArea(r, id, m)
			}
		}
		if !found {
			held := "nothing"
			if sa != nil && len(sa.Members) > 0 {
				held = strings.Join(sa.Members, ", ")
			}
			bad = append(bad, "without "+m+" (holds "+held+")")
		}
	}
	return bad
}

// areaValue is what is wrong with an area's value for want (a number or
// a range).
func areaValue(sa *scene.Area, want any) []string {
	lo, hi, _ := valueOf(want)
	switch {
	case sa == nil || !sa.HasValue:
		return []string{"without a value"}
	case sa.Value != lo || sa.ValueMax != hi:
		v := num(sa.Value)
		if sa.ValueMax != sa.Value {
			v = "[" + v + ", " + num(sa.ValueMax) + "]"
		}
		return []string{"of value " + v}
	}
	return nil
}

// nameFlags is what is wrong with an area's name for placed and leader.
func nameFlags(l *inqwire.Label, placed, leader *bool) []string {
	var bad []string
	if placed != nil {
		got := l != nil && l.Placed && !l.Dropped
		if got != *placed {
			bad = append(bad, map[bool]string{true: "its name placed", false: "its name not placed"}[got])
		}
	}
	if leader != nil {
		got := l != nil && l.Leader
		if got != *leader {
			bad = append(bad, map[bool]string{true: "its name on a leader line", false: "its name without a leader line"}[got])
		}
	}
	return bad
}

func connectionOutcome(name string, r *inqwire.Result, q ConnectionQuery) Outcome {
	o := Outcome{Name: name + ": connection " + q.ID}
	l := r.Line(q.ID)
	if l == nil || l.Mode != "connection" {
		o.Detail = "no such connection"
		return o
	}
	// its ends are hidden anchors: "@ID" for an area's or group's, the
	// station itself for a station's
	end := func(i int) string {
		if len(l.Stops) == 0 {
			return ""
		}
		if i < 0 {
			i = len(l.Stops) - 1
		}
		return strings.TrimPrefix(l.Stops[i], "@")
	}
	var bad []string
	if q.From != "" && !isArea(r, end(0), q.From) {
		bad = append(bad, "from "+end(0))
	}
	if q.To != "" && !isArea(r, end(-1), q.To) {
		bad = append(bad, "to "+end(-1))
	}
	var lab *inqwire.Label
	for _, e := range r.Edges {
		if e.Line == q.ID && e.Label != nil {
			lab = e.Label
			break
		}
	}
	if q.Label != "" && (lab == nil || lab.Text != q.Label) {
		got := "no label"
		if lab != nil {
			got = "label " + strconv.Quote(lab.Text)
		}
		bad = append(bad, got)
	}
	if q.Placed != nil {
		placed := lab != nil && lab.Placed && !lab.Dropped
		if placed != *q.Placed {
			bad = append(bad, map[bool]string{true: "its label placed", false: "its label not placed"}[placed])
		}
	}
	o.OK, o.Detail = len(bad) == 0, strings.Join(bad, "; ")
	return o
}
