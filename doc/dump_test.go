package doc

import (
	"fmt"
	"os"
	"testing"

	"github.com/LaPingvino/inquire/internal/cfb"
)

// TestDump prints the structure of the file DOC_DUMP names: the FIB's
// counts and parts, the style sheet's header, the stories' PLCs (a
// manual aid for comparing what Word writes with what this package does).
func TestDump(t *testing.T) {
	p := os.Getenv("DOC_DUMP")
	if p == "" {
		t.Skip("DOC_DUMP not set")
	}
	data, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	f, err := cfb.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range f.Entries {
		fmt.Printf("entry %q type %d size %d\n", e.Name, e.Type, e.Size)
	}
	wd, _ := f.Stream("WordDocument")
	fb, err := parseFIB(wd)
	if err != nil {
		t.Fatal(err)
	}
	fmt.Printf("nFib %#x flags %#x lw %v pairs %d\n", fb.nFib, fb.flags, fb.lw, len(fb.fcLcb)/2)
	table, _ := f.Stream(fb.tableStream())
	for i := 0; i+1 < len(fb.fcLcb); i += 2 {
		if fb.fcLcb[i+1] != 0 {
			fmt.Printf("pair %d: fc %d lcb %d\n", i/2, fb.fcLcb[i], fb.fcLcb[i+1])
		}
	}
	if st := fb.part(table, fcStshf); len(st) > 2 {
		n := int(le.Uint16(st))
		fmt.Printf("stshi %d: % x\n", n, st[2:2+n])
	}
	for _, x := range []struct {
		name  string
		i, cb int
	}{{"hdd", 11, 0}, {"fndRef", fcPlcffndRef, 2}, {"fndTxt", fcPlcffndTxt, 0}, {"sed", 6, 12}, {"fldMom", 16, 2}, {"fldHdr", 17, 2}} {
		fmt.Printf("%s: %v\n", x.name, plcCPs(fb.part(table, x.i), x.cb))
		if x.name == "sed" {
			if b := fb.part(table, 6); len(b) >= 16 {
				fc := int(le.Uint32(b[8+2:]))
				if fc > 0 && fc+2 < len(wd) {
					n := int(le.Uint16(wd[fc:]))
					fmt.Printf("  sepx % x\n", wd[fc+2:fc+2+n])
				}
			}
		}
	}
	if dop := fb.part(table, 31); dop != nil {
		fmt.Printf("dop %d: % x\n", len(dop), dop[:min(64, len(dop))])
	}
	if ffn := fb.part(table, 15); ffn != nil {
		fmt.Printf("ffn %d: % x\n", len(ffn), ffn[:min(96, len(ffn))])
	}
}
