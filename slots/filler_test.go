package slots

import (
	"strings"
	"testing"
)

func TestLorem(t *testing.T) {
	for _, s := range []string{
		"Lorem ipsum dolor sit amet, consectetur adipiscing elit.",
		"Elit adipiscing consectetur amet sit dolor ipsum lorem.", // any order
		"Lorem", "Dolor sit", "Sed do eiusmod",
		"Nam libero tempore, cum soluta nobis est eligendi optio cumque nihil impedit.",
		"Sed ut perspiciatis unde omnis iste natus error sit voluptatem accusantium doloremque laudantium.",
		"Vestibulum ante ipsum primis in faucibus orci luctus et ultrices posuere cubilia curae.",
		"— Lorem Ipsum",
	} {
		if !IsLorem(s) {
			t.Errorf("%q: not seen as Lorem Ipsum", s)
		}
	}
	for _, s := range []string{
		// real Latin: Caesar, the Vulgate, a motto
		"Gallia est omnis divisa in partes tres, quarum unam incolunt Belgae, aliam Aquitani, tertiam qui ipsorum lingua Celtae, nostra Galli appellantur.",
		"In principio erat Verbum, et Verbum erat apud Deum, et Deus erat Verbum.",
		"Veni, vidi, vici.",
		// English, and short common words
		"Every river starts small.", "Sed do", "in et ut", "Bank", "",
		"Draw a line from each word to its meaning.",
	} {
		if IsLorem(s) {
			t.Errorf("%q: taken for Lorem Ipsum", s)
		}
	}
}

func TestPrompts(t *testing.T) {
	for _, s := range []string{
		"Click here to enter text.", "Click or tap here to enter text.", "Click here to enter a title.", "Click to add title",
		"Click icon to add picture", "Tap here to enter a date.", "Type your name here", "Choose an item.", "[Type the document title]",
		"<Title>", "<Click here to enter text>",
		"Klik of tik hier om tekst in te voeren.", "Klik hier als u tekst wilt invoeren.", "Klik om titel toe te voegen", "Kies een item.",
		"Klicken oder tippen Sie hier, um Text einzugeben.", "Klicken Sie hier, um Text einzugeben.", "Titel durch Klicken hinzufügen",
		"Wählen Sie ein Element aus.",
		"Cliquez ou appuyez ici pour entrer du texte.", "Cliquez ici pour taper du texte.", "Cliquez pour ajouter un titre",
		"Haga clic o pulse aquí para escribir texto.", "Haga clic aquí para escribir texto.", "Haga clic para agregar título",
		"Clique ou toque aqui para inserir o texto.", "Clique aqui para digitar texto.", "Clique para adicionar um título",
		"Fare clic o toccare qui per immettere il testo.", "Fare clic qui per immettere testo.", "Fare clic per aggiungere un titolo",
	} {
		if !IsPrompt(s) {
			t.Errorf("%q: not seen as a prompt", s)
		}
	}
	// Word's gallery brackets, noun-first and verb-first; the
	// unbracketed short prompts
	for _, s := range []string{"[Document Title]", "[Company Name]", "[Date]", "[Name]", "[First Name] [Last Name]", "[Click here]",
		"[Click here to enter text]", "[Write your answer here]", "[Write your name]", "[Choose a file]", "[Select an item]",
		"[Your Name Here]", "[Type the document title]", "[Street Address, City, ST ZIP Code]", "[Name of Recipient]",
		"Click here", "Please click here to continue", "Enter your name", "Type your company name.", "Type here", "Enter text here."} {
		if !IsPrompt(s) {
			t.Errorf("%q: not seen as a prompt", s)
		}
	}
	for _, s := range []string{"Click the bridge to see the river.", "Draw a line from each word to its meaning.",
		"Type of river: mountain stream", "Klik is een Nederlands woord.", "A <b> tag",
		// workbook instructions, references, editors' brackets, links
		"Click here to see the results.", "Write your name on the line.", "Add the flour to the bowl.", "Enter your answer below.", "Write your answer.",
		"[1]", "[12, 13]", "[sic]", "[citation needed]", "[...]", "[…]", "[A]", "[Applause]", "[Emphasis Added]", "[Smith 2019]",
		"[the river]", "[Click here](https://example.org)", "[Name](mailto:x@example.org)", "[www.example.org]",
		"Dear [Name],", "[Your Name Here] prepared this section.", "He said it [the river] was cold.", "See note [3]."} {
		if IsPrompt(s) {
			t.Errorf("%q: taken for a prompt", s)
		}
	}
}

func TestStyleRole(t *testing.T) {
	for _, c := range []struct {
		id, name string
		outline  int
		want     string
	}{
		{"Heading1", "heading 1", 1, "heading1"}, {"Kop2", "Kop 2", 0, "heading2"}, {"berschrift3", "Überschrift 3", 0, "heading3"},
		{"Ttulo1", "Título 1", 0, "heading1"}, {"Titel", "Titel", 0, "title"}, {"Citaat", "Citaat", 0, "quote"},
		{"Bijschrift", "Bijschrift", 0, "caption"}, {"Lgende", "Légende", 0, "caption"}, {"Quotations", "", 0, "quote"},
		{"Heading_20_1", "Heading 1", 0, "heading1"}, {"Koptekst", "Koptekst", 0, "header"}, {"PullQuote", "Pull Quote", 0, "pull quote"},
		{"QuoteSource", "Quote Source", 0, "source"}, {"Normal", "Normal", 0, ""},
	} {
		if got := StyleRole(c.id, c.name, c.outline); got != c.want {
			t.Errorf("%s/%s: role %q, want %q", c.id, c.name, got, c.want)
		}
	}
}

// A bracketed placeholder among a paragraph's own text is a field by
// its words; an editor's bracket, a reference or a link's text is none.
func TestBrackets(t *testing.T) {
	for text, want := range map[string]string{
		"Dear [Name],": "[Name]=data.name",
		"[Your Name Here] prepared this section.": "[Your Name Here]=data.name",
		"Call [Company Name] on [Date].":          "[Company Name]=data.company_name [Date]=date",
		"Sent to [First Name] [Last Name] today":  "[First Name]=data.first_name [Last Name]=data.last_name",
		"He said it [the river] was cold.":        "",
		"As shown [1], and [sic] again.":          "",
		"See [the plan](https://example.org).":    "",
		"Was it [citation needed] or [...]?":      "",
	} {
		var got []string
		for _, b := range Brackets(text) {
			got = append(got, b.Text+"="+b.Name)
		}
		if g := strings.Join(got, " "); g != want {
			t.Errorf("%q: %q, want %q", text, g, want)
		}
	}
}
