//go:build !js

package sysfont

import (
	"os"
	"runtime"
	"strings"

	"golang.org/x/image/font/sfnt"
)

// Metric-compatible stand-ins: a family a document names that the
// computer lacks is printed in one drawn to the same widths, so that its
// lines break where the author's did.
var standIns = map[string][]string{
	"arial":            {"Liberation Sans", "Arimo"},
	"helvetica":        {"Liberation Sans", "Arimo"},
	"arial unicode ms": {"Liberation Sans", "Arimo"},
	"times new roman":  {"Liberation Serif", "Tinos"},
	"times":            {"Liberation Serif", "Tinos"},
	"courier new":      {"Liberation Mono", "Cousine"},
	"courier":          {"Liberation Mono", "Cousine"},
	"calibri":          {"Carlito"},
	"cambria":          {"Caladea"},
	"arial narrow":     {"Liberation Sans Narrow"},
}

// StandIns are the families printed for a family the computer lacks,
// in order.
func StandIns(name string) []string { return standIns[strings.ToLower(strings.TrimSpace(name))] }

// Family is the computer's face ("path#index") of a family in a style,
// else of its metric-compatible stand-in (StandIns); "" if it has none.
// A family is found by its name in the font folders, its style by the
// face's subfamily (Regular, Bold, Italic, Bold Italic).
func Family(name string, bold, italic bool) string {
	sys.mu.Lock()
	defer sys.mu.Unlock()
	if sys.walk == nil {
		sys.walk = folderFonts(fontDirs(runtime.GOOS, "", homeDir(), os.Getenv))
	}
	for _, fam := range append([]string{name}, StandIns(name)...) {
		if face := familyFace(sys.walk, fam, bold, italic); face != "" {
			return face
		}
	}
	return ""
}

// familyFace is the face of faces whose family is fam in the style.
func familyFace(faces []string, fam string, bold, italic bool) string {
	want := strings.ToLower(strings.TrimSpace(fam))
	if want == "" {
		return ""
	}
	var buf sfnt.Buffer
	for _, face := range faces {
		path, index := SplitFace(face)
		fams := families(path)
		if index >= len(fams) || !strings.EqualFold(fams[index], want) && !strings.EqualFold(winFamily(face, &buf), want) {
			continue
		}
		f := openFont(face)
		if f == nil {
			continue
		}
		sub, err := f.Name(&buf, sfnt.NameIDTypographicSubfamily)
		if err != nil || sub == "" {
			sub, _ = f.Name(&buf, sfnt.NameIDSubfamily)
		}
		if b, i := subStyle(sub); b == bold && i == italic {
			return face
		}
	}
	return ""
}

// winFamily is a face's family name as Windows has it (name ID 1).
func winFamily(face string, buf *sfnt.Buffer) string {
	f := openFont(face)
	if f == nil {
		return ""
	}
	n, _ := f.Name(buf, sfnt.NameIDFamily)
	return n
}

// subStyle reads a subfamily's name: bold, italic.
func subStyle(sub string) (bold, italic bool) {
	s := strings.ToLower(sub)
	return strings.Contains(s, "bold"), strings.Contains(s, "italic") || strings.Contains(s, "oblique")
}
