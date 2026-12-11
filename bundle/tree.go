package bundle

import (
	"github.com/LaPingvino/inquire/djot"
	"github.com/LaPingvino/inquire/model"
	"github.com/LaPingvino/inquire/sexpr"
)

// A bundle read from a tree (a reader's, a .inqs file's, a zipped
// .inq's content.inqs) has no text it came from: its document is that
// tree, exactly, and Content is the tree written in the bundle's
// dialect, for the commands that edit text. Djot is the source only of a
// folder and a single .dj or .md file; writing a tree as Djot is where
// what Djot cannot hold is lost, and said (TextLoss). docs/DESIGN.md
// §3.8.

// SetBlocks makes the document these blocks, exactly: Content is them
// written in the bundle's dialect, Doc the tree itself (its blocks given
// their place in Content, for the edits), and Built keeps the tree as
// given, for the identity check to compare with its text.
func (b *Bundle) SetBlocks(bs []*model.Block) {
	b.setTree(model.CloneBlocks(bs))
	b.Built = bs
}

// setTree makes bs the document as it is, Content its text.
func (b *Bundle) setTree(bs []*model.Block) {
	b.Content = b.WriteBlocks(bs)
	b.Doc = &model.Doc{Blocks: bs}
	b.tree = true
	if !b.place(b.ParseText(b.Content).Blocks) {
		b.Notes = append(b.Notes, "the text written for the document does not split into its blocks: it is the tree its text reads back")
		b.Doc = b.ParseText(b.Content)
		b.tree = false
	}
	b.docText = b.Content
}

// place gives each top-level block of the tree its range in Content,
// from the blocks the text parses to: block i is the next k of them,
// k the number its text alone parses to (none for what Djot has no
// way to write, an empty paragraph, an empty list: a range of no width
// where it would be). false if the counts do not add up.
func (b *Bundle) place(parsed []*model.Block) bool {
	at := 0
	for _, bl := range b.Doc.Blocks {
		k := len(b.ParseText(b.WriteBlocks([]*model.Block{bl})).Blocks)
		if at+k > len(parsed) {
			return false
		}
		if k == 0 {
			p := len(b.Content)
			if at < len(parsed) {
				p = parsed[at].Src.Start
			}
			bl.Src = model.Range{Start: p, End: p}
			continue
		}
		bl.Src = model.Range{Start: parsed[at].Src.Start, End: parsed[at+k-1].Src.End}
		at += k
	}
	if at != len(parsed) {
		return false
	}
	djot.AssignAutoIDs(b.Doc)
	return true
}

// Reparse parses Content again (after an edit). In a document that is a
// tree, the blocks whose text the edit left as it was stay the tree's
// own; only the ones it changed are read from the text.
func (b *Bundle) Reparse() {
	d := b.ParseText(b.Content)
	if b.tree && b.Doc != nil {
		d.Blocks = keepTree(b.docText, b.Content, b.Doc.Blocks, d.Blocks)
		djot.AssignAutoIDs(d)
	}
	b.Doc, b.docText = d, b.Content
}

// keepTree is the blocks parsed from text now, with each block of the
// tree (its text as it was) that lies in the text an edit left alone in
// place of the blocks it parses to there.
func keepTree(was, now string, tree, parsed []*model.Block) []*model.Block {
	at := keptAt(was, now, tree, parsed)
	var out []*model.Block
	for i := 0; i <= len(parsed); {
		skip := -1
		for _, k := range at[i] {
			out = append(out, k)
			if k.Src.Start < k.Src.End {
				skip = k.Src.End
			}
		}
		if i == len(parsed) {
			break
		}
		if skip >= 0 { // the tree's block stands for the parsed ones up to its end
			for i < len(parsed) && parsed[i].Src.End <= skip {
				i++
			}
			continue
		}
		out = append(out, parsed[i])
		i++
	}
	return out
}

// keptAt are the tree's blocks the edit left alone (its text the same
// before or after the changed bytes, and the parse there starting and
// ending where the block does), each given its new range, by the index
// of the parsed block it stands before or for.
func keptAt(was, now string, tree, parsed []*model.Block) map[int][]*model.Block {
	pre := 0
	for pre < len(was) && pre < len(now) && was[pre] == now[pre] {
		pre++
	}
	suf := 0
	for suf < len(was)-pre && suf < len(now)-pre && was[len(was)-1-suf] == now[len(now)-1-suf] {
		suf++
	}
	shift := len(now) - len(was)
	starts, ends := map[int]int{}, map[int]bool{}
	for i, p := range parsed {
		starts[p.Src.Start] = i
		ends[p.Src.End] = true
	}
	at := map[int][]*model.Block{}
	for _, t := range tree {
		r := t.Src
		switch {
		case r.End <= pre: // before the edit
		case r.Start >= len(was)-suf && r.Start > pre: // after it
			r.Start += shift
			r.End += shift
		default:
			continue
		}
		i, ok := starts[r.Start]
		switch {
		case r.Start == r.End && !ok: // a block with no text: before the next one
			i = nextFrom(parsed, r.Start)
		case r.Start < r.End && (!ok || !ends[r.End]):
			continue
		}
		c := *t
		c.Src = r
		at[i] = append(at[i], &c)
	}
	return at
}

// nextFrom is the index of the first parsed block from byte p on.
func nextFrom(parsed []*model.Block, p int) int {
	for j, x := range parsed {
		if x.Src.Start >= p {
			return j
		}
	}
	return len(parsed)
}

// TextLoss is the first place the document's text (Djot, or Markdown)
// cannot hold its tree as it is, as a structural path; "" when it can,
// or when the text is the document's source. Normalize's differences,
// which no writer can see, are not losses.
func (b *Bundle) TextLoss() string {
	if !b.tree || b.Doc == nil {
		return ""
	}
	return sexpr.TreeDiff(b.Doc.Blocks, b.ParseText(b.Content).Blocks)
}

// TextTree is the document as its text reads back: what a folder or a
// single .dj or .md file written from the bundle holds.
func (b *Bundle) TextTree() []*model.Block {
	if !b.tree {
		return b.Doc.Blocks
	}
	return b.ParseText(b.Content).Blocks
}
