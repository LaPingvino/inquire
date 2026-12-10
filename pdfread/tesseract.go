//go:build !(js && wasm)

package pdfread

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/png"
	"math"
	"os"
	"os/exec"
	"sort"
	"strconv"
	"strings"

	"golang.org/x/text/language"
)

// Tesseract is the tesseract program as OCR, for -l Language ("eng"
// if empty).
type Tesseract struct {
	Path     string
	Language string
}

// InstalledTesseract is the tesseract program if it is installed.
func InstalledTesseract() (*Tesseract, bool) {
	path, err := exec.LookPath("tesseract")
	if err != nil {
		return nil, false
	}
	return &Tesseract{Path: path}, true
}

// UseLanguage makes t read lang (a language tag: "he", "zh-Hans",
// "sr-Latn", or Tesseract's own name for it: "heb"), with English for the
// Latin in it, if its data is installed; it reports whether it is.
func (t *Tesseract) UseLanguage(lang string) bool {
	for _, code := range t.installed() {
		if code == lang || tesseractTag(code) == lang {
			t.Language = code
			if code != "eng" {
				t.Language += "+eng"
			}
			return true
		}
	}
	return false
}

// Languages are the languages t has the data for, as language tags ("he",
// "zh-Hans", "sr-Latn"): every one Tesseract can read, as a document can
// be in any language. Tesseract's vertical, historical and
// special data (osd, equ, chi_sim_vert, ita_old) are left out.
func (t *Tesseract) Languages() []string {
	seen := map[string]bool{}
	var langs []string
	for _, code := range t.installed() {
		if tag := tesseractTag(code); tag != "" && !seen[tag] {
			seen[tag] = true
			langs = append(langs, tag)
		}
	}
	sort.Strings(langs)
	return langs
}

// installed are the names of the languages whose data t has ("eng",
// "chi_sim"), as tesseract --list-langs gives them.
func (t *Tesseract) installed() []string {
	out, err := exec.Command(t.Path, "--list-langs").Output()
	if err != nil {
		return nil
	}
	var codes []string
	for _, l := range strings.Fields(string(out)) {
		// the list's heading ("List of available languages in …:")
		if strings.HasSuffix(l, ":") || strings.Contains(l, " ") {
			continue
		}
		codes = append(codes, l)
	}
	return codes
}

// tesseractTag is the language tag of Tesseract's name for a language's
// data: "heb" he, "chi_sim" zh-Hans, "srp_latn" sr-Latn, "deu_latf"
// de-Latf; "" for data that is no language to pick (osd, equ, script/…,
// vertical and historical variants).
func tesseractTag(code string) string {
	switch code {
	case "chi_sim":
		return "zh-Hans"
	case "chi_tra":
		return "zh-Hant"
	case "osd", "equ":
		return ""
	}
	if strings.Contains(code, "/") || strings.HasSuffix(code, "_vert") || strings.HasSuffix(code, "_old") {
		return ""
	}
	base, script, _ := strings.Cut(code, "_")
	b, err := language.ParseBase(base)
	if err != nil {
		return ""
	}
	tag := b.String()
	if script != "" {
		s, err := language.ParseScript(script)
		if err != nil {
			return ""
		}
		tag += "-" + s.String()
	}
	// canonical: he, not the deprecated iw
	return language.Make(tag).String()
}

func (t *Tesseract) HOCR(ctx context.Context, img image.Image) (string, error) {
	return t.HOCRAt(ctx, img, 0)
}

// HOCRAt is HOCR of an image of dpi pixels per inch (0: not known).
func (t *Tesseract) HOCRAt(ctx context.Context, img image.Image, dpi float64) (string, error) {
	data, err := pngOf(img)
	if err != nil {
		return "", err
	}
	lang := t.Language
	if lang == "" {
		lang = "eng"
	}
	args := []string{"stdin", "stdout", "-l", lang}
	if dpi > 0 {
		args = append(args, "--dpi", strconv.Itoa(int(math.Round(dpi))))
	}
	cmd := exec.CommandContext(ctx, t.Path, append(args, "hocr")...)
	// one thread: tesseract's OpenMP threads wait for each other spinning,
	// and on a busy machine a page took a hundred seconds where one thread
	// takes four (unless the caller says otherwise)
	if _, set := os.LookupEnv("OMP_THREAD_LIMIT"); !set {
		cmd.Env = append(os.Environ(), "OMP_THREAD_LIMIT=1")
	}
	cmd.Stdin = bytes.NewReader(data)
	var out, errs bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errs
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("tesseract: %v: %s", err, strings.TrimSpace(errs.String()))
	}
	return out.String(), nil
}

// pngOf is an image encoded for an OCR program.
func pngOf(img image.Image) ([]byte, error) {
	var b bytes.Buffer
	err := png.Encode(&b, img)
	return b.Bytes(), err
}
