package biblio

import (
	"strings"
	"testing"

	"github.com/LaPingvino/inquire/bundle"
	"github.com/LaPingvino/inquire/model"
)

const legalBib = `@book{CPC,
  title = {Código de Processo Civil},
  publisher = {Imprensa Nacional},
  year = {2013}
}
@book{CRP,
  title = {Constituição da República Portuguesa},
  year = {1976}
}
@book{cpc2,
  title = {Codigo de Processo Civil},
  year = {2013}
}
@misc{orphan,
  title = {Nunca Citado}
}
@misc{bare,
}
`

func legalBundle(t *testing.T, meta, body string) *bundle.Bundle {
	t.Helper()
	b, err := bundle.Parse("+++\n[meta]\n" + meta + "\n+++\n" + body)
	if err != nil {
		t.Fatal(err)
	}
	if b.Files == nil {
		b.Files = map[string][]byte{}
	}
	b.Files["refs.bib"] = []byte(legalBib)
	return b
}

func plain(bs []*model.Block) string {
	var parts []string
	model.Walk(bs, func(bl, _ *model.Block) bool {
		if s := strings.TrimSpace(model.PlainText(bl.Inlines)); s != "" {
			parts = append(parts, s)
		}
		return true
	})
	return strings.Join(parts, "\n")
}

// Legal sigla, a Portuguese document: (CPC, art. 123), titles as
// written, the bibliography where the ::: {#refs} div is (front
// matter), under meta's bibliography-title, entries in meta's style.
func TestLegalSiglaBibliography(t *testing.T) {
	b := legalBundle(t, "lang = \"pt-PT\"\nbibliography = \"refs.bib\"\ncsl = \"legal-sigla\"\n"+
		"bibliography-title = \"Diplomas citados\"\nbibliography-entry-style = \"Diploma\"\n",
		"::: {#refs}\n:::\n\n# Verbete\n\nVeja-se [@CPC, art. 123] e [@CRP, art. 1].\n")
	v := View(b, Resolve, false)
	got := plain(v.Doc.Blocks)
	for _, want := range []string{"Diplomas citados", "CPC — Código de Processo Civil",
		"CRP — Constituição da República Portuguesa", "(CPC, art. 123)", "(CRP, art. 1)"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
	if strings.Index(got, "Diplomas citados") > strings.Index(got, "Verbete") {
		t.Errorf("bibliography not in front matter:\n%s", got)
	}
	styled := 0
	model.Walk(v.Doc.Blocks, func(bl, _ *model.Block) bool {
		if bl.Attr.Style() == "Diploma" {
			styled++
		}
		return true
	})
	if styled != 2 {
		t.Errorf("%d entries in Diploma style, want 2", styled)
	}
}

// Consolidation: a near key, a duplicate, an incomplete cited work
// and the uncited remainder are said.
func TestConsolidation(t *testing.T) {
	b := legalBundle(t, "lang = \"pt-PT\"\nbibliography = \"refs.bib\"\n",
		"Cita [@CPC] e [@CPD] e [@bare].\n")
	var codes []string
	var msgs string
	for _, p := range Problems(b) {
		codes = append(codes, p.Code)
		msgs += p.Message + "\n"
	}
	for _, want := range []string{"unknown_citation", "duplicate_reference", "incomplete_reference", "unused_reference"} {
		if !strings.Contains(strings.Join(codes, " "), want) {
			t.Errorf("no %s in %v\n%s", want, codes, msgs)
		}
	}
	if !strings.Contains(msgs, "did you mean [@CPC]") {
		t.Errorf("no near key:\n%s", msgs)
	}
}

// A statute, a court decision or an entry naming its authority or a
// siglum is cited by that siglum: no author or publisher is missing.
// A bare work still is.
func TestIncompleteSkipsLegalWorks(t *testing.T) {
	b, err := bundle.Parse("+++\n[meta]\nlang = \"pt\"\nbibliography = \"refs.bib\"\n+++\n" +
		"Cita [@CC], [@STJ], [@DL], [@CPP] e [@bare].\n")
	if err != nil {
		t.Fatal(err)
	}
	if b.Files == nil {
		b.Files = map[string][]byte{}
	}
	b.Files["refs.bib"] = []byte(`@legislation{CC, title = {Código Civil}, year = {1966}}
@jurisdiction{STJ, title = {Acórdão do Supremo Tribunal de Justiça}, year = {2020}}
@book{DL, title = {Decreto-Lei n.º 47344}, authority = {Governo}, year = {1966}}
@book{CPP, title = {Código de Processo Penal}, shorttitle = {CPP}, year = {1987}}
@misc{bare, title = {Sem mais}}
`)
	var got []string
	for _, p := range Problems(b) {
		if p.Code == "incomplete_reference" {
			got = append(got, p.Message)
		}
	}
	if len(got) != 1 || !strings.Contains(got[0], "@bare") {
		t.Errorf("incomplete_reference: %q, want only @bare", got)
	}
}
