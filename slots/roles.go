package slots

import (
	"regexp"
	"strconv"
	"strings"
)

// The roles a slot (and a content block) has: what it is for.
const (
	RoleTitle    = "title"
	RoleSubtitle = "subtitle"
	RoleHeading  = "heading" // with a level: heading1, heading2, …
	RoleBody     = "body"
	RoleList     = "list"
	RoleQuote    = "quote"
	RoleSource   = "source" // a quotation's source
	RolePull     = "pull quote"
	RoleCaption  = "caption"
	RoleSidebar  = "sidebar"
	RoleLabel    = "label" // a fill-in line's label ("Name: ______")
	RoleCell     = "cell"
	RoleHeader   = "header"
	RoleFooter   = "footer"
	RoleName     = "name"
	RoleDate     = "date"
	RoleAddress  = "address"
	RolePicture  = "picture"
)

// Heading is the role of a heading of a level ("heading2").
func Heading(level int) string { return RoleHeading + strconv.Itoa(level) }

// HeadingLevel is the level of a heading role (0: none).
func HeadingLevel(role string) int {
	n, err := strconv.Atoi(strings.TrimPrefix(role, RoleHeading))
	if err != nil || !strings.HasPrefix(role, RoleHeading) {
		return 0
	}
	return n
}

// styleRoles are the names office programs give the built-in styles, in
// English and as localised (Dutch, German, French, Spanish, Portuguese,
// Italian), by role; a heading's name ends in its level. Style ids drop
// the spaces ("Kop1"), so names are matched without them.
//
//nolint:misspell // the names in the languages templates ship in
var styleRoles = []struct {
	role  string
	names string
}{
	{RoleTitle, "title titel titre título titulo titolo"},
	{RoleSubtitle, "subtitle ondertitel untertitel sous-titre subtítulo subtitulo sottotitolo"},
	{RoleQuote, "quote quotations quotation citaat zitat citation cita citação citacao citazione intensequote duidelijkcitaat " +
		"intensiveszitat citationintense citadestacada citaçãointensa citazioneintensa blocktext"},
	{RoleCaption, "caption bijschrift beschriftung légende legende descripción descripcion legenda didascalia"},
	{RoleList, "listparagraph lijstalinea listenabsatz paragraphedeliste párrafodelista parrafodelista parágrafodalista " +
		"paragrafodalista paragrafoelenco listbullet listnumber list"},
	{RoleHeader, "header koptekst kopfzeile en-tête entête encabezado cabeçalho cabecalho intestazione"},
	{RoleFooter, "footer voettekst fußzeile fusszeile pieddepage piedepágina piedepagina rodapé rodape piè di pagina pièdipagina"},
}

var headingStyle = regexp.MustCompile(`^(heading|kop|überschrift|uberschrift|titre|título|titulo|titolo|encabezado)([1-9])$`)

// keywordRoles are the roles custom style names give away.
//
//nolint:misspell // the words in the languages templates ship in
var keywordRoles = []struct{ role, words string }{
	{RolePull, "pullquote pull-quote pull_quote callout"},
	{RoleSource, "source bron quelle auteur author attribution"},
	{RoleSidebar, "sidebar kader kasten encadré box"},
	{RoleCaption, "caption"},
	{RoleQuote, "quote citaat zitat"},
	{RoleDate, "date datum fecha"},
	{RoleAddress, "address adres adresse dirección endereço indirizzo"},
	{RoleName, "name naam"},
	{RoleSubtitle, "subtitle"},
	{RoleTitle, "title"},
}

// squash is a style name without spaces, underscores and case (ODF's
// "Heading_20_1" is "heading1").
func squash(s string) string {
	s = strings.ReplaceAll(s, "_20_", "")
	return strings.ToLower(strings.NewReplacer(" ", "", "_", "", "-", "").Replace(s))
}

// StyleRole is the role a paragraph style's id or name gives (""
// when neither says); outline is its outline level (1–9, 0: none).
func StyleRole(id, name string, outline int) string {
	if outline > 0 {
		return Heading(outline)
	}
	for _, s := range []string{name, id} {
		if s == "" {
			continue
		}
		q := squash(s)
		if m := headingStyle.FindStringSubmatch(q); m != nil {
			n, _ := strconv.Atoi(m[2])
			return Heading(n)
		}
		for _, r := range styleRoles {
			for _, n := range strings.Fields(r.names) {
				if q == strings.ReplaceAll(n, "-", "") {
					return r.role
				}
			}
		}
	}
	for _, s := range []string{name, id} {
		q := squash(s)
		for _, k := range keywordRoles {
			for _, w := range strings.Fields(k.words) {
				if q != "" && strings.Contains(q, strings.ReplaceAll(w, "-", "")) {
					return k.role
				}
			}
		}
	}
	return ""
}
