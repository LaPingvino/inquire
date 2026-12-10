package slots

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"path"
	"regexp"
	"strconv"
	"strings"

	"github.com/BurntSushi/toml"

	"github.com/LaPingvino/inquire/internal/office"
)

// Row is one row of a mail merge's data: field name to value.
type Row map[string]string

// ReadRows reads a mail merge's rows: CSV or TSV with a header line,
// TOML ([[rows]], or any one array of tables), JSON (an array of
// objects, or an object holding one). name's extension says which; with
// none (standard input) the text does.
func ReadRows(data []byte, name string) ([]Row, error) {
	kind := strings.TrimPrefix(strings.ToLower(path.Ext(name)), ".")
	if kind == "" || kind == "txt" {
		kind = sniffRows(data)
	}
	switch kind {
	case "csv", "tsv":
		return csvRows(data, kind == "tsv")
	case "json":
		var v any
		if err := json.Unmarshal(data, &v); err != nil {
			return nil, fmt.Errorf("rows: %w", err)
		}
		return anyRows(v)
	case "toml":
		var v map[string]any
		if _, err := toml.Decode(string(data), &v); err != nil {
			return nil, fmt.Errorf("rows: %w", err)
		}
		return anyRows(v)
	}
	return nil, fmt.Errorf("rows: %s: CSV, TSV, TOML or JSON", name)
}

func sniffRows(data []byte) string {
	t := bytes.TrimSpace(data)
	first, _, _ := bytes.Cut(t, []byte("\n"))
	switch {
	case len(t) > 0 && (t[0] == '[' && !bytes.HasPrefix(t, []byte("[[")) || t[0] == '{'):
		return "json"
	case bytes.Contains(t, []byte("[[")) || bytes.Contains(first, []byte(" = ")):
		return "toml"
	case bytes.Contains(first, []byte("\t")):
		return "tsv"
	}
	return "csv"
}

func csvRows(data []byte, tabs bool) ([]Row, error) {
	r := csv.NewReader(bytes.NewReader(bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))))
	if tabs {
		r.Comma = '\t'
		r.LazyQuotes = true
	}
	r.FieldsPerRecord = -1
	recs, err := r.ReadAll()
	if err != nil {
		return nil, fmt.Errorf("rows: %w", err)
	}
	if len(recs) == 0 {
		return nil, fmt.Errorf("rows: no header line")
	}
	head := recs[0]
	var out []Row
	for _, rec := range recs[1:] {
		row := Row{}
		for i, h := range head {
			if h = strings.TrimSpace(h); h != "" && i < len(rec) {
				row[h] = rec[i]
			}
		}
		out = append(out, row)
	}
	return out, nil
}

// anyRows are rows from decoded JSON or TOML: an array of objects, or
// an object with one such array (rows first, else the only one).
func anyRows(v any) ([]Row, error) {
	if m, ok := v.(map[string]any); ok {
		if r, ok := m["rows"]; ok {
			v = r
		} else {
			var arrays []string
			for k, x := range m {
				if isTableArray(x) {
					arrays = append(arrays, k)
				}
			}
			if len(arrays) != 1 {
				return nil, fmt.Errorf("rows: want an array of rows ([[rows]] or \"rows\": […]), found %d arrays", len(arrays))
			}
			v = m[arrays[0]]
		}
	}
	var items []any
	switch t := v.(type) {
	case []any:
		items = t
	case []map[string]any:
		for _, x := range t {
			items = append(items, x)
		}
	default:
		return nil, fmt.Errorf("rows: want an array of rows")
	}
	var out []Row
	for i, it := range items {
		m, ok := it.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("rows: row %d is not a table of fields", i+1)
		}
		row := Row{}
		flat := map[string]string{}
		flatten("", m, flat)
		for k, x := range flat {
			row[strings.TrimPrefix(k, ".")] = x
		}
		out = append(out, row)
	}
	return out, nil
}

func isTableArray(x any) bool {
	switch t := x.(type) {
	case []map[string]any:
		return true
	case []any:
		if len(t) == 0 {
			return false
		}
		_, ok := t[0].(map[string]any)
		return ok
	}
	return false
}

// unsafeName are the characters a row's value may not bring into a file
// name.
var unsafeName = regexp.MustCompile(`[/\\:*?"<>|\x00-\x1f]+`)

// OutName is a per-row output name: {{name}}, {{data.name}} and {{row}}
// (its number from 1) filled from the row, made safe for a file name.
func OutName(tmpl string, row Row, n int) string {
	return nameRE.ReplaceAllStringFunc(tmpl, func(m string) string {
		key := strings.TrimSpace(strings.Trim(m, "{}"))
		if key == "row" {
			return strconv.Itoa(n)
		}
		v := row[strings.TrimPrefix(key, "data.")]
		v = strings.TrimSpace(unsafeName.ReplaceAllString(v, "-"))
		if v == "" {
			v = strconv.Itoa(n)
		}
		return v
	})
}

// Values are a row's values as a merge's (Options.Values).
func (r Row) Values() map[string]string {
	out := map[string]string{}
	for k, v := range r {
		out[k] = v
	}
	return out
}

var (
	docPrIDRE    = regexp.MustCompile(`(<wp:docPr [^>]*?\bid=")(\d+)"`)
	bookmarkIDRE = regexp.MustCompile(`(<w:bookmark(?:Start|End) [^>]*?w:id=")(\d+)"`)
	sdtIDRE      = regexp.MustCompile(`(<w:id w:val=")(-?\d+)"`)
)

// bodyRange is where a document's body content is: from its first
// element to its own last section properties (the body's last child),
// which stay the document's; a section break inside the body is text's.
func bodyRange(doc []byte) (from, to int, err error) {
	t, err := office.Parse(doc)
	if err != nil {
		return 0, 0, err
	}
	body := t.Root().Child(w, "body")
	if body == nil {
		return 0, 0, fmt.Errorf("the document has no body")
	}
	els := body.Elements()
	if len(els) == 0 {
		end := body.End - len("</w:body>")
		return end, end, nil
	}
	from, to = els[0].Start, els[len(els)-1].End
	if last := els[len(els)-1]; last.Is(w, "sectPr") {
		to = last.Start
	}
	return from, to, nil
}

// Combine puts merged DOCX documents one after another in one, each on
// a new page: the first's package with the others' bodies added (their
// drawing, bookmark and control ids renumbered). Their headers and
// footers are the first's (said in the notes when theirs differ); a
// document that added pictures cannot be combined.
func Combine(docs [][]byte) ([]byte, []string, error) {
	if len(docs) == 0 {
		return nil, nil, fmt.Errorf("combine: nothing to combine")
	}
	first, err := office.OpenPackage(docs[0])
	if err != nil {
		return nil, nil, err
	}
	main, err := first.Read("word/document.xml")
	if err != nil {
		return nil, nil, fmt.Errorf("combine: only DOCX documents are combined: write one file per row (-o with {{name}})")
	}
	names := strings.Join(first.Names(), "\n")
	var notes []string
	var bodies strings.Builder
	differ := map[string]bool{}
	for i, d := range docs[1:] {
		p, perr := office.OpenPackage(d)
		if perr != nil {
			return nil, nil, perr
		}
		if strings.Join(p.Names(), "\n") != names {
			return nil, nil, fmt.Errorf("combine: row %d's document has parts the first has not (pictures?): "+
				"write one file per row (-o with {{name}})", i+2)
		}
		for _, n := range p.Names() {
			if n == "word/document.xml" {
				continue
			}
			a, _ := first.Read(n)
			b, _ := p.Read(n)
			if !bytes.Equal(a, b) {
				differ[n] = true
			}
		}
		doc, _ := p.Read("word/document.xml")
		from, to, berr := bodyRange(doc)
		if berr != nil {
			return nil, nil, fmt.Errorf("combine: row %d: %w", i+2, berr)
		}
		body := doc[from:to]
		off := (i + 1) * 100000
		body = renumber(docPrIDRE, body, off)
		body = renumber(bookmarkIDRE, body, off)
		body = renumber(sdtIDRE, body, off)
		bodies.WriteString(`<w:p><w:r><w:br w:type="page"/></w:r></w:p>`)
		bodies.Write(body)
	}
	for _, n := range sortedKeys(differ) {
		notes = append(notes, fmt.Sprintf("%s differs between rows: the combined document has the first row's", n))
	}
	_, at, err := bodyRange(main)
	if err != nil {
		return nil, nil, fmt.Errorf("combine: %w", err)
	}
	out := append(append(append([]byte{}, main[:at]...), bodies.String()...), main[at:]...)
	var buf bytes.Buffer
	if err := first.Rewrite(&buf, map[string][]byte{"word/document.xml": out}, nil); err != nil {
		return nil, nil, err
	}
	return buf.Bytes(), notes, nil
}

func renumber(re *regexp.Regexp, b []byte, off int) []byte {
	return re.ReplaceAllFunc(b, func(m []byte) []byte {
		sm := re.FindSubmatch(m)
		n, _ := strconv.Atoi(string(sm[2]))
		if n < 0 {
			n = -n
		}
		return []byte(string(sm[1]) + strconv.Itoa(n+off) + `"`)
	})
}
