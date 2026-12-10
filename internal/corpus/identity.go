package corpus

import (
	"bytes"
	"errors"
	"path/filepath"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/sexpr"
)

// sameTree is the model-identity check of a reader (docs/DESIGN.md
// §3.8): the tree it built and the tree its Djot text parses to must be
// the same, but for what Normalize says no writer can see. A difference
// is a tree the Djot encodes flat and reads back slightly wrong; the
// error is its one-line structural path.
func sameTree(b *bundle.Bundle) error {
	if b.Built == nil {
		return nil // read from text: there is no other tree
	}
	if d := sexpr.TreeDiff(b.Built, b.Doc.Blocks); d != "" {
		return errors.New("the reader's tree ≠ its Djot's: " + d)
	}
	return nil
}

// sameBundle is the bundle-level identity check: the bundle written as
// .inqs, as a zipped .inq and as a folder, and read back, is the same
// bundle (document, meta, every layer, every file).
func sameBundle(b *bundle.Bundle, dir string) error {
	want := b.Node(bundle.Hashed)
	back, err := bundle.ParseInqs(b.Inqs(bundle.Embedded))
	if err != nil {
		return errors.New(".inqs: " + err.Error())
	}
	if d := sexpr.Diff(want, back.Node(bundle.Hashed)); d != "" {
		return errors.New(".inqs: " + d)
	}
	var buf bytes.Buffer
	if zerr := b.WriteZip(&buf); zerr != nil {
		return errors.New(".inq: " + zerr.Error())
	}
	if back, err = bundle.ReadZip(bytes.NewReader(buf.Bytes()), int64(buf.Len())); err != nil {
		return errors.New(".inq: " + err.Error())
	}
	if d := sexpr.Diff(want, back.Node(bundle.Hashed)); d != "" {
		return errors.New(".inq: " + d)
	}
	// a folder holds Djot: its tree is the Djot's, compared with the
	// Djot's (the reader's own tree is sameTree's to compare)
	c := *b
	c.Built = nil
	folder := filepath.Join(dir, "bundle")
	if serr := c.SaveAs(folder, bundle.Folder); serr != nil {
		return errors.New("folder: " + serr.Error())
	}
	if back, err = bundle.Load(folder); err != nil {
		return errors.New("folder: " + err.Error())
	}
	if d := sexpr.Diff(c.Node(bundle.Hashed), back.Node(bundle.Hashed)); d != "" {
		return errors.New("folder: " + d)
	}
	return nil
}
