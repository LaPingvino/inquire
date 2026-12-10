package cfb

import (
	"bytes"
	"fmt"
	"math/rand/v2"
	"testing"
)

func TestWriteRoundTrip(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	for _, sizes := range [][]int{
		{},
		{0},
		{10, 4095, 4096, 5000},
		{1, 2, 3, 64, 65, 600, 70000},
		{8 << 20, 100}, // past 109 FAT sectors: DIFAT sectors
	} {
		var w Writer
		want := map[string][]byte{}
		for i, n := range sizes {
			data := make([]byte, n)
			for k := range data {
				data[k] = byte(r.IntN(256))
			}
			name := fmt.Sprintf("S%d%s", i, []string{"", "Table", "\x05SummaryInformation", "WordDocument"}[i%4])
			w.Add(name, data)
			want[name] = data
		}
		f, err := Parse(w.Bytes())
		if err != nil {
			t.Fatalf("%v: %v", sizes, err)
		}
		for name, data := range want {
			got, err := f.Stream(name)
			if err != nil {
				t.Fatalf("%v: %s: %v", sizes, name, err)
			}
			if !bytes.Equal(got, data) {
				t.Errorf("%v: %s: %d bytes back of %d, or changed", sizes, name, len(got), len(data))
			}
		}
		checkTree(t, f, len(sizes))
	}
}

// checkTree walks the root's tree: every stream once, in order.
func checkTree(t *testing.T, f *File, n int) {
	t.Helper()
	data := f.data
	var dirSector = int(uint32(data[0x30]) | uint32(data[0x31])<<8 | uint32(data[0x32])<<16 | uint32(data[0x33])<<24)
	dir, err := f.chain(uint32(dirSector), 0)
	if err != nil {
		t.Fatal(err)
	}
	u32 := func(b []byte) uint32 { return uint32(b[0]) | uint32(b[1])<<8 | uint32(b[2])<<16 | uint32(b[3])<<24 }
	var names []string
	var walk func(i uint32)
	walk = func(i uint32) {
		if i == noStream {
			return
		}
		e := dir[i*128:]
		walk(u32(e[68:]))
		names = append(names, f.Entries[i].Name)
		walk(u32(e[72:]))
	}
	walk(u32(dir[76:]))
	if len(names) != n {
		t.Fatalf("tree holds %d streams, want %d", len(names), n)
	}
	for i := 1; i < len(names); i++ {
		if less(names[i-1], names[i]) >= 0 {
			t.Errorf("tree out of order: %q before %q", names[i-1], names[i])
		}
	}
}
