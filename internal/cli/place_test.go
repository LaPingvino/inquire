package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/internal/office"
)

// TestMergeByPlace: the filler workbook filled from the filled one's
// PDF, made by InQuire and by LibreOffice (other fonts, other line and
// page breaks, a tagged PDF with its leaders as artifacts), gives the
// filled workbook's text.
func TestMergeByPlace(t *testing.T) {
	tdir := "../../testdata/templates/"
	dir := t.TempDir()
	want := filepath.Join(dir, "want.txt")
	if _, e, code := run(t, "", "convert", tdir+"workbook-filled.docx", want); code != 0 {
		t.Fatal(e)
	}
	wantText, _ := os.ReadFile(want)
	for _, maker := range []string{"inquire", "soffice"} {
		out := filepath.Join(dir, maker+".docx")
		rep, e, code := run(t, "", "merge", tdir+"workbook-filled."+maker+".pdf", "--like", tdir+"workbook-sample.docx", "--by", "place", "-o", out)
		if code != 0 {
			t.Fatalf("%s: %s", maker, e)
		}
		got := filepath.Join(dir, maker+".txt")
		if _, e, code := run(t, "", "convert", out, got); code != 0 {
			t.Fatal(e)
		}
		gotText, _ := os.ReadFile(got)
		if string(gotText) != string(wantText) {
			t.Errorf("%s: the text filled by place:\n%s\nwant:\n%s\nreport:\n%s", maker, gotText, wantText, rep)
		}
		for _, w := range []string{"from the PDF, by place", "p4           ← 6 lines"} {
			if !strings.Contains(rep, w) {
				t.Errorf("%s: no %q in the report:\n%s", maker, w, rep)
			}
		}
		if strings.Contains(rep, "dropped") || strings.Contains(rep, "line in no slot") || strings.Contains(rep, "lines in no slot") {
			t.Errorf("%s: the PDF's text lost:\n%s", maker, rep)
		}
	}
	// both PDFs have the running head the header slot takes (InQuire's
	// since it reads DOCX headers)
	rep, _, _ := run(t, "", "merge", tdir+"workbook-filled.inquire.pdf", "--like", tdir+"workbook-sample.docx", "--by", "place", "-o",
		filepath.Join(dir, "x.docx"))
	if !strings.Contains(rep, "header1/p1   ← 1 line,") {
		t.Errorf("the header not filled from InQuire's PDF:\n%s", rep)
	}
}

// bodyDocx writes the certificate sample with its body's paragraphs
// replaced (its section kept): an invented sample.
func bodyDocx(t *testing.T, name string, paras ...[2]string) {
	t.Helper()
	data, err := os.ReadFile("../../testdata/templates/certificate.docx")
	if err != nil {
		t.Fatal(err)
	}
	pkg, err := office.OpenPackage(data)
	if err != nil {
		t.Fatal(err)
	}
	doc, _ := pkg.Read("word/document.xml")
	var body strings.Builder
	for _, p := range paras {
		body.WriteString("<w:p>")
		if p[0] != "" {
			body.WriteString(`<w:pPr><w:pStyle w:val="` + p[0] + `"/></w:pPr>`)
		}
		body.WriteString(`<w:r><w:t xml:space="preserve">` + p[1] + `</w:t></w:r></w:p>`)
	}
	i, j := bytes.Index(doc, []byte("<w:body>"))+len("<w:body>"), bytes.LastIndex(doc, []byte("<w:sectPr"))
	doc = append(append(append([]byte{}, doc[:i]...), body.String()...), doc[j:]...)
	var buf bytes.Buffer
	if err := pkg.Rewrite(&buf, map[string][]byte{"word/document.xml": doc}, nil); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(name, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

// An answer on a "[Write your answer here]" placeholder fills it (the
// bracket is a slot); a reference line where the sample has its own,
// other text is said to be dropped, apart from the sample's own text.
func TestMergeByPlaceDropped(t *testing.T) {
	dir := t.TempDir()
	sample := filepath.Join(dir, "sample.docx")
	lorem := "Lorem ipsum dolor sit amet, consectetur adipiscing elit, sed do eiusmod tempor incididunt ut labore et dolore magna aliqua."
	bodyDocx(t, sample, [2]string{"Heading1", "Exercise 1: Seasons"}, [2]string{"", lorem},
		[2]string{"", "Write about your favourite season."}, [2]string{"", "[Write your answer here]"},
		[2]string{"Heading1", "Exercise 2: Colours"}, [2]string{"", "Name your favourite colour."}, [2]string{"", lorem})
	filled := filepath.Join(dir, "filled.dj")
	answer := "My favourite season is autumn, when the leaves turn red and the rain comes back to the hills."
	src := "# Exercise 1: Seasons\n\nSeasons change four times a year, and each one brings its own weather to the valley.\n\n" +
		"Write about your favourite season.\n\n" + answer + "\n\n# Exercise 2: Colours\n\nDraw your best animal.\n\n" +
		"Blue is the colour of the sky and of the river that runs through the valley.\n"
	if err := os.WriteFile(filled, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	pdf := filepath.Join(dir, "filled.pdf")
	if _, e, code := run(t, "", "convert", filled, pdf); code != 0 {
		t.Fatal(e)
	}
	out := filepath.Join(dir, "out.docx")
	rep, e, code := run(t, "", "merge", pdf, "--like", sample, "--by", "place", "-o", out)
	if code != 0 {
		t.Fatal(e)
	}
	txt := filepath.Join(dir, "out.txt")
	if _, e, code := run(t, "", "convert", out, txt); code != 0 {
		t.Fatal(e)
	}
	got, _ := os.ReadFile(txt)
	if !strings.Contains(string(got), answer) || strings.Contains(string(got), "[Write your answer here]") {
		t.Errorf("the answer is not in its place:\n%s\nreport:\n%s", got, rep)
	}
	for _, w := range []string{"warning: not in the result: 1 line dropped where the sample's own text stands", "dropped, not in the result: page 1: Draw your best animal."} {
		if !strings.Contains(rep, w) {
			t.Errorf("no %q in the report:\n%s", w, rep)
		}
	}
	if strings.Contains(rep, "own text: page 1: Draw") || strings.Contains(rep, "own text: page 1: My favourite") {
		t.Errorf("dropped text said as the sample's own:\n%s", rep)
	}
}

// A source paragraph the reference PDF breaks over a page comes back
// as one paragraph; the paragraphs around it stay apart.
func TestMergeByPlaceOverPages(t *testing.T) {
	dir := t.TempDir()
	sample := filepath.Join(dir, "sample.docx")
	bodyDocx(t, sample, [2]string{"Heading1", "A long story"},
		[2]string{"", "Lorem ipsum dolor sit amet, consectetur adipiscing elit, sed do eiusmod tempor incididunt ut labore."})
	words := strings.Fields("the river runs down from the hills through fields and towns where people build bridges " +
		"and boats and mills while rain gathers in streams that join together on their way to the wide sea")
	var paras []string
	for i := range 14 {
		var p []string
		for j := range 60 + 7*(i%5) {
			p = append(p, words[(i*7+j)%len(words)])
		}
		p[0] = "Part" + string(rune('A'+i))
		paras = append(paras, strings.Join(p, " ")+".")
	}
	filled := filepath.Join(dir, "filled.dj")
	if err := os.WriteFile(filled, []byte("# A long story\n\n"+strings.Join(paras, "\n\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	pdf := filepath.Join(dir, "filled.pdf")
	if _, e, code := run(t, "", "convert", filled, pdf); code != 0 {
		t.Fatal(e)
	}
	out := filepath.Join(dir, "out.docx")
	rep, e, code := run(t, "", "merge", pdf, "--like", sample, "--by", "place", "-o", out)
	if code != 0 {
		t.Fatal(e)
	}
	if !strings.Contains(rep, "page 1,2") {
		t.Fatalf("the reference is not two pages:\n%s", rep)
	}
	txt := filepath.Join(dir, "out.txt")
	if _, e, code := run(t, "", "convert", out, txt); code != 0 {
		t.Fatal(e)
	}
	got, _ := os.ReadFile(txt)
	for _, p := range paras {
		if !strings.Contains(string(got), p) {
			t.Errorf("not one paragraph: %q\n%s", p[:30], got)
		}
	}
}

// A run of filler cut into a prompt's slot and a body's takes the PDF's
// paragraphs in order: the first to the prompt, the rest to the body.
func TestMergeByPlaceRun(t *testing.T) {
	dir := t.TempDir()
	sample := filepath.Join(dir, "sample.docx")
	lorem := "Lorem ipsum dolor sit amet, consectetur adipiscing elit, sed do eiusmod tempor incididunt ut labore et dolore magna aliqua."
	bodyDocx(t, sample, [2]string{"Heading1", "Exercise 1"}, [2]string{"", "Click here to enter a subtitle."}, [2]string{"", lorem},
		[2]string{"", lorem}, [2]string{"Heading1", "The end"})
	one := "A line about rivers."
	two := "Every river starts small, high in the hills, where the rain gathers in tiny streams that run downhill together."
	three := "By the time the water reaches the valley it has become a river wide enough for boats and bridges."
	filled := filepath.Join(dir, "filled.dj")
	if err := os.WriteFile(filled, []byte("# Exercise 1\n\n"+one+"\n\n"+two+"\n\n"+three+"\n\n# The end\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	pdf := filepath.Join(dir, "filled.pdf")
	if _, e, code := run(t, "", "convert", filled, pdf); code != 0 {
		t.Fatal(e)
	}
	out := filepath.Join(dir, "out.docx")
	rep, e, code := run(t, "", "merge", pdf, "--like", sample, "--by", "place", "-o", out)
	if code != 0 {
		t.Fatal(e)
	}
	for _, w := range []string{"p2           ← 1 line, 4 words", "p3           body      ← body \"Every river"} {
		if !strings.Contains(rep, w) {
			t.Errorf("no %q in the report:\n%s", w, rep)
		}
	}
	txt := filepath.Join(dir, "out.txt")
	if _, e, code := run(t, "", "convert", out, txt); code != 0 {
		t.Fatal(e)
	}
	if got, _ := os.ReadFile(txt); !strings.Contains(string(got), one+"\n\n"+two+"\n\n"+three) || strings.Contains(string(got), "Lorem") {
		t.Errorf("the run's text:\n%s\nreport:\n%s", got, rep)
	}
}
