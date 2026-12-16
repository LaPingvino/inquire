package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// writeDoc writes a .dj file in a fresh folder.
func writeDJ(t *testing.T, name, text string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestOutlineJSONFullText(t *testing.T) {
	long := "One two three four five six seven eight nine ten eleven twelve thirteen."
	doc := writeDJ(t, "d.dj", "# Title\n\n"+long+"\n")
	out, _, code := run(t, "", "outline", doc, "--json")
	var res struct {
		Result []struct {
			Text     string `json:"text"`
			FullText string `json:"full_text"`
		}
	}
	if code != 0 || json.Unmarshal([]byte(out), &res) != nil || len(res.Result) != 2 {
		t.Fatalf("outline --json: %s", out)
	}
	if p := res.Result[1]; !strings.HasSuffix(p.Text, "…") || p.FullText != long {
		t.Errorf("text %q, full_text %q", p.Text, p.FullText)
	}
	if out, _, _ := run(t, "", "outline", doc); strings.Contains(out, "thirteen") {
		t.Errorf("the text outline is no longer short: %s", out)
	}
}

func TestNewWritesStylesAndTemplate(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "doc")
	if _, e, code := run(t, "", "new", dir); code != 0 {
		t.Fatalf("new: %s", e)
	}
	st, err := os.ReadFile(filepath.Join(dir, "styles.toml"))
	if err != nil || !strings.Contains(string(st), "# [paragraph.Lead]") {
		t.Fatalf("styles.toml: %q %v", st, err)
	}
	if out, _, code := run(t, "", "check", dir); code != 0 || out != "ok\n" {
		t.Errorf("check of a fresh bundle: %s", out)
	}
	for _, p := range []string{filepath.Join(t.TempDir(), "tpl"), filepath.Join(t.TempDir(), "tpl.dj")} {
		if _, e, code := run(t, "", "new", "--template", p); code != 0 {
			t.Fatalf("new --template %s: %s", p, e)
		}
		if out, _, code := run(t, "", "check", p); code != 0 || out != "ok\n" {
			t.Errorf("check of the template %s: %s", p, out)
		}
		out, _, _ := run(t, "", "outline", p)
		for _, want := range []string{".Lead", "quote", "footnote"} {
			if !strings.Contains(out, want) {
				t.Errorf("template %s has no %s:\n%s", p, want, out)
			}
		}
		if _, e, code := run(t, "", "render", p, "-o", filepath.Join(t.TempDir(), "t.pdf")); code != 0 {
			t.Errorf("render of the template: %s", e)
		}
	}
}

func TestGetSection(t *testing.T) {
	text := "# Doc\n\nIntro.\n\n## A {#a}\n\nA text.\n\n- one\n- two\n\n### A1\n\nDeep.\n\n#### A1x\n\nDeeper.\n\n### A2\n\nAlso deep.\n\n## B\n\nB text.\n"
	doc := writeDJ(t, "d.dj", text)
	out, _, code := run(t, "", "get", doc, "#a", "--section")
	want := text[strings.Index(text, "## A"):strings.Index(text, "\n\n## B")] + "\n"
	if code != 0 || out != want {
		t.Errorf("--section:\n%q\nwant\n%q", out, want)
	}
	out, errOut, _ := run(t, "", "get", doc, "a", "--depth", "0")
	if out != "## A {#a}\n\nA text.\n\n- one\n- two\n" || !strings.Contains(errOut, "#a1") {
		t.Errorf("--depth 0: %q / %q", out, errOut)
	}
	out, _, _ = run(t, "", "get", doc, "a", "--depth", "1", "--json")
	var res struct {
		Result struct {
			Source  string
			Blocks  []string
			Omitted []string
		}
	}
	if err := json.Unmarshal([]byte(out), &res); err != nil {
		t.Fatal(err)
	}
	r := res.Result
	if strings.Contains(r.Source, "Deeper.") || !strings.Contains(r.Source, "### A2\n\nAlso deep.") ||
		len(r.Omitted) != 1 || r.Omitted[0] != "#a1x" || len(r.Blocks) != 7 {
		t.Errorf("--depth 1: %+v", r)
	}
}

func TestInsertReportsAddresses(t *testing.T) {
	doc := writeDJ(t, "d.dj", "## Summary {#summary}\n\n{#summary-text}\nWe propose a pilot.\n\nA second paragraph.\n\n| a | b |\n|---|---|\n| 1 | 2 |\n")
	out, errOut, code := run(t, "Inserted.", "insert", doc, "--after", "#summary-text")
	if code != 0 || !strings.Contains(out, "written #summary/2") || !strings.Contains(out, "moved   #summary/3 → #summary/4") {
		t.Errorf("insert: %q %q", out, errOut)
	}
	if strings.Contains(errOut, "positional") {
		t.Errorf("an id address warned: %s", errOut)
	}
	// a positional address warns, on stderr and in --json
	_, errOut, _ = run(t, "", "delete", doc, "summary/2")
	if !strings.Contains(errOut, "positional address") {
		t.Errorf("no warning: %q", errOut)
	}
	out, _, _ = run(t, "Pinned.", "insert", doc, "--before", "summary/2", "--pin", "--json")
	var res struct {
		Result struct {
			Warnings []string
			Effect   struct{ Written []string }
		}
	}
	if err := json.Unmarshal([]byte(out), &res); err != nil {
		t.Fatal(err)
	}
	if len(res.Result.Warnings) != 1 || len(res.Result.Effect.Written) != 1 || !strings.HasPrefix(res.Result.Effect.Written[0], "#para-") {
		t.Errorf("insert --pin --json: %s", out)
	}
	// the pinned id is made from the text: the same text gets the same id
	src, _ := os.ReadFile(doc)
	if !strings.Contains(string(src), "{"+res.Result.Effect.Written[0]+"}\nPinned.") {
		t.Errorf("pinned: %s", src)
	}
	// apply: per-step positional flag and written addresses
	out, _, _ = run(t, `[{"op":"insert","after":"#summary/1","text":"Batch."},{"op":"delete","at":"#summary-text"}]`, "apply", doc, "-", "--json")
	var ar struct {
		Result struct {
			Steps []struct {
				Positional bool
				Written    []string
			}
			Warnings []string
		}
	}
	if err := json.Unmarshal([]byte(out), &ar); err != nil {
		t.Fatal(err)
	}
	if s := ar.Result.Steps; len(s) != 2 || !s[0].Positional || s[1].Positional || len(s[0].Written) != 1 || len(ar.Result.Warnings) != 1 {
		t.Errorf("apply --json: %s", out)
	}
}

// longText is n paragraphs of flowing text.
func longText(n int) string {
	var b strings.Builder
	for i := range n {
		b.WriteString("## Section " + strings.Repeat("I", i%5+1) + "\n\n")
		b.WriteString(strings.Repeat("Plain flowing text that goes on and on, page after page. ", 47) + "\n\n")
	}
	return b.String()
}

func TestCheckNoOverflowForPagination(t *testing.T) {
	doc := writeDJ(t, "long.dj", "# Long\n\n"+longText(40))
	out, _, code := run(t, "", "check", doc)
	if code != 0 || strings.Contains(out, "overflow") {
		t.Errorf("a long flowing document: %s", out)
	}
	// frames of a flow chained page after page are not overflow either
	framed := "+++\n[layout.master.Two]\nframes = [\n" +
		"  { name = \"left\", x = \"2cm\", y = \"2cm\", w = \"8cm\", h = \"25cm\", flow = \"main\" },\n" +
		"  { name = \"right\", x = \"11cm\", y = \"2cm\", w = \"8cm\", h = \"25cm\", flow = \"main\" },\n" +
		"  { name = \"foot\", x = \"2cm\", y = \"28cm\", w = \"17cm\", h = \"1cm\", text = \"{{title}} {{page}}/{{pages}}\" },\n]\n" +
		"[[layout.sequence]]\nmaster = \"Two\"\n+++\n# Framed\n\n" + longText(20)
	doc = writeDJ(t, "framed.dj", framed)
	if out, _, _ := run(t, "", "check", doc); strings.Contains(out, "overflow") {
		t.Errorf("frames in a flow: %s", out)
	}
	// a running foot longer than its frame is overflow
	cut := strings.Replace(framed, "{{title}} {{page}}/{{pages}}", strings.Repeat("A running foot far too long for its frame. ", 12), 1)
	doc = writeDJ(t, "cut.dj", cut)
	if out, _, _ := run(t, "", "check", doc); !strings.Contains(out, "warning overflow page 1: the text of a frame") {
		t.Errorf("a fixed frame too small: %s", out)
	}
	// a slide too full is overflow
	slides := "+++\n[meta]\nkind = \"slides\"\n+++\n# Deck\n\n## Full\n\n" + strings.Repeat("- a point that takes its line on the slide\n", 30)
	doc = writeDJ(t, "deck.dj", slides)
	if out, _, _ := run(t, "", "check", doc); !strings.Contains(out, "warning overflow slide 2") {
		t.Errorf("a full slide: %s", out)
	}
}

func TestRenderReportAndFit(t *testing.T) {
	doc := writeDJ(t, "long.dj", "# Long {#top}\n\n"+longText(12))
	pdf := filepath.Join(t.TempDir(), "o.pdf")
	out, _, code := run(t, "", "render", doc, "-o", pdf, "--report")
	if code != 0 || !strings.Contains(out, "page 1   starts #top") || !strings.Contains(out, "continues #section-") {
		t.Errorf("--report:\n%s", out)
	}
	out, _, code = run(t, "", "render", doc, "-o", pdf, "--fit", "1", "--json")
	var res struct {
		Result struct {
			Pages      int
			Words      int
			PageReport []struct {
				Page  int
				First string
			} `json:"page_report"`
			Fit struct {
				Fits    bool
				Over    float64 `json:"over_pt"`
				CutMin  int     `json:"cut_lines_min"`
				CutMax  int     `json:"cut_lines_max"`
				Message string
			}
		}
	}
	if err := json.Unmarshal([]byte(out), &res); err != nil {
		t.Fatal(err, out)
	}
	r := res.Result
	if code != 1 || r.Fit.Fits || r.Fit.Over <= 0 || r.Fit.CutMin < 1 || r.Fit.CutMax < r.Fit.CutMin || r.Pages < 2 ||
		len(r.PageReport) != r.Pages || r.PageReport[0].First != "#top" || r.Words < 1000 {
		t.Errorf("--fit 1: code %d %s", code, out)
	}
	if _, _, code = run(t, "", "render", doc, "-o", pdf, "--fit", "20"); code != 0 {
		t.Errorf("--fit 20 failed")
	}
}

func TestCheckCitations(t *testing.T) {
	doc := writeDJ(t, "c.dj", "+++\n[meta]\nbibliography = \"refs.bib\"\n+++\n# C\n\nSee [@known] and [@unknown].\n")
	out, _, code := run(t, "", "check", doc)
	if code != 1 || !strings.Contains(out, "error bibliography") {
		t.Errorf("a missing bibliography: %d %s", code, out)
	}
	if err := os.WriteFile(filepath.Join(filepath.Dir(doc), "refs.bib"), []byte("@book{known, title={K}, author={A, B}, year={2000}}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out, _, code = run(t, "", "check", doc)
	if code != 0 || !strings.Contains(out, "warning unknown_citation #c/1: [@unknown]") || !strings.Contains(out, "(did you mean [@known]?)") || strings.Contains(out, "unused_reference") {
		t.Errorf("an unknown key: %d %s", code, out)
	}
	doc = writeDJ(t, "n.dj", "# N\n\nSee [@nobody]; mail me@example.org.\n")
	if out, _, _ := run(t, "", "check", doc); !strings.Contains(out, "has no bibliography") || strings.Contains(out, "example") {
		t.Errorf("no bibliography: %s", out)
	}
}

// A page ended by a page break reports its text and room too.
func TestReportAfterPageBreak(t *testing.T) {
	doc := writeDJ(t, "pb.dj", "# One {#one}\n\nA line.\n\n{.PageBreak}\n# Two {#two}\n\nAnother line.\n\n{page-break-before=true #three}\nThird.\n")
	out, _, code := run(t, "", "render", doc, "-o", filepath.Join(t.TempDir(), "o.pdf"), "--json")
	var res struct {
		Result struct {
			PageReport []struct {
				Page  int
				First string
				Used  float64 `json:"used_pt"`
				Free  float64 `json:"free_pt"`
			} `json:"page_report"`
		}
	}
	if err := json.Unmarshal([]byte(out), &res); err != nil || code != 0 {
		t.Fatal(err, out)
	}
	pr := res.Result.PageReport
	if len(pr) != 3 {
		t.Fatalf("%d pages: %s", len(pr), out)
	}
	for i, want := range []string{"#one", "#two", "#three"} {
		if pr[i].First != want || pr[i].Used <= 0 || pr[i].Free < 500 {
			t.Errorf("page %d: %+v", i+1, pr[i])
		}
	}
}

func TestFreshDeckChecksOK(t *testing.T) {
	deck := filepath.Join(t.TempDir(), "talk.dj")
	if _, e, code := run(t, "", "new", "--slides", deck); code != 0 {
		t.Fatal(e)
	}
	if out, _, code := run(t, "", "check", deck); code != 0 || out != "ok\n" {
		t.Errorf("a fresh deck: %s", out)
	}
}

// render -o x.pdf --png N wrote PNG bytes to x.pdf; it refuses that now,
// and -o x.png still works.
func TestRenderPNGNamedPDF(t *testing.T) {
	dir := t.TempDir()
	doc := filepath.Join(dir, "d.dj")
	if err := os.WriteFile(doc, []byte("# Title\n\nText.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	pdf := filepath.Join(dir, "out.pdf")
	if _, stderr, code := run(t, "", "render", doc, "-o", pdf, "--png", "1"); code == 0 || !strings.Contains(stderr, ".png") {
		t.Errorf("-o .pdf with --png: code %d, %q", code, stderr)
	}
	if _, err := os.Stat(pdf); err == nil {
		t.Errorf("%s written", pdf)
	}
	png := filepath.Join(dir, "out.png")
	if _, stderr, code := run(t, "", "render", doc, "-o", png, "--png", "1"); code != 0 {
		t.Fatalf("-o .png: %d %s", code, stderr)
	}
	if b, _ := os.ReadFile(png); len(b) < 8 || string(b[1:4]) != "PNG" {
		t.Errorf("not a PNG")
	}
}
