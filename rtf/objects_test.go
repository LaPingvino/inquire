package rtf

import (
	"strings"
	"testing"
)

// Text boxes of old-style drawing objects, Office Math and embedded
// objects' results are read.
func TestReadObjects(t *testing.T) {
	src := `{\rtf1\ansi{\fonttbl{\f0 Times;}}` +
		`\pard Before {\shp{\*\shpinst{\sp{\sn shapeType}{\sv 202}}{\shptxt \pard Shape text\par}}{\shprslt{\*\do\dobxcolumn\dptxbx{\dptxbxtext \pard Boxed words\par}}}}\par ` +
		`\pard {\mmath{\*\moMathPara{\*\moMath{\mr y}{\mr =}{\mf{\mfPr{\mctrlPr\i}}{\mnum{\mr 1}}{\mden{\msSup{\me{\mr x}}{\msup{\mr 2}}}}}{\mr +}{\mrad{\mradPr{\mdegHide1}}{\mdeg}{\me{\mr z}}}}}}\par ` +
		`\pard Object: {\object\objemb{\*\objclass Word.Document.8}{\*\objdata 0105}{\result {\rtlch Result text}}}\par}`
	b := read(t, src)
	for _, want := range []string{"Boxed words", "`$y=\\frac{1}{{x}^{2}}+\\sqrt{z}$`{=latex}", "Object: Result text"} {
		if !strings.Contains(b.Content, want) {
			t.Errorf("missing %q in\n%s", want, b.Content)
		}
	}
	if strings.Count(b.Content, "Boxed words")+strings.Count(b.Content, "Shape text") != 1 {
		t.Errorf("the text box's text twice:\n%s", b.Content)
	}
}

// EMF and WMF pictures are read; a WMF gets the placeable header a .wmf
// file starts with.
func TestReadMetafiles(t *testing.T) {
	b := read(t, `{\rtf1 {\pict\emfblip 0100000020454d46}{\pict\wmetafile8\picwgoal1440\pichgoal720 01000900}\par}`)
	if !strings.Contains(b.Content, "![](assets/image1.emf)![](assets/image2.wmf)") {
		t.Errorf("content: %q", b.Content)
	}
	w := b.Files["assets/image2.wmf"]
	if len(w) != 26 || w[0] != 0xD7 || w[10] != 0xA0 || w[11] != 0x05 || w[22] != 0x01 {
		t.Errorf("wmf % x", w)
	}
}
