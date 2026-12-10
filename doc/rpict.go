package doc

import (
	"bytes"
	"compress/zlib"
	"io"
	"strconv"

	"github.com/LaPingvino/inquire/internal/office"
	"github.com/LaPingvino/inquire/model"
)

// picture reads the picture whose PICF is at at in the Data stream: the
// blip its inline shape's blip store entry holds (PNG, JPEG, EMF, WMF),
// as a file of the bundle, sized as the PICF shows it.
func (d *reader) picture(at int) (model.Inline, bool) {
	if at < 0 || at+picfSize > len(d.data) {
		return model.Inline{}, false
	}
	lcb, cbHeader := int(le.Uint32(d.data[at:])), int(le.Uint16(d.data[at+4:]))
	if cbHeader < picfSize || lcb < cbHeader || at+lcb > len(d.data) {
		return model.Inline{}, false
	}
	p := d.data[at : at+lcb]
	mm := le.Uint16(p[6:])
	dxa := int(le.Uint16(p[28:])) * int(le.Uint16(p[32:])) / 1000
	off := cbHeader
	if mm == 0x66 && off < len(p) { // a picture name first
		off += 1 + int(p[off])
	}
	data, ext := findBlip(p[min(off, len(p)):])
	if data == nil {
		return model.Inline{}, false
	}
	d.pictures++
	name := "assets/image" + strconv.Itoa(d.pictures) + ext
	d.files[name] = data
	in := model.Inline{Kind: model.Image, URL: name}
	if dxa > 0 {
		in.Attr.Set("width", office.Pt(float64(dxa)/20))
	}
	return in, true
}

// findBlip finds the first blip in OfficeArt records (inside containers
// and blip store entries): its bytes and their extension.
func findBlip(b []byte) ([]byte, string) {
	for i := 0; i+8 <= len(b); {
		verInst, typ, n := le.Uint16(b[i:]), le.Uint16(b[i+2:]), int(le.Uint32(b[i+4:]))
		body := b[i+8 : min(i+8+n, len(b))]
		inst := int(verInst >> 4)
		switch {
		case verInst&0xF == 0xF: // a container
			if data, ext := findBlip(body); data != nil {
				return data, ext
			}
		case typ == rtFBSE && len(body) >= 36:
			if data, ext := findBlip(body[36:]); data != nil {
				return data, ext
			}
		case typ == rtBlipPNG || typ == rtBlipJPEG || typ == rtBlipJPEG2 || typ == rtBlipDIB:
			return bitmapBlip(typ, inst, body)
		case typ == rtBlipEMF || typ == rtBlipWMF:
			return metafileBlip(typ, inst, body)
		}
		i += 8 + n
	}
	return nil, ""
}

// bitmapBlip is a PNG, JPEG or DIB blip's picture (a DIB as a BMP).
func bitmapBlip(typ uint16, inst int, body []byte) ([]byte, string) {
	skip := 17
	if inst == 0x6E1 || inst == 0x46B || inst == 0x6E3 || inst == 0x7A9 {
		skip += 16
	}
	if skip > len(body) {
		return nil, ""
	}
	ext := map[uint16]string{rtBlipPNG: ".png", rtBlipJPEG: ".jpg", rtBlipJPEG2: ".jpg", rtBlipDIB: ".bmp"}[typ]
	data := body[skip:]
	if typ == rtBlipDIB {
		data = bmpOf(data)
	}
	return append([]byte(nil), data...), ext
}

// metafileBlip is an EMF or WMF blip's picture, inflated if deflated.
func metafileBlip(typ uint16, inst int, body []byte) ([]byte, string) {
	skip := 16 + 34
	if inst == 0x3D5 || inst == 0x217 {
		skip += 16
	}
	if skip > len(body) {
		return nil, ""
	}
	data := body[skip:]
	if body[skip-2] == 0 { // deflated
		z, err := zlib.NewReader(bytes.NewReader(data))
		if err != nil {
			return nil, ""
		}
		if data, err = io.ReadAll(z); err != nil {
			return nil, ""
		}
	}
	if typ == rtBlipEMF {
		return data, ".emf"
	}
	return data, ".wmf"
}

// bmpOf is a DIB as a BMP file: its file header before it.
func bmpOf(dib []byte) []byte {
	if len(dib) < 40 {
		return dib
	}
	hdr := int(le.Uint32(dib))
	bits := int(le.Uint16(dib[14:]))
	colors := int(le.Uint32(dib[32:]))
	if colors == 0 && bits <= 8 {
		colors = 1 << bits
	}
	off := 14 + hdr + colors*4
	h := []byte{'B', 'M'}
	h = le.AppendUint32(h, uint32(14+len(dib)))
	h = le.AppendUint32(h, 0)
	h = le.AppendUint32(h, uint32(off))
	return append(h, dib...)
}
