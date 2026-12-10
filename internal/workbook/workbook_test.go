package workbook

import (
	"bytes"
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
		if !bytes.Equal(got, data) {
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
