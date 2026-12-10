package ooxml

import "testing"

func TestSetDC(t *testing.T) {
	const head = `<cp:coreProperties xmlns:dc="http://purl.org/dc/elements/1.1/">`
	for _, c := range []struct{ in, want string }{
		{head + `<dc:title>Old</dc:title><dc:language>en</dc:language></cp:coreProperties>`,
			head + `<dc:title>A &amp; B</dc:title><dc:language>en</dc:language></cp:coreProperties>`},
		{head + `<dc:title/></cp:coreProperties>`, head + `<dc:title>A &amp; B</dc:title></cp:coreProperties>`},
		{head + `</cp:coreProperties>`, head + `<dc:title>A &amp; B</dc:title></cp:coreProperties>`},
	} {
		if got := setDC(c.in, "title", "A & B"); got != c.want {
			t.Errorf("%s:\ngot  %s\nwant %s", c.in, got, c.want)
		}
	}
}

func TestSetDefaultLang(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{`<w:docDefaults><w:rPrDefault><w:rPr><w:sz w:val="24"/><w:lang w:val="en-GB" w:eastAsia="ja"/></w:rPr></w:rPrDefault>`,
			`<w:docDefaults><w:rPrDefault><w:rPr><w:sz w:val="24"/><w:lang w:val="pt" w:eastAsia="ja"/></w:rPr></w:rPrDefault>`},
		{`<w:docDefaults><w:rPrDefault><w:rPr><w:sz w:val="24"/></w:rPr></w:rPrDefault>`,
			`<w:docDefaults><w:rPrDefault><w:rPr><w:sz w:val="24"/><w:lang w:val="pt"/></w:rPr></w:rPrDefault>`},
		{`<w:styles/>`, `<w:styles/>`},
	} {
		if got := setDefaultLang(c.in, "pt"); got != c.want {
			t.Errorf("%s:\ngot  %s\nwant %s", c.in, got, c.want)
		}
	}
}
