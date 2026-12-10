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
