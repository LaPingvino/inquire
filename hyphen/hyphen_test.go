package hyphen

import "testing"

func TestHyphenate(t *testing.T) {
	for _, c := range []struct{ lang, word, want string }{
		{"eo", "profetaĵoj", "pro-fe-t-aĵoj"}, // (at the syllables and the suffix -aĵ-)
		{"eo", "komprenas", "kom-pre-nas"},
		{"eo", "Kitáb", "Kitáb"}, // á: not an Esperanto letter
		{"en", "hyphenation", "hy-phen-ation"},
		{"en-US", "table", "ta-ble"}, // an exception
		{"en", "a", "a"},
		{"de", "Silbentrennung", "Sil-ben-tren-nung"},
		{"nl", "aandachtstrekker", "aan-dachts-trek-ker"},
		{"pt-BR", "software", "soft-ware"},
	} {
		h := For(c.lang)
		if h == nil {
			t.Fatalf("%s: no patterns", c.lang)
		}
		if got := h.Hyphenate(c.word); got != c.want {
			t.Errorf("%s %s: %s, want %s", c.lang, c.word, got, c.want)
		}
	}
}

func TestLanguages(t *testing.T) {
	for _, l := range Languages() {
		if For(l) == nil {
			t.Errorf("%s: listed, no patterns", l)
		}
	}
	for _, l := range []string{"es-MX", "fr_CA", "en-GB", "it"} {
		if !Has(l) {
			t.Errorf("%s: no patterns", l)
		}
	}
	if Has("tok") || For("") != nil {
		t.Error("a language without patterns has some")
	}
	if Notice() == "" {
		t.Error("no notice")
	}
}
