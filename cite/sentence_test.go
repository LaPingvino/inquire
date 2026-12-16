package cite

import "testing"

// text-case="sentence" as citeproc-js sets it: capitalize the first
// letter, never lowercase a mixed-case title; only a title in capitals
// throughout is lowercased after its first letter.
func TestSentenceText(t *testing.T) {
	for in, want := range map[string]string{
		"código de Processo Civil": "Código de Processo Civil",
		"Die Deutsche Sprache":     "Die Deutsche Sprache",
		"the DNA of iPhone users":  "The DNA of iPhone users",
		"CÓDIGO CIVIL":             "Código civil",
		"":                         "",
	} {
		if got := sentenceText(in); got != want {
			t.Errorf("sentenceText(%q) = %q, want %q", in, got, want)
		}
	}
}
