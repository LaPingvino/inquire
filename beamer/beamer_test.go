package beamer

import (
	"os"
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/djot"
	"github.com/LaPingvino/inquire/slides"
)

func load(t *testing.T) *bundle.Bundle {
	t.Helper()
	b, err := ImportFile("testdata/talk.tex")
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestImport(t *testing.T) {
	b := load(t)
	if again := djot.Write(djot.Parse(b.Content).Blocks); again != b.Content {
		t.Errorf("not a fixed point:\n%s\n---\n%s", b.Content, again)
	}
	if b.Meta.Title != "Pilot plan" || b.Meta.Author != "Ana Souza" || b.Meta.SlideLevel != 2 || b.Meta.Kind != "slides" {
		t.Errorf("meta %+v", b.Meta)
	}
	for _, want := range []string{
		"# Pilot _plan_ {master=Title}\n\n{.Subtitle}\nSix weeks\n\nAna Souza · December 2026\n",
		"# Why\n",
		"## Why a pilot {fragile=true}\n\n{.incremental}\n- Six *weeks*, 50% of the cost\n- Two _teams_ [only]{.alert}\n  - nested",
		". . .\n\nSee [the site](https://example.org/a_b) and [https://x.org](https://x.org).[^fn1]",
		"::: notes\nStress that the review is built in.\n:::",
		"::: columns\n::: column {width=\"0.5\\\\textwidth\"}\nLeft `$x^2$`{=latex} text\n:::",
		"![](cost.png){width=\"0.8\\\\textwidth\"}",
		"{outside=slide}\n```=latex\n\\appendix\n```",
		"::: block {title=Remember}\nA block.\n:::",
		"```go\nfmt.Println(\"hi\")\n```",
		"```=latex\n\\begin{tikzpicture}\n\\draw (0,0) -- (1,1);\n\\end{tikzpicture}\n\\vspace{1em}\n```",
		"| a | b |\n|---|--:|\n| 1 | 2 |",
		"* * *\n\nUntitled frame with `\\LaTeX{}`{=latex} and \u00a0 `\\today`{=latex}.",
		"[^fn1]: A note.",
	} {
		if !strings.Contains(b.Content, want) {
			t.Errorf("missing %q", want)
		}
	}
	ss := slides.Split(b)
	var titles []string
	for _, s := range ss {
		titles = append(titles, s.Master+":"+s.TitleText())
	}
	if got := strings.Join(titles, " | "); got != "Title:Pilot plan | Section:Why | Content:Why a pilot | Content:Columns | Content:Code and more | Content:" {
		t.Errorf("slides %s", got)
	}
}

// Beamer in, out, in again: the same content.
func TestRoundTrip(t *testing.T) {
	b := load(t)
	out := Write(b)
	b2, err := Import(out)
	if err != nil {
		t.Fatal(err)
	}
	if b2.Content != b.Content {
		t.Errorf("round trip differs:\n--- first\n%s\n--- second\n%s", b.Content, b2.Content)
	}
	src, _ := os.ReadFile("testdata/talk.tex")
	if !strings.HasPrefix(out, string(src[:strings.Index(string(src), `\begin{document}`)])) {
		t.Error("preamble not kept")
	}
}

// A deck written in Djot comes out as stock Beamer.
func TestWriteFromDjot(t *testing.T) {
	b, err := bundle.Parse("+++\n[meta]\ntitle = \"Deck\"\nauthor = \"Ana\"\nkind = \"slides\"\n+++\n# Deck {master=Title}\n\nAna\n\n## One\n\n" +
		"{.incremental}\n- a & b\n- {-gone-} 100% _x_ → ≤\n\n::: notes\nSay *this*.\n:::\n\n## Two\n\n```python\nprint(1)\n```\n\n![Cap](assets/p.png){width=50%}\n")
	if err != nil {
		t.Fatal(err)
	}
	out := Write(b)
	for _, want := range []string{
		"\\documentclass{beamer}\n",
		"\\usepackage[normalem]{ulem}\n\\usepackage{listings}\n",
		"\\title{Deck}\n\\author{Ana}\n\\date{}\n",
		"\\begin{document}\n\n\\begin{frame}\n\\titlepage\n\\end{frame}\n\n",
		"\\begin{frame}{One}\n\\begin{itemize}[<+->]\n\\item a \\& b\n\\item \\sout{gone} 100\\% \\emph{x} \\ensuremath{\\rightarrow} \\ensuremath{\\leq}\n\\end{itemize}\n\n\\note{Say \\textbf{this}.}\n\\end{frame}",
		"\\begin{frame}[fragile]{Two}\n\\begin{lstlisting}[language=python]\nprint(1)\n\\end{lstlisting}\n\n\\includegraphics[width=0.5\\textwidth]{assets/p.png}\n\n\\end{frame}",
		"\\end{document}\n",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in\n%s", want, out)
		}
	}
	if strings.Count(out, "\\begin{frame}") != strings.Count(out, "\\end{frame}") {
		t.Error("unbalanced frames")
	}
}

func TestMathSymbolsBack(t *testing.T) {
	b, err := Import(`\begin{document}\begin{frame}{A}a \ensuremath{\rightarrow} b\end{frame}\end{document}`)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(b.Content, "a → b") {
		t.Errorf("%s", b.Content)
	}
}

// Non-ASCII text outside commands keeps its characters.
func TestNonASCII(t *testing.T) {
	b, err := Import("\\documentclass{beamer}\n\\begin{document}\n\\begin{frame}{Überblick}\n中文内容 café — ĉu?\n\\end{frame}\n\\end{document}\n")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Überblick", "中文内容 café — ĉu?"} {
		if !strings.Contains(b.Content, want) {
			t.Errorf("missing %q in\n%s", want, b.Content)
		}
	}
}

// Space at the edge of a command's argument stays between the words.
func TestArgumentEdgeSpace(t *testing.T) {
	b, err := Import("\\documentclass{beamer}\n\\begin{document}\n\\begin{frame}{T}\nThe Toolkit\\sout{ further provides} a \\textbf{home }for tools.\n\\end{frame}\n\\end{document}\n")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(b.Content, "The Toolkit {-further provides-} a *home* for tools.") {
		t.Errorf("content:\n%s", b.Content)
	}
}

// Math holding an environment stays one piece of the paragraph.
func TestMathWithEnvironment(t *testing.T) {
	m := `$y=\left\{\begin{matrix}0\\1\end{matrix}\right.$`
	b, err := Import("\\documentclass{beamer}\n\\begin{document}\n\\begin{frame}\n" + m + "\n\\end{frame}\n\\end{document}\n")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(b.Content, "`"+m+"`{=latex}") || strings.Contains(b.Content, "```") {
		t.Errorf("content:\n%s", b.Content)
	}
}

// bidi's \LR and \RL are text with a direction.
func TestDirectionCommands(t *testing.T) {
	b, err := Import("\\documentclass{beamer}\n\\begin{document}\n\\begin{frame}\nيدعم \\LR{Beamer} و\\RL{عربي}\n\n\\LR{bidi} \\LR{\\textbackslash newfontfamily}\n\\end{frame}\n\\end{document}\n")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(b.Content, `[Beamer]{dir=ltr}`) || !strings.Contains(b.Content, `[عربي]{dir=rtl}`) ||
		!strings.Contains(b.Content, "[bidi]{dir=ltr} [\\\\newfontfamily]{dir=ltr}") {
		t.Errorf("content:\n%s", b.Content)
	}
}

// Indented frames are frames.
func TestIndentedFrames(t *testing.T) {
	b, err := Import("\\documentclass{beamer}\n\\begin{document}\n\t% Intro\n\t\\begin{frame}{One}\n\t\tText\n\t\\end{frame}\n\\end{document}\n")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(b.Content, "## One") || !strings.Contains(b.Content, "\nText\n") {
		t.Errorf("content:\n%s", b.Content)
	}
}

// \hyperref and \hyperlink are links in the document, also at a line's
// start.
func TestInternalLinks(t *testing.T) {
	b, err := Import("\\documentclass{beamer}\n\\begin{document}\n\\begin{frame}\n\\hyperref[ln20]{Line 20.} Cf. \\hyperlink{sec}{there}.\n\\end{frame}\n\\end{document}\n")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(b.Content, "[Line 20.](#ln20) Cf. [there](#sec).") {
		t.Errorf("content:\n%s", b.Content)
	}
}

// What a Beamer round trip used to lose: the first heading when the deck's
// title is another, the body and notes of the title slide, internal
// links' text, and footnotes no text cites.
func TestRoundTripKeepsText(t *testing.T) {
	b, err := bundle.Parse("+++\n[meta]\ntitle = \"Deck title\"\nkind = \"slides\"\n+++\n# First heading\n\nOpening words.\n\n" +
		"::: notes\nSpeak slowly.\n:::\n\n# Second\n\nSee [the start](#first-heading) and a {--deleted[^2]--} note.\n\n" +
		"[^1]: An endnote nobody cites.\n\n[^2]: A note only a deletion cites.\n")
	if err != nil {
		t.Fatal(err)
	}
	out := Write(b)
	back, err := Import(out)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"First heading", "Opening words.", "Speak slowly.", "[the start](#first-heading)",
		"An endnote nobody cites.", "A note only a deletion cites."} {
		if !strings.Contains(back.Content, want) {
			t.Errorf("lost %q:\n%s\n--- beamer\n%s", want, back.Content, out)
		}
	}
	if n := strings.Count(back.Content, "Opening words."); n != 1 {
		t.Errorf("the first slide's text %d times:\n%s", n, back.Content)
	}
	if back.Meta.Title != "Deck title" {
		t.Errorf("title %q", back.Meta.Title)
	}

	// a title slide with more than its title: the title page alone in its
	// frame, the rest after it; read back, the notes stay on the title
	// slide
	b, _ = bundle.Parse("+++\n[meta]\nkind = \"slides\"\n+++\n# Deck\n\nAna\n\nMore words.\n\n::: notes\nWelcome.\n:::\n\n# Next\n\nText.\n")
	out = Write(b)
	if !strings.Contains(out, "\\begin{frame}\n\\titlepage\n\\end{frame}\n\n\\begin{frame}\nAna\n\nMore words.\n\n\\note{Welcome.}\n\\end{frame}") {
		t.Errorf("title frame:\n%s", out)
	}
	back, _ = Import(out)
	for _, want := range []string{"# Deck {master=Title}", "Ana", "More words.", "Welcome."} {
		if !strings.Contains(back.Content, want) {
			t.Errorf("lost %q:\n%s", want, back.Content)
		}
	}
	back, _ = Import("\\begin{document}\n\\begin{frame}\n\\titlepage\n\\note{Hi.}\n\\end{frame}\n\\end{document}\n")
	if !strings.Contains(back.Content, "{master=Title}") || !strings.Contains(back.Content, "::: notes\nHi.\n:::") {
		t.Errorf("title page with a note:\n%s", back.Content)
	}
}

// Only the metadata's author goes into \author: a title slide's first
// paragraph without one (badges, a lead) stays content, pictures and all.
func TestTitleSlideParagraphIsNotAuthor(t *testing.T) {
	b, _ := bundle.Parse("+++\n[meta]\nkind = \"slides\"\n+++\n# Deck\n\n[![Build](https://example.org/b.svg)](https://ci.example.org) Lead words.\n\n# Next\n\nText.\n")
	out := Write(b)
	if !strings.Contains(out, "\\author{}") {
		t.Errorf("an author without metadata:\n%s", out)
	}
	if !strings.Contains(out, "Lead words.") || !strings.Contains(out, "https://example.org/b.svg") {
		t.Errorf("the paragraph is lost:\n%s", out)
	}
	b, _ = bundle.Parse("+++\n[meta]\nkind = \"slides\"\nauthor = \"Ana\"\ndate = \"2026\"\n+++\n# Deck\n\nAna · 2026\n\n# Next\n\nText.\n")
	out = Write(b)
	if !strings.Contains(out, "\\author{Ana}") || strings.Contains(out, "Ana ·") {
		t.Errorf("the byline is the metadata's:\n%s", out)
	}
}

// A frame's label and \hypertarget are what \hyperlink goes to, with or
// without an overlay.
func TestLinkTargets(t *testing.T) {
	b, err := Import("\\documentclass{beamer}\n\\begin{document}\n\\begin{frame}{A}\n\\hypertarget{back}{}\\hyperlink{algo<1>}{Go}\n\\end{frame}\n" +
		"\\begin{frame}[label=algo]{B}\n\\hyperlink{back}{Return}\n\\end{frame}\n\\end{document}\n")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"[Go](#algo)", "[]{#back}", "## B {#algo", "[Return](#back)"} {
		if !strings.Contains(b.Content, want) {
			t.Errorf("missing %q in\n%s", want, b.Content)
		}
	}
}
