package latex

import (
	"bytes"
	"context"
	"image"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/LaPingvino/inquire/bundle"
)

func every(t *testing.T) *bundle.Bundle {
	t.Helper()
	data, err := os.ReadFile("../markdown/testdata/every.dj")
	if err != nil {
		t.Fatal(err)
	}
	b, err := bundle.Parse(string(data) + "\n![A picture](assets/pic.png){width=50%}\n\nSee [the top](#top) and [the picture](#fig).\n")
	if err != nil {
		t.Fatal(err)
	}
	b.Meta = bundle.Meta{Title: "Every kind & more", Author: "Ana", Date: "2026"}
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewGray(image.Rect(0, 0, 4, 4))); err != nil {
		t.Fatal(err)
	}
	b.Files["assets/pic.png"] = buf.Bytes()
	return b
}

func write(t *testing.T, b *bundle.Bundle, opt Options) string {
	t.Helper()
	var buf bytes.Buffer
	if err := Write(b, &buf, opt); err != nil {
		t.Fatal(err)
	}
	return buf.String()
}

func TestWriteArticle(t *testing.T) {
	out := write(t, every(t), Options{})
	for _, want := range []string{
		"\\documentclass{article}\n",
		"\\usepackage{graphicx}\n\\usepackage[normalem]{ulem}\n\\usepackage{listings}\n\\usepackage{hyperref}\n",
		"\\title{Every kind \\& more}\n\\author{Ana}\n\\date{2026}\n",
		"\\maketitle",
		"\\section{Every kind}\\label{top}",
		"\\subsection{Lists}\\label{lists}",
		"\\emph{emph}, \\textbf{strong}, \\texttt{code}, H\\textsubscript{2}O, x\\textsuperscript{2}, \\sout{struck}",
		"\\href{https://example.org}{link}, <https://example.org>",
		"\\footnote{The note text.\n\nIts second paragraph.}",
		"5 * 3 \\_ [x] \\#1 \\$5 \\textasciitilde{} \\textasciicircum{} < \\& \\&amp; @x \\cite[p.~3]{doe99}.\\\\\nAfter",
		"\\begin{enumerate}\n\\setcounter{enumi}{2}\n\\item three",
		"\\item two\n\n\\begin{enumerate}\n\\renewcommand{\\labelenumii}{\\arabic{enumii}.}\n\\item nested a", // numbered as written, not LaTeX's (a)
		"\\begin{quote}\nA quote",
		"\\begin{lstlisting}[language=go]\nfunc main() {}\n\\end{lstlisting}",
		"\\newpage\n\n",
		"\\begin{tabular}{lr}\nName & Value \\\\\n\\hline\na | b & \\texttt{x|y} \\\\\n",
		"\\begin{figure}[htbp]\n\\centering\n\\includegraphics[width=0.5\\textwidth]{assets/pic.png}\n\\caption{A picture}\n",
		"\\hyperref[top]{the top}",
		"\\end{document}\n",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in\n%s", want, out)
		}
	}
	for _, bad := range []string{"<div>raw</div>", "[^n1]", "The note text.\n\nIts second paragraph.\n\n\\end"} {
		if strings.Contains(out, bad) {
			t.Errorf("has %q", bad)
		}
	}
	if r := write(t, every(t), Options{Class: "report"}); !strings.Contains(r, "\\documentclass{report}") || !strings.Contains(r, "\\chapter{Every kind}") {
		t.Error("report: no chapter")
	}
}

func TestChanges(t *testing.T) {
	b, err := bundle.Parse("Keep {++added++}{--gone--} text{>>a remark<<}.\n")
	if err != nil {
		t.Fatal(err)
	}
	if out := write(t, b, Options{}); !strings.Contains(out, "Keep added text.") {
		t.Errorf("accepted:\n%s", out)
	}
	if out := write(t, b, Options{ShowChanges: true}); !strings.Contains(out, "\\uline{added}\\sout{gone}") || !strings.Contains(out, "\\marginpar") {
		t.Errorf("shown:\n%s", out)
	}
}

// pdflatex makes a PDF of what is written.
func TestPdflatexCompiles(t *testing.T) {
	if _, err := exec.LookPath("pdflatex"); err != nil {
		t.Skip("no pdflatex")
	}
	b := every(t)
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "assets"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "assets", "pic.png"), b.Files["assets/pic.png"], 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "doc.tex"), []byte(write(t, b, Options{ShowChanges: true})), 0o644); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, "pdflatex", "-interaction=nonstopmode", "-halt-on-error", "doc.tex")
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("pdflatex: %v\n%s", err, out)
	}
	if _, err := os.Stat(filepath.Join(dir, "doc.pdf")); err != nil {
		t.Fatal(err)
	}
}
