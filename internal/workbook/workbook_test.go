package workbook

import (
	"bytes"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/LaPingvino/inquire/internal/office"
)

// dir is where the fixtures are committed.
var dir = filepath.Join("..", "..", "testdata", "templates")

// TestFixtures: the committed fixtures are what this package makes
// (INQUIRE_UPDATE_FIXTURES=1 writes them again), and every XML part of
// them is well formed.
func TestFixtures(t *testing.T) {
	update := os.Getenv("INQUIRE_UPDATE_FIXTURES") != ""
	for name, data := range Files() {
		path := filepath.Join(dir, name)
		if update {
			if err := os.WriteFile(path, data, 0o644); err != nil {
				t.Fatal(err)
			}
		}
		got, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("%s: %v (INQUIRE_UPDATE_FIXTURES=1 makes it)", name, err)
		}
		if !sameFixture(t, name, got, data) {
			t.Errorf("%s is not what the generator makes: INQUIRE_UPDATE_FIXTURES=1 go test ./internal/workbook", name)
		}
		if ext := filepath.Ext(name); ext == ".csv" || ext == ".dj" || ext == ".png" {
			continue
		}
		pkg, err := office.OpenPackage(data)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		for _, part := range pkg.Names() {
			if ext := filepath.Ext(part); ext != ".xml" && ext != ".rels" {
				continue
			}
			d, _ := pkg.Read(part)
			if err := office.WellFormed(d); err != nil {
				t.Errorf("%s: %s: %v", name, part, err)
			}
		}
	}
}

// sameFixture: the same file, with PNG pictures (alone or in a package)
// compared by their pixels — Go's PNG encoder compresses differently from
// one Go version to the next, so the bytes depend on the toolchain.
func sameFixture(t *testing.T, name string, a, b []byte) bool {
	t.Helper()
	if bytes.Equal(a, b) {
		return true
	}
	switch filepath.Ext(name) {
	case ".png":
		return samePixels(a, b)
	case ".docx", ".odt", ".pptx":
	default:
		return false
	}
	pa, err := office.OpenPackage(a)
	if err != nil {
		return false
	}
	pb, err := office.OpenPackage(b)
	if err != nil {
		return false
	}
	na, nb := pa.Names(), pb.Names()
	if len(na) != len(nb) {
		return false
	}
	for i, part := range na {
		if nb[i] != part {
			return false
		}
		da, _ := pa.Read(part)
		db, _ := pb.Read(part)
		if bytes.Equal(da, db) {
			continue
		}
		if filepath.Ext(part) != ".png" || !samePixels(da, db) {
			return false
		}
	}
	return true
}

func samePixels(a, b []byte) bool {
	ia, err := png.Decode(bytes.NewReader(a))
	if err != nil {
		return false
	}
	ib, err := png.Decode(bytes.NewReader(b))
	if err != nil || ia.Bounds() != ib.Bounds() {
		return false
	}
	r := ia.Bounds()
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			if ia.At(x, y) != ib.At(x, y) {
				return false
			}
		}
	}
	return true
}
