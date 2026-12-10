package rtf

import (
	"bytes"
	"fmt"
	"os"
	"testing"
)

// TestDump prints what a file named by RTF_DUMP reads as (a manual aid).
func TestDump(t *testing.T) {
	p := os.Getenv("RTF_DUMP")
	if p == "" {
		t.Skip("RTF_DUMP not set")
	}
	data, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	b, err := Read(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	fmt.Printf("%+v\n%s\n---\n%s", b.Meta, b.StylesTOML, b.Content)
	for n, d := range b.Files {
		fmt.Println("file", n, len(d))
	}
}
