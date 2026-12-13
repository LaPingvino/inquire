//go:build !js

package sysfont

import (
	"encoding/binary"
	gofont "github.com/go-text/typesetting/font"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"golang.org/x/image/font/gofont/goregular"
)

// resetSys forgets the fonts read and the characters found, for a test
// and after it.
func resetSys(t *testing.T) {
	t.Helper()
	reset := func() {
		sys.mu.Lock()
		for _, sf := range sys.files {
			if sf != nil {
				sf.src.close()
			}
		}
		sys.files, sys.found, sys.walk, sys.regional = map[string]*sysFile{}, map[sysKey]Glyph{}, nil, map[[2]string]string{}
		sys.meta, sys.cmaps = map[string]faceMeta{}, map[string]gofont.Cmap{}
		sys.mu.Unlock()
	}
	reset()
	saved := systemFallback
	t.Cleanup(func() { systemFallback = saved; reset() })
}

// The cover takes the font with the most of the characters first, then
// the one with the most of the rest: not the first font that has some.
func TestCover(t *testing.T) {
	set := func(s string) func(rune) bool { return func(r rune) bool { return strings.ContainsRune(s, r) } }
	fonts := []func(rune) bool{
		set("ab"),     // 0: has some, first
		set("abcdef"), // 1: has the most
		set("gh"),     // 2: the rest
		set("ghi"),    // 3: more of the rest
		set(""),       // 4: none
	}
	got := cover(fonts, []rune("abcdefghiz"))
	want := map[rune]int{'a': 1, 'b': 1, 'c': 1, 'd': 1, 'e': 1, 'f': 1, 'g': 3, 'h': 3, 'i': 3}
	if !maps.Equal(got, want) {
		t.Errorf("cover %v, want %v", got, want)
	}
	// of two that have as many, the earlier
	if got := cover([]func(rune) bool{set("x"), set("x")}, []rune("x")); got['x'] != 0 {
		t.Errorf("x from %d, want the earlier font", got['x'])
	}
	if got := cover(nil, []rune("x")); len(got) != 0 {
		t.Errorf("no fonts: %v", got)
	}
}

// ttcOf is a font collection of one font file.
func ttcOf(ttf []byte) []byte {
	const shift = 16                                      // the collection's header: tag, version, count, an offset
	out := binary.BigEndian.AppendUint32(nil, 0x74746366) // 'ttcf'
	out = binary.BigEndian.AppendUint32(out, 0x00010000)
	out = binary.BigEndian.AppendUint32(out, 1)
	out = binary.BigEndian.AppendUint32(out, shift)
	f := append([]byte(nil), ttf...)
	n := int(binary.BigEndian.Uint16(f[4:]))
	for i := 0; i < n; i++ {
		rec := f[12+16*i:]
		binary.BigEndian.PutUint32(rec[8:], binary.BigEndian.Uint32(rec[8:])+shift)
	}
	return append(out, f...)
}

// The font folders of macOS, laid out in a temporary folder: the
// system's (Supplemental among them), the downloaded font assets
// (PingFang's place on recent versions), the library's and the user's;
// collections by face, names in Japanese (decomposed, as macOS keeps
// them) too, and nothing of the assets that are not fonts.
func TestFontDirsMacOS(t *testing.T) {
	root, home := t.TempDir(), t.TempDir() // before resetSys: its cleanup closes the files, then they go (Windows)
	resetSys(t)
	ttf := goregular.TTF
	ttc := ttcOf(ttf)
	files := map[string][]byte{
		root + "/System/Library/Fonts/Hiragino Sans GB.ttc":                                                      ttc,
		root + "/System/Library/Fonts/\u30d2\u30e9\u30ad\u3099\u30ce\u89d2\u30b3\u3099\u30b7\u30c3\u30af W3.ttc": ttc,
		root + "/System/Library/Fonts/Supplemental/Songti.ttc":                                                   ttc,
		root + "/System/Library/AssetsV2/com_apple_MobileAsset_Font8/0a1b2c.asset/AssetData/PingFang.ttc":        ttc,
		root + "/System/Library/AssetsV2/com_apple_MobileAsset_Font8/0a1b2c.asset/Info.plist":                    []byte("<plist/>"),
		root + "/System/Library/AssetsV2/com_apple_MobileAsset_MacSoftwareUpdate/x.asset/AssetData/NotAFont.ttf": ttf,
		root + "/Library/Fonts/Arial Unicode.ttf":                                                                ttf,
		home + "/Library/Fonts/Mine.otf":                                                                         ttf,
	}
	native := map[string][]byte{}
	for path, data := range files {
		native[filepath.FromSlash(path)] = data
	}
	files = native
	for path, data := range files {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	faces := folderFonts(fontDirs("darwin", root, home, func(string) string { return "" }))
	var want []string
	for path := range files {
		if fontFile(path) && !strings.Contains(path, "SoftwareUpdate") {
			want = append(want, path+"#0")
		}
	}
	slices.Sort(want)
	got := slices.Sorted(slices.Values(faces))
	if !slices.Equal(got, want) {
		t.Errorf("faces:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	// a glyph is read out of a collection the walk found
	systemFallback = func([]rune, bool, fallbackLang) map[rune][]string { return nil }
	sys.walk = faces
	if g := Glyphs([]rune("Ĉ"), false, ""); g['Ĉ'].Font == nil {
		t.Error("no Ĉ from the collections of the folders")
	}
}

// Windows' folders: the system's and the user's.
func TestFontDirsWindows(t *testing.T) {
	env := map[string]string{"WINDIR": `D:\Win`, "LOCALAPPDATA": `C:\Users\j\AppData\Local`}
	dirs := fontDirs("windows", "", "", func(k string) string { return env[k] })
	if len(dirs) != 2 || !strings.HasPrefix(dirs[0], `D:\Win`) || !strings.HasSuffix(dirs[0], "Fonts") ||
		!strings.Contains(dirs[1], `Microsoft\Windows\Fonts`) {
		t.Errorf("windows font folders %q", dirs)
	}
}

// The characters of the Chinese and Japanese samples, those Courier Badi
// lacks.
const zhJa = "一上下不丛个举么也了人什们你好名夫子年日月老（）。、東京症候群パリ"

// needCJKFolders skips a test when no font in the folders has Chinese and
// Japanese.
func needCJKFolders(t *testing.T) {
	t.Helper()
	systemFallback = func([]rune, bool, fallbackLang) map[rune][]string { return nil }
	if len(Glyphs([]rune(zhJa), false, "")) < len([]rune(zhJa)) {
		t.Skip("no font in this computer's font folders has Chinese and Japanese")
	}
	resetSys(t)
}

// Without fontconfig the folders are walked, and every character is
// found in some font of them: CFF outlines and collections too (Noto
// CJK's on Linux).
func TestSystemGlyphsWithoutFontconfig(t *testing.T) {
	resetSys(t)
	needCJKFolders(t)
	systemFallback = func([]rune, bool, fallbackLang) map[rune][]string { return nil }
	got := Glyphs([]rune(zhJa), false, "")
	for _, r := range zhJa {
		if got[r].Font == nil {
			t.Errorf("no font for %c", r)
		}
	}
	if b := Glyphs([]rune("一東"), true, ""); len(b) != 2 {
		t.Errorf("bold: %d of 2", len(b))
	}
}

// Fonts fontconfig ranks that lack the characters do not end the
// search: the folders are asked too. And a character is "none" only once
// every font is asked: a narrow search before does not leave the wider
// one without it (the Chinese sample's characters, missing from the
// Japanese one's PDF).
func TestRankedFontsLackingThem(t *testing.T) {
	courier := filepath.Join(t.TempDir(), "Courier.ttf") // before resetSys (Windows: closed before removed)
	resetSys(t)
	needCJKFolders(t)
	if err := os.WriteFile(courier, goregular.TTF, 0o644); err != nil {
		t.Fatal(err)
	}
	systemFallback = func(r []rune, _ bool, _ fallbackLang) map[rune][]string { return ranked(r, []string{courier + "#0"}) }
	zh := Glyphs([]rune("一上下不丛个举么"), false, "")
	ja := Glyphs([]rune("上夫子年日月老（）パリ"), false, "")
	for _, r := range "一上下不丛个举么" {
		if zh[r].Font == nil {
			t.Errorf("zh: no font for %c", r)
		}
	}
	for _, r := range "上夫子年日月老（）パリ" {
		if ja[r].Font == nil {
			t.Errorf("ja: no font for %c", r)
		}
	}
	if m := Has([]rune("ܐܠ" + "上")); !m['上'] {
		t.Error("上 missing beside characters no font has")
	}
}

// Of fonts that have as many of the characters, a regular weight's is
// taken: its name is no weight's.
func TestWeighted(t *testing.T) {
	for face, want := range map[string]bool{
		"/usr/share/fonts/noto-cjk/NotoSansCJK-Regular.ttc#2": false,
		"/usr/share/fonts/noto-cjk/NotoSansCJK-Black.ttc#2":   true,
		"/System/Library/Fonts/Hiragino Sans GB.ttc#0":        false,
		"/System/Library/Fonts/ヒラギノ角ゴシック W3.ttc#0":            false,
		"/System/Library/Fonts/ヒラギノ角ゴシック W0.ttc#0":            true,
		`C:\Windows\Fonts\msyhbd.ttc#0`:                       false,
		"/Library/Fonts/Arial Unicode.ttf#0":                  false,
	} {
		if got := weighted(face); got != want {
			t.Errorf("weighted(%q) = %v", face, got)
		}
	}
}

// Prefetch asks the system's fallback once a script and weight, not once
// a character: Font then finds each character known.
func TestPrefetchAsksOnceAScript(t *testing.T) {
	// The folder first: cleanups run last-first, so resetSys closes the
	// font file before the folder goes (Windows will not remove an open file).
	file := filepath.Join(t.TempDir(), "Go.ttf")
	resetSys(t)
	if err := os.WriteFile(file, goregular.TTF, 0o644); err != nil {
		t.Fatal(err)
	}
	calls := 0
	systemFallback = func(r []rune, _ bool, _ fallbackLang) map[rune][]string {
		calls++
		return ranked(r, []string{file + "#0"})
	}
	text := []rune("abcdefghijklmnopqrstuvwxyzαβγδεζηθικλμνξοπρστυφχψω")
	Prefetch(text, "")
	if calls != 4 { // Latin and Greek, regular and bold
		t.Errorf("the fallback asked %d times", calls)
	}
	for _, r := range text {
		if Font(r, false, "") == nil || Font(r, true, "") == nil {
			t.Errorf("no font for %c", r)
		}
	}
	if calls != 4 {
		t.Errorf("the fallback asked %d times after Prefetch", calls)
	}
	if g := byScript([]rune("a◇α（b")); len(g) != 4 || string(g[0]) != "ab" {
		t.Errorf("groups %q", g)
	}
}

func TestStandIns(t *testing.T) {
	if s := StandIns(" Arial "); len(s) == 0 || s[0] != "Liberation Sans" {
		t.Errorf("Arial's stand-ins: %v", s)
	}
	if Family("No Such Family Anywhere", false, false) != "" {
		t.Error("a family the computer lacks has a face")
	}
}

// A computer whose emoji are in colour fonts only (findings 112 §6: the
// guide's 💡 and ⚠ in PT Serif): ⚠ is found in an outline font (Noto
// Sans Symbols 2's part, here Test Symbols); 💡 in none, though the
// system ranks the colour fonts first: a COLR font's empty base glyph
// and a CBDT font's pictures are no outline. ColourFonts names the colour
// font that has it, for the warning.
func TestColourOnlyEmoji(t *testing.T) {
	resetSys(t)
	faces := fixtures("TestColour-COLR.ttf", "TestColour-CBDT.ttf", "TestSymbols.ttf")
	sys.mu.Lock()
	sys.walk = faces
	sys.mu.Unlock()
	systemFallback = func(r []rune, _ bool, _ fallbackLang) map[rune][]string { return ranked(r, faces) }
	got := Glyphs([]rune("💡⚠📌"), false, "")
	if g := got['⚠']; g.Font == nil || filepath.Base(g.Face) != "TestSymbols.ttf#0" {
		t.Errorf("⚠: %+v, want Test Symbols's", g)
	}
	if g, ok := got['💡']; ok {
		t.Errorf("💡 taken from %s, which has no outline of it", g.Face)
	}
	colour := ColourFonts([]rune("💡📌⚠"))
	if c := colour['💡']; c.Family != "Test COLR Emoji" || c.Table != "COLR" {
		t.Errorf("💡's colour font: %+v", c)
	}
	if _, ok := colour['⚠']; ok {
		t.Error("⚠ said to be in a colour font only")
	}
	sys.mu.Lock()
	cbdt := colourIn(fixtures("TestColour-CBDT.ttf"), []rune("📌"))
	sys.mu.Unlock()
	if c := cbdt['📌']; c.Family != "Test Bitmap Emoji" || c.Table != "CBDT" {
		t.Errorf("📌 in the CBDT font: %+v", c)
	}
}
