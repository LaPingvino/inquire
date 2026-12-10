// SPDX-License-Identifier: MIT

package images

import (
	"encoding/base64"
	"testing"
)

// A 3×2 white picture with one red pixel at (1,1), as BMP and as TIFF,
// spelled out so that the test imports no decoder of its own.
const (
	tinyBMP  = "Qk1OAAAAAAAAADYAAAAoAAAAAwAAAAIAAAABABgAAAAAABgAAAAAAAAAAAAAAAAAAAAAAAAA////CgrI////AAAA////////////AAAA"
	tinyTIFF = "SUkqACAAAAD/////////////////////yAoK//////8NAAABAwABAAAAAwAAAAEBAwABAAAAAgAAAAIBAwAEAAAAwgAAAAMBAwABAAAAAQAAAAYBAwABAAAAAgAAABEBBAABAAAACAAAABUBAwABAAAABAAAABYBAwABAAAAAgAAABcBBAABAAAAGAAAABoBBQABAAAAygAAABsBBQABAAAA0gAAACgBAwABAAAAAgAAAFIBAwABAAAAAgAAAAAAAAAIAAgACAAIAEgAAAABAAAASAAAAAEAAAA="
)

// BMP and TIFF pictures (common in Word files) are read by this package
// itself, not by a decoder some other dependency happens to register.
func TestDecodeBMPAndTIFF(t *testing.T) {
	for name, b64 := range map[string]string{"star.bmp": tinyBMP, "star.tif": tinyTIFF} {
		data, err := base64.StdEncoding.DecodeString(b64)
		if err != nil {
			t.Fatal(err)
		}
		img, err := Decode(data, name)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if b := img.Bounds(); b.Dx() != 3 || b.Dy() != 2 {
			t.Errorf("%s: %v", name, b)
		}
		if r, _, _, _ := img.At(1, 1).RGBA(); r>>8 != 200 {
			t.Errorf("%s: pixel %v", name, img.At(1, 1))
		}
	}
}
