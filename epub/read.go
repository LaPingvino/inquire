package epub

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/url"
	"path"
	"strings"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/html"
)

type container struct {
	Rootfiles []struct {
		FullPath  string `xml:"full-path,attr"`
		MediaType string `xml:"media-type,attr"`
	} `xml:"rootfiles>rootfile"`
}

type pkg struct {
	Metadata struct {
		Title    []string `xml:"title"`
		Creator  []string `xml:"creator"`
		Language []string `xml:"language"`
		Date     []string `xml:"date"`
		Meta     []struct {
			Name    string `xml:"name,attr"`
			Content string `xml:"content,attr"`
		} `xml:"meta"`
	} `xml:"metadata"`
	Items []struct {
		ID         string `xml:"id,attr"`
		Href       string `xml:"href,attr"`
		MediaType  string `xml:"media-type,attr"`
		Properties string `xml:"properties,attr"`
	} `xml:"manifest>item"`
	Spine []struct {
		IDRef string `xml:"idref,attr"`
	} `xml:"spine>itemref"`
}

// coverID is the EPUB 2 cover's manifest id (<meta name="cover">).
func (p *pkg) coverID() string {
	for _, m := range p.Metadata.Meta {
		if m.Name == "cover" {
			return m.Content
		}
	}
	return ""
}

func hasWord(s, w string) bool {
	for _, x := range strings.Fields(s) {
		if x == w {
			return true
		}
	}
	return false
}

// Read reads an EPUB (2 or 3): its spine's pages in order as one
// document, pictures into assets/, the package's metadata into Meta.
func Read(r io.ReaderAt, size int64) (*bundle.Bundle, error) {
	open, err := opener(r, size)
	if err != nil {
		return nil, err
	}
	opfPath, p, err := packageDoc(open)
	if err != nil {
		return nil, err
	}
	im := html.NewImporter(html.ReadOptions{Asset: open})
	im.Meta = metaOf(p)

	base := path.Dir(opfPath)
	href := func(h string) string {
		if u, err := url.PathUnescape(h); err == nil {
			h = u
		}
		h, _, _ = strings.Cut(h, "#")
		if base == "." {
			return path.Clean(h)
		}
		return path.Join(base, h)
	}
	type item struct{ href, mediaType, props string }
	items := map[string]item{}
	for _, it := range p.Items {
		items[it.ID] = item{href(it.Href), it.MediaType, it.Properties}
		if hasWord(it.Properties, "cover-image") || it.ID == p.coverID() && strings.HasPrefix(it.MediaType, "image/") {
			if data, ok := open(href(it.Href)); ok { // the cover, as Write names it
				im.AddFile("cover"+path.Ext(it.Href), data)
			}
		}
		if it.MediaType == "text/css" {
			if css, ok := open(href(it.Href)); ok {
				im.AddCSS(string(css))
			}
		}
	}
	pages := 0
	for _, ref := range p.Spine {
		it, ok := items[ref.IDRef]
		if !ok || hasWord(it.props, "nav") {
			continue
		}
		page, ok := open(it.href)
		if !ok {
			return nil, fmt.Errorf("epub: spine item %s missing", it.href)
		}
		switch it.mediaType {
		case "application/xhtml+xml", "text/html":
		case "image/svg+xml": // a page that is a picture
			page = []byte(`<html><body><p><img alt="" src="` + xmlEscape(path.Base(it.href)) + `"/></p></body></html>`)
		default:
			continue
		}
		if err := im.Add(it.href, bytes.NewReader(page)); err != nil {
			return nil, err
		}
		pages++
	}
	if pages == 0 {
		return nil, errors.New("epub: no pages in the spine")
	}
	return im.Bundle()
}

func xmlEscape(s string) string {
	var b strings.Builder
	_ = xml.EscapeText(&b, []byte(s))
	return b.String()
}

// metaOf is the package's metadata.
func metaOf(p *pkg) bundle.Meta {
	var m bundle.Meta
	first := func(ss []string) string {
		if len(ss) == 0 {
			return ""
		}
		return strings.TrimSpace(ss[0])
	}
	m.Title = first(p.Metadata.Title)
	var authors []string
	for _, a := range p.Metadata.Creator {
		if a = strings.TrimSpace(a); a != "" {
			authors = append(authors, a)
		}
	}
	m.Author = strings.Join(authors, ", ")
	m.Lang = first(p.Metadata.Language)
	m.Date = first(p.Metadata.Date)
	return m
}

// opener reads the zip's files by name (any case when the exact name
// is missing).
func opener(r io.ReaderAt, size int64) (func(name string) ([]byte, bool), error) {
	z, err := zip.NewReader(r, size)
	if err != nil {
		return nil, fmt.Errorf("epub: %w", err)
	}
	files := map[string]*zip.File{}
	lower := map[string]*zip.File{}
	for _, f := range z.File {
		files[f.Name] = f
		lower[strings.ToLower(f.Name)] = f
	}
	return func(name string) ([]byte, bool) {
		f := files[name]
		if f == nil {
			f = lower[strings.ToLower(name)]
		}
		if f == nil {
			return nil, false
		}
		rc, err := f.Open()
		if err != nil {
			return nil, false
		}
		defer rc.Close()
		data, err := io.ReadAll(io.LimitReader(rc, 256<<20))
		return data, err == nil
	}, nil
}

// packageDoc finds and reads the package document (the OPF).
func packageDoc(open func(string) ([]byte, bool)) (string, *pkg, error) {
	data, ok := open("META-INF/container.xml")
	if !ok {
		return "", nil, errors.New("epub: no META-INF/container.xml")
	}
	var c container
	if err := xml.Unmarshal(data, &c); err != nil {
		return "", nil, fmt.Errorf("epub: container.xml: %w", err)
	}
	opfPath := ""
	for _, rf := range c.Rootfiles {
		if opfPath == "" || rf.MediaType == "application/oebps-package+xml" {
			opfPath = rf.FullPath
		}
	}
	if data, ok = open(opfPath); !ok {
		return "", nil, fmt.Errorf("epub: no package document %q", opfPath)
	}
	var p pkg
	if err := xml.Unmarshal(data, &p); err != nil {
		return "", nil, fmt.Errorf("epub: %s: %w", opfPath, err)
	}
	return opfPath, &p, nil
}
