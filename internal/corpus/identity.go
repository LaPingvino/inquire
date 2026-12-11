package corpus

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/formats"
	"github.com/LaPingvino/inquire/model"
	"github.com/LaPingvino/inquire/sexpr"
)

// sameTree is the model-identity checks of a reader (docs/DESIGN.md
// §3.8): its document is the tree it built, exactly; and the tree its
// Djot text parses to is that tree, but for what Normalize says no
// writer can see. A difference in the second is a tree the Djot encodes
// flat and reads back slightly wrong; the error is its one-line
// structural path.
func sameTree(b *bundle.Bundle) error {
	if b.Built == nil {
		return nil // read from text: there is no other tree
	}
	if d := sexpr.Diff(sexpr.DocNode(b.Built), sexpr.DocNode(b.Doc.Blocks)); d != "" {
		return errors.New("the reader's tree ≠ the document: " + d)
	}
	if d := sexpr.TreeDiff(b.Built, b.TextTree()); d != "" {
		return errors.New("the reader's tree ≠ its Djot's: " + d)
	}
	return nil
}

// office are the formats whose package a bundle keeps (passthrough/),
// for a faithful export.
var office = map[string]bool{"docx": true, "odt": true, "pptx": true, "odp": true, "sla": true}

// sameBundles is the bundle cell: sameBundle of the file as read; for
// an office file read with its package kept too, and its export through
// a .inqs must be the export of the bundle itself, byte for byte.
func sameBundles(b *bundle.Bundle, p, format, dir string) error {
	if err := sameBundle(b, dir); err != nil {
		return err
	}
	if !office[format] {
		return nil
	}
	pb, err := formats.ReadFile(p, formats.Options{Passthrough: true})
	if err != nil {
		return nil // the read cell says why the file does not read
	}
	if kerr := sameBundle(pb, filepath.Join(dir, "kept")); kerr != nil {
		return errors.New("with its package: " + kerr.Error())
	}
	back, err := bundle.ParseInqs(pb.Inqs(bundle.Embedded))
	if err != nil {
		return err
	}
	direct, via := filepath.Join(dir, "direct."+format), filepath.Join(dir, "via."+format)
	if werr := formats.WriteFile(pb, direct, formats.Options{}); werr != nil {
		return nil // the format's own cell says why it does not write
	}
	if werr := formats.WriteFile(back, via, formats.Options{}); werr != nil {
		return errors.New("export through .inqs: " + werr.Error())
	}
	x, _ := os.ReadFile(direct)
	y, _ := os.ReadFile(via)
	if !bytes.Equal(x, y) {
		return fmt.Errorf("the %s exported through a .inqs differs from the one exported directly", format)
	}
	return nil
}

// sameBundle is the bundle-level identity check: the bundle written as
// .inqs and as a zipped .inq, and read back, is the same bundle
// (document, meta, every layer, every file), with no normalising; as a
// folder, its document is the one its Djot reads back (Djot is the
// folder's source), the rest the same.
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
	c := *b // SaveAs sets the copy's path and form
	folder := filepath.Join(dir, "bundle")
	if serr := c.SaveAs(folder, bundle.Folder); serr != nil {
		return errors.New("folder: " + serr.Error())
	}
	if back, err = bundle.Load(folder); err != nil {
		return errors.New("folder: " + err.Error())
	}
	asText := *b
	asText.Doc = &model.Doc{Blocks: b.TextTree()}
	if d := sexpr.Diff(asText.Node(bundle.Hashed), back.Node(bundle.Hashed)); d != "" {
		return errors.New("folder: " + d)
	}
	return nil
}
