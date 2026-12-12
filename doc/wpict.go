package doc

import (
	"bytes"
	"crypto/md5"
	"image"
	_ "image/gif" // pictures' sizes
	_ "image/jpeg"
	"image/png"
	"math"
	"strings"

	"github.com/LaPingvino/inquire/images"
	"github.com/LaPingvino/inquire/metafile"
	"github.com/LaPingvino/inquire/model"
	"github.com/LaPingvino/inquire/units"
)

// A picture in the text is the character 0x01 (fSpec) whose
// sprmCPicLocation points at its PICF in the Data stream: the PICF
// (68 bytes: its size shown), then an inline OfficeArt shape and its
// blip store entry with the PNG or JPEG inside ([MS-DOC] 2.9.192,
// [MS-ODRAW]).

const (
	chPicture   = 0x01
	picfSize    = 68
	mmShape     = 0x0064
	msoblipJPEG = 5
	msoblipPNG  = 6
	rtSpCont    = 0xF004
	rtFSP       = 0xF00A
	rtFOPT      = 0xF00B
	rtFBSE      = 0xF007
	rtBlipJPEG  = 0xF01D
	rtBlipPNG   = 0xF01E
	rtBlipEMF   = 0xF01A
	rtBlipWMF   = 0xF01B
	rtBlipDIB   = 0xF01F
	rtBlipJPEG2 = 0xF02A
)

// picture writes a picture in the bundle as a PNG or JPEG (another kind
// drawn as a PNG); one that is not in the bundle or cannot be read
// becomes its description.
func (w *writer) picture(in model.Inline, c cstate) {
	data, ok := w.b.Files[in.URL]
	if (!ok || in.Linked()) && in.URL != "" { // named by its address: linked, its description the result
		w.field(`INCLUDEPICTURE "`+strings.ReplaceAll(in.URL, `"`, "%22")+`" \d`, 67, w.chpx(c), func() {
			w.str(model.PlainText(in.Children)+in.Text, w.chpx(c))
		})
		return
	}
	var kind string
	var cfg image.Config
	natural := 0.0 // its own width in twips, when not its pixels at 96 dpi
	if ok {
		var err error
		cfg, kind, err = image.DecodeConfig(bytes.NewReader(data))
		if p := metafile.DrawableSVG(data); p != nil && err != nil { // an SVG with its text, in its fonts
			if drawing, derr := p.StandIn(0); derr == nil {
				if c, cerr := png.DecodeConfig(bytes.NewReader(drawing)); cerr == nil {
					data, kind, err = drawing, "png", nil
					cfg = c
					natural = p.W * 20
				}
			}
		}
		if err != nil || kind != "png" && kind != "jpeg" {
			img, derr := images.Decode(data, in.URL)
			var buf bytes.Buffer
			if derr != nil || png.Encode(&buf, img) != nil {
				ok = false
			} else {
				data, kind = buf.Bytes(), "png"
				b := img.Bounds()
				cfg = image.Config{Width: b.Dx(), Height: b.Dy()}
			}
		}
	}
	if !ok || cfg.Width == 0 || cfg.Height == 0 {
		w.str(model.PlainText(in.Children)+in.Text, w.chpx(c))
		return
	}
	// its size: width= (height kept in proportion), else 96 dpi, within the text's width
	wd := float64(cfg.Width) * 15
	if natural > 0 {
		wd = natural
	}
	if v := in.Attr.Get("width"); v != "" {
		if f, err := units.ParseLength(v); err == nil && f > 0 {
			wd = f * 20
		}
	}
	wd = math.Min(wd, float64(w.textW))
	ht := wd * float64(cfg.Height) / float64(cfg.Width)
	at := len(w.data)
	w.pics++
	w.data = append(w.data, picf(data, kind, int(wd), int(ht), w.pics)...)
	g := grpprl(w.chpx(c))
	g.l(sprmCPicLocation, uint32(at))
	w.special(chPicture, g)
}

// rec is an OfficeArt record: its header (version, instance, type,
// length) and body.
func rec(ver, inst int, typ uint16, body []byte) []byte {
	b := le.AppendUint16(nil, uint16(ver|inst<<4))
	b = le.AppendUint16(b, typ)
	b = le.AppendUint32(b, uint32(len(body)))
	return append(b, body...)
}

// picf is a picture's PICFAndOfficeArtData, dxaGoal × dyaGoal twips.
func picf(data []byte, kind string, dxa, dya, n int) []byte {
	uid := md5.Sum(data)
	bt, typ, inst := byte(msoblipPNG), uint16(rtBlipPNG), 0x6E0
	if kind == "jpeg" {
		bt, typ, inst = msoblipJPEG, rtBlipJPEG, 0x46A
	}
	blip := rec(0, inst, typ, append(append(uid[:], 0xFF), data...))
	fbse := []byte{bt, bt}
	fbse = append(fbse, uid[:]...)
	fbse = le.AppendUint16(fbse, 0xFF)
	fbse = le.AppendUint32(fbse, uint32(len(blip)))
	fbse = le.AppendUint32(fbse, 1) // cRef
	fbse = le.AppendUint32(fbse, 0) // foDelay
	fbse = append(fbse, 0, 0, 0, 0)
	fbse = rec(2, int(bt), rtFBSE, append(fbse, blip...))
	fsp := le.AppendUint32(nil, uint32(1024+n))
	fsp = le.AppendUint32(fsp, 0x0A00)  // fHaveAnchor, fHaveSpt
	opt := le.AppendUint16(nil, 0x4104) // pib, a blip's index
	opt = le.AppendUint32(opt, 1)
	sp := rec(0xF, 0, rtSpCont, append(rec(2, 75, rtFSP, fsp), rec(3, 1, rtFOPT, opt)...))
	p := make([]byte, picfSize)
	le.PutUint32(p, uint32(picfSize+len(sp)+len(fbse)))
	le.PutUint16(p[4:], picfSize)
	le.PutUint16(p[6:], mmShape)
	le.PutUint16(p[28:], uint16(dxa)) // picmid: dxaGoal, dyaGoal, mx, my
	le.PutUint16(p[30:], uint16(dya))
	le.PutUint16(p[32:], 1000)
	le.PutUint16(p[34:], 1000)
	return append(append(p, sp...), fbse...)
}
