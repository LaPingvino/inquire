package barcode

import (
	"strings"
	"testing"
)

func bars(c Code) string {
	var b strings.Builder
	for _, m := range c.Modules {
		if m {
			b.WriteByte('1')
		} else {
			b.WriteByte('0')
		}
	}
	return b.String()
}

func TestEncode(t *testing.T) {
	// EAN-13 5901234123457: quiet zones, guards, first digit 5's
	// parity LGGLLG over 901234, right half 123457 in R
	c, is, err := Parse("barcode:5901234123457")
	if !is || err != nil {
		t.Fatalf("is %v err %v", is, err)
	}
	want := "0000000000" + "101" +
		"0001011" + "0100111" + "0110011" + "0010011" + "0111101" + "0011101" +
		"01010" +
		"1100110" + "1101100" + "1000010" + "1011100" + "1001110" + "1000100" +
		"101" + "0000000000"
	if bars(c) != want {
		t.Errorf("EAN-13 modules:\n got %s\nwant %s", bars(c), want)
	}
	if c.Kind != "ean13" || c.Value != "5901234123457" {
		t.Errorf("%+v", c)
	}

	for field, kind := range map[string]string{
		"barcode:036000291452":      "upca",
		"barcode:96385074":          "ean8",
		"barcode:ean13:590123412345": "ean13", // check digit made
		"barcode:upc:03600029145":   "upca",
		"barcode:ean-8:9638507":     "ean8",
		"barcode:HELLO":             "code128",
		"barcode:code-128:Hi there": "code128",
	} {
		c, is, err := Parse(field)
		if !is || err != nil || c.Kind != kind {
			t.Errorf("%s: kind %q is %v err %v", field, c.Kind, is, err)
		}
	}
	if c, _, _ := Parse("barcode:ean13:590123412345"); c.Value != "5901234123457" {
		t.Errorf("made check digit: %q", c.Value)
	}

	// Code 128 B: start 104, H=40 i=73, checksum (104+40+2*73)%103=84, stop
	c, _, err = Parse("barcode:code128:Hi")
	if err != nil {
		t.Fatal(err)
	}
	want = "0000000000" + "11010010000" + "11000101000" + "10000110100" + "10011110100" + "1100011101011" + "0000000000"
	if bars(c) != want {
		t.Errorf("Code 128 modules:\n got %s\nwant %s", bars(c), want)
	}

	for _, field := range []string{
		"barcode:5901234123458",  // wrong check digit
		"barcode:12345",          // digits of no EAN/UPC length
		"barcode:qr:HELLO",       // a kind not had
		"barcode:code128:héllo",  // outside subset B
		"barcode:",               // nothing
		"barcode:ean13:5901234x", // not digits
	} {
		if _, is, err := Parse(field); !is || err == nil {
			t.Errorf("%s: is %v err %v, want an error", field, is, err)
		}
	}
	if _, is, _ := Parse("page"); is {
		t.Error("page is a barcode field?")
	}
	if _, _, err := Parse("barcode:5901234123458"); err == nil || !strings.Contains(err.Error(), "check digit is 7") {
		t.Errorf("wrong-digit error does not name the right one: %v", err)
	}
}

func TestSVG(t *testing.T) {
	c, _, _ := Parse("barcode:96385074")
	svg := c.SVG()
	if !strings.Contains(svg, `viewBox="0 0 87 55"`) {
		t.Errorf("viewBox: %s", svg[:120])
	}
	if !strings.Contains(svg, `height="55"`) || !strings.Contains(svg, `aria-label="Barcode 96385074"`) {
		t.Errorf("guard bars or label missing: %s", svg)
	}
}
