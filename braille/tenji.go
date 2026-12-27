package braille

import "unicode"

// TenjiTable is Japanese six-dot braille (tenji) for kana input.
// Kanji have no tenji reading of their own: converting kanji to kana
// needs a reading dictionary (kakasi/kuromoji in helipad) and is out
// of scope for InQuire, where the author writes kana (or a lang=ja
// span already in kana). Kanji in the input are warned about and
// written as dots 26, never silently dropped.
var TenjiTable = &Table{
	Code: "ja-tenji", Name: "日本語 点字 (tenji, kana)",
	Caps: "6", Num: "3456", DecimalSep: '.',
}

// kanaCells maps hiragana to tenji dot strings. Katakana are folded
// to hiragana first (tenji does not distinguish them).
var kanaCells = map[rune]string{
	'あ': "1", 'い': "12", 'う': "14", 'え': "124", 'お': "24",
	'か': "16", 'き': "126", 'く': "146", 'け': "1246", 'こ': "246",
	'さ': "156", 'し': "1256", 'す': "1456", 'せ': "12456", 'そ': "2456",
	'た': "135", 'ち': "1235", 'つ': "1345", 'て': "12345", 'と': "2345",
	'な': "13", 'に': "123", 'ぬ': "134", 'ね': "1234", 'の': "234",
	'は': "136", 'ひ': "1236", 'ふ': "1346", 'へ': "12346", 'ほ': "2346",
	'ま': "1356", 'み': "12356", 'む': "13456", 'め': "123456", 'も': "23456",
	'や': "34", 'ゆ': "346", 'よ': "3456",
	'ら': "15", 'り': "125", 'る': "145", 'れ': "1245", 'ろ': "245",
	'わ': "3", 'ゐ': "23", 'ゑ': "235", 'を': "35", 'ん': "356",
	'っ': "2", 'ー': "25",
	'。': "256", '、': "56", '？': "26", '！': "235", '?': "26", '!': "235",
	'「': "36", '」': "36", '（': "2356", '）': "2356", '(': "2356", ')': "2356",
	'・': "2", ' ': "0",
}

// Voiced (dakuten) and p-sound (handakuten) kana are a prefix cell
// plus the clear kana: が = ⠐⠡, ぱ = ⠠⠥.
var dakuten = map[rune]rune{
	'が': 'か', 'ぎ': 'き', 'ぐ': 'く', 'げ': 'け', 'ご': 'こ',
	'ざ': 'さ', 'じ': 'し', 'ず': 'す', 'ぜ': 'せ', 'ぞ': 'そ',
	'だ': 'た', 'ぢ': 'ち', 'づ': 'つ', 'で': 'て', 'ど': 'と',
	'ば': 'は', 'び': 'ひ', 'ぶ': 'ふ', 'べ': 'へ', 'ぼ': 'ほ',
	'ゔ': 'う',
}

var handakuten = map[rune]rune{
	'ぱ': 'は', 'ぴ': 'ひ', 'ぷ': 'ふ', 'ぺ': 'へ', 'ぽ': 'ほ',
}

// Yoon (contracted sounds): きゃ = yoon prefix ⠈ + か-row a-cell, etc.
// The base is the i-column kana; the small ya/yu/yo chooses a/u/o.
var yoonBase = map[rune]rune{ // small kana -> vowel kana of its row cell
	'ゃ': 'あ', 'ゅ': 'う', 'ょ': 'お',
}

func foldKatakana(r rune) rune {
	if r >= 'ァ' && r <= 'ヶ' {
		return r - 0x60
	}
	return r
}

func (tr *Translator) translateTenji(text string) Cells {
	runes := []rune(text)
	var out Cells
	inNumber := false
	for i := 0; i < len(runes); i++ {
		r := foldKatakana(runes[i])
		// Yoon: i-column kana + small ya/yu/yo.
		if i+1 < len(runes) {
			small := foldKatakana(runes[i+1])
			if vowel, ok := yoonBase[small]; ok {
				if base, ok2 := yoonCell(r, vowel); ok2 {
					out = append(out, base...)
					i++
					inNumber = false
					continue
				}
			}
		}
		if unicode.IsDigit(r) {
			if !inNumber {
				out = append(out, ParseDots("3456"))
				inNumber = true
			}
			out = append(out, ParseDots(digitCells[r]))
			continue
		}
		inNumber = false
		if clear, ok := dakuten[r]; ok {
			out = append(out, ParseDots("5"), ParseDots(kanaCells[clear]))
			continue
		}
		if clear, ok := handakuten[r]; ok {
			out = append(out, ParseDots("6"), ParseDots(kanaCells[clear]))
			continue
		}
		if d, ok := kanaCells[r]; ok {
			out = append(out, ParseDots(d))
			continue
		}
		// Small vowels: prefix dots 56 + vowel cell (ぁ = ⠰⠁).
		if v, ok := map[rune]rune{'ぁ': 'あ', 'ぃ': 'い', 'ぅ': 'う', 'ぇ': 'え', 'ぉ': 'お'}[r]; ok {
			out = append(out, ParseDots("56"), ParseDots(kanaCells[v]))
			continue
		}
		if unicode.IsSpace(r) {
			out = append(out, 0)
			continue
		}
		// Latin letters: foreign-letter sign (dots 56) once per run
		// is the full rule; the prototype signs each letter's run
		// start only when preceded by kana/space — simplified to a
		// sign before the first Latin letter of a word.
		if r < 128 && unicode.IsLetter(r) {
			if i == 0 || !unicode.IsLetter(foldKatakana(runes[i-1])) || foldKatakana(runes[i-1]) >= 128 {
				out = append(out, ParseDots("56"))
			}
			if unicode.IsUpper(r) {
				out = append(out, ParseDots("6"))
			}
			out = append(out, ParseDots(latin()[unicode.ToLower(r)]))
			continue
		}
		tr.warn(runes[i]) // kanji land here: warned, not dropped
		out = append(out, ParseDots("26"))
	}
	return out
}

// yoonCell builds a contracted sound: prefix (yoon ⠈ dots 4, plus
// dakuten/handakuten combined prefixes ⠘ 45 / ⠨ 46) + the row's
// a/u/o cell.
func yoonCell(base, vowel rune) (Cells, bool) {
	// Map i-column kana to its row's a-column kana.
	rows := map[rune]rune{
		'き': 'か', 'し': 'さ', 'ち': 'た', 'に': 'な', 'ひ': 'は',
		'み': 'ま', 'り': 'ら',
	}
	voiced := map[rune]rune{
		'ぎ': 'か', 'じ': 'さ', 'ぢ': 'た', 'び': 'は',
	}
	pSound := map[rune]rune{'ぴ': 'は'}
	prefix := "4"
	aCol, ok := rows[base]
	if !ok {
		if aCol, ok = voiced[base]; ok {
			prefix = "45"
		} else if aCol, ok = pSound[base]; ok {
			prefix = "46"
		} else {
			return nil, false
		}
	}
	// a/u/o cell of the row: shift the a-cell's vowel dots.
	// Rows are built as consonant dots + vowel dots, so recompute:
	cell, ok := rowVowelCell(aCol, vowel)
	if !ok {
		return nil, false
	}
	return Cells{ParseDots(prefix), cell}, true
}

func rowVowelCell(aCol, vowel rune) (Cell, bool) {
	// Vowel dot sets: a=1, u=14, o=24 (i=12, e=124 unused here).
	vowelDots := map[rune]string{'あ': "1", 'う': "14", 'お': "24"}
	vd, ok := vowelDots[vowel]
	if !ok {
		return 0, false
	}
	aCell := ParseDots(kanaCells[aCol])
	// Consonant dots are the a-cell minus vowel-a dot 1... except
	// rows where dot 1 is consonantal too; use explicit row table.
	cons := map[rune]string{
		'か': "6", 'さ': "56", 'た': "35", 'な': "3", 'は': "36",
		'ま': "356", 'ら': "5",
	}
	cd, ok := cons[aCol]
	if !ok {
		_ = aCell
		return 0, false
	}
	return ParseDots(cd) | ParseDots(vd), true
}
