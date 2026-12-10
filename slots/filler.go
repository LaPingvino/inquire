package slots

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// The kinds of filler (Slot.Filler).
const (
	Lorem       = "lorem"       // Lorem Ipsum, by its generators' vocabulary
	Prompt      = "prompt"      // "Click here to enter text.", "<Title>", "[Type the title]"
	Control     = "control"     // a Word content control showing its placeholder
	Placeholder = "placeholder" // ODF text:placeholder; a PowerPoint placeholder shape
	Picture     = "picture"     // a picture placeholder
)

// loremWords are the words Lorem Ipsum generators draw on: the classic
// passage, lipsum.com's and the other generators' vocabularies, and the
// "Sed ut perspiciatis" passage of de Finibus as generators cut it up.
//
//nolint:misspell // Latin, as the generators spell it
var loremWords = set(`lorem ipsum dolor sit amet consectetur consectetuer adipiscing adipisicing elit sed do eiusmod tempor
	incididunt ut labore et dolore magna aliqua enim ad minim veniam quis nostrud exercitation ullamco laboris nisi aliquip ex
	ea commodo consequat duis aute irure in reprehenderit voluptate velit esse cillum eu fugiat nulla pariatur excepteur sint
	occaecat cupidatat non proident sunt culpa qui officia deserunt mollit anim id est laborum
	nam libero tempore cum soluta nobis eligendi optio cumque nihil impedit quo minus quod maxime placeat facere possimus omnis
	voluptas assumenda repellendus temporibus autem quibusdam officiis debitis rerum necessitatibus saepe eveniet voluptates
	repudiandae recusandae itaque earum hic tenetur sapiente delectus reiciendis voluptatibus maiores alias perferendis doloribus
	asperiores repellat at vero eos accusamus iusto odio dignissimos ducimus blanditiis praesentium voluptatum deleniti atque
	corrupti quos quas molestias excepturi occaecati cupiditate similique mollitia animi laborum dolorum fuga harum quidem
	facilis expedita distinctio
	perspiciatis unde iste natus error voluptatem accusantium doloremque laudantium totam rem aperiam eaque ipsa quae ab illo
	inventore veritatis quasi architecto beatae vitae dicta explicabo nemo ipsam quia aspernatur aut odit fugit consequuntur
	magni dolores eos ratione sequi nesciunt neque porro quisquam dolorem adipisci numquam eius modi tempora incidunt magnam
	quaerat
	vestibulum curabitur pellentesque aenean maecenas fusce donec praesent integer nunc nullam suspendisse vivamus mauris morbi
	phasellus quisque etiam proin cras aliquam ac vel nec eget a massa nibh lectus ligula tellus turpis urna orci felis sapien
	leo diam purus risus metus lacus justo augue erat ante arcu mi quam dui eros ultrices tincidunt tristique sagittis posuere
	venenatis pharetra porta porttitor accumsan lacinia blandit bibendum condimentum convallis dapibus dictum egestas elementum
	euismod facilisis faucibus fermentum feugiat gravida hendrerit iaculis imperdiet interdum lobortis luctus malesuada mattis
	molestie mollis ornare pretium pulvinar rhoncus rutrum scelerisque semper sodales sollicitudin suscipit tempus ullamcorper
	ultricies varius vehicula viverra volutpat vulputate auctor congue cursus efficitur eleifend finibus fringilla laoreet
	maximus nisl placerat sem tortor primis cubilia curae habitant senectus netus fames habitasse platea dictumst potenti
	parturient montes nascetur ridiculus mus natoque penatibus magnis dis sociosqu litora torquent conubia nostra inceptos
	himenaeos per taciti aptent class nunc nulla nisi vitae sem tellus commodo ligula dignissim duis aliquet`)

// weakWords are Lorem Ipsum's words that are common in real Latin or
// other languages ("in", "do", "et"): a short text of these alone is not
// filler.
var weakWords = set(`in et ut do ad id est non qui sunt sed ex ea eu a at ac cum quo quod hic nam rem ab aut eos per quis
	vel nec sit mi dis mus class`)

func set(s string) map[string]bool {
	m := map[string]bool{}
	for _, w := range strings.Fields(s) {
		m[w] = true
	}
	return m
}

// words are a text's words, lower case, letters only.
func words(s string) []string {
	return strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return !unicode.IsLetter(r) })
}

// IsLorem reports whether a text is Lorem Ipsum: at least 80% of its
// words (at least three) from the generators' vocabulary, in any
// order, a third of them not common words; a shorter text all from it and not only common words ("Lorem",
// "Dolor sit"). Real Latin is not Lorem Ipsum: Caesar or the Vulgate
// use many words the generators never do.
func IsLorem(s string) bool {
	ws := words(s)
	if len(ws) == 0 {
		return false
	}
	in, strong := 0, 0
	for _, w := range ws {
		if loremWords[w] {
			in++
			if !weakWords[w] {
				strong++
			}
		}
	}
	if len(ws) < 3 {
		return in == len(ws) && strong > 0
	}
	return in*5 >= len(ws)*4 && strong*3 >= len(ws)
}

// prompts are the texts template galleries put where text is to be
// typed, in the languages templates ship in: Word's content controls'
// ("Click or tap here to enter text."), PowerPoint's and Keynote's
// ("Click to add title"), and the bracketed kinds ("[Type the document
// title]", LibreOffice's "<Title>").
var prompts = func() []*regexp.Regexp {
	var out []*regexp.Regexp
	for _, p := range []string{
		// English
		`^(please )?(click|tap)( or (click|tap))? (here )?to (enter|add|type|insert|edit|select|replace|choose)\b`,
		`^(please )?(click|tap)( or (click|tap))? here( to (continue|start|begin|proceed))?\b[.!]?$`,
		`^(type|enter|insert|write)( text)? here\.?$`,
		`^(type|enter|insert|add|write) (your |the |a |an )?[\w ]{0,30} here\b`,
		`^(click|tap) (the )?icon to (add|insert)\b`, `^choose an item\.?$`, `^your (name|title|text|company|address|email)( here)?\.?$`,
		// Dutch
		`^(klik|tik)( of tik)? (hier )?(om|als u) `, `^klik om .*toe te voegen`, `^typ (hier|uw|de) `, `^kies een item\.?$`,
		// German
		`^(klicken|tippen)( oder tippen)? sie (hier|auf)`, `^hier klicken`, `^klicken,? um `, `durch klicken hinzufügen`,
		`^(geben sie|hier) .*(text|titel) ein`, `^wählen sie ein element aus\.?$`,
		// French
		`^(cliquez|appuyez)( ou appuyez)? (ici )?pour `, `^cliquez pour ajouter`, `^(tapez|saisissez|entrez) (ici|votre|le|un) `,
		`^choisissez un élément\.?$`,
		// Spanish
		`^haga (clic|click)( o pulse)? (aquí )?para `, `^(pulse|toque) (aquí )?para `, `^escriba (aquí|el|la|su|un) `, `^elija un elemento\.?$`,
		// Portuguese
		`^(clique|toque)( ou toque)? (aqui )?para `, `^(digite|escreva|insira) (aqui|o|a|seu|sua) `, `^escolh(a|er) um item\.?$`,
		// Italian
		`^(fare|fai) clic( o (toccare|tocca))? (qui )?per `, `^(toccare|tocca) (qui )?per `, `^(digitare|immettere|inserire) (qui|il|la) `,
		`^scegliere un elemento\.?$`,
		// bracketed: LibreOffice's (Word's are bracketPrompt's)
		`^<[^<>]{1,40}>$`,
	} {
		out = append(out, regexp.MustCompile(`(?i)`+p))
	}
	return out
}()

// IsPrompt reports whether a text is a template's prompt: one of the
// galleries' prompts, or nothing but bracketed placeholders ("[Company
// Name]", "[First Name] [Last Name]", "[Write your answer here]").
func IsPrompt(s string) bool {
	s = strings.TrimSpace(s)
	if s == "" || len(s) > 160 {
		return false
	}
	for _, re := range prompts {
		if re.MatchString(s) {
			return true
		}
	}
	if yourPrompt(s) {
		return true
	}
	bs := Brackets(s)
	if len(bs) == 0 {
		return false
	}
	rest := s
	for i := len(bs) - 1; i >= 0; i-- {
		rest = rest[:bs[i].Start] + rest[bs[i].End:]
	}
	return strings.Trim(rest, " \t,;:/|&-–—.") == ""
}

// yourPromptRE is "Enter your name", "Type your company name": a verb,
// "your" and one to three words, nothing after.
var yourPromptRE = regexp.MustCompile(`(?i)^(type|enter|insert|add) your((?: [\p{L}'’-]+){1,3})\.?$`)

// notPromptWords are words that make "Enter your …" an instruction
// about something else ("Enter your answer below").
var notPromptWords = set(`below above on in at to from into there then first now again carefully the a an and with by for of`)

func yourPrompt(s string) bool {
	m := yourPromptRE.FindStringSubmatch(s)
	if m == nil {
		return false
	}
	for _, w := range strings.Fields(strings.ToLower(m[2])) {
		if notPromptWords[w] {
			return false
		}
	}
	return true
}

// Bracket is a bracketed placeholder in a text: where it stands (bytes)
// and the field it names ("[Company Name]" data.company_name, "[Date]"
// date, "[Your Name Here]" data.name; "" when its words name nothing).
type Bracket struct {
	Start, End int
	Text       string
	Name       string
}

// bracketRE is a bracketed text with no brackets in it.
var bracketRE = regexp.MustCompile(`\[([^\[\]\n]{1,60})\]`)

// bracketVerbRE is a bracketed prompt that asks for its text: "[Type
// the document title]", "[Click here to enter text]", "[Your Name]".
var bracketVerbRE = regexp.MustCompile(`(?i)^(please )?(type|enter|insert|add|write|click|tap|choose|select|pick|your|typ|klik|tapez|` +
	`escriba|digite|geben)\b`)

// placeNouns are the things Word's and other galleries' bracketed
// placeholders name ("[Company Name]", "[Date]", "[Street Address,
// City, ST ZIP Code]"): a bracket of capitalised words is a placeholder
// when it names one of them, and a single word only when it is one.
var placeNouns = set(`name names title subtitle date address company organization organisation email e-mail phone telephone
	fax mobile number code city state country zip postcode website url signature recipient sender position job department author
	heading subject amount price total description summary text logo image picture photo caption quote abstract year month day
	time location venue event school course degree industry product service client customer contact manager role street
	surname firstname initials birth age`)

// bracketSmall are the small words a placeholder's capitalised words may
// have between them ("[Name of Recipient]").
var bracketSmall = set(`of the and or to for a an in on at & /`)

// Brackets are a text's bracketed placeholders, in order: a bracket that
// asks for text ("[Type …]", "[Click here …]", "[Write …]", "[Your
// …]") or names a thing in capitalised words ("[Company Name]",
// "[Date]"). Not: a reference ("[1]", "[12, 13]"), an editor's note
// ("[sic]", "[citation needed]", "[the river]", "[...]"), a link's text
// ("[text](url)"), a web or mail address.
func Brackets(s string) []Bracket {
	var out []Bracket
	for _, m := range bracketRE.FindAllStringSubmatchIndex(s, -1) {
		inner := strings.TrimSpace(s[m[2]:m[3]])
		if m[1] < len(s) && (s[m[1]] == '(' || s[m[1]] == '[') || m[0] > 0 && s[m[0]-1] == '[' {
			continue // a link's text, a wiki link
		}
		low := strings.ToLower(inner)
		if strings.Contains(low, "://") || strings.HasPrefix(low, "www.") || strings.Contains(low, "@") {
			continue
		}
		if !bracketVerbRE.MatchString(inner) && !nounBracket(inner) {
			continue
		}
		out = append(out, Bracket{Start: m[0], End: m[1], Text: s[m[0]:m[1]], Name: bracketName(inner)})
	}
	return out
}

// nounBracket reports whether a bracket's text is capitalised words
// naming a placeholder's thing.
func nounBracket(inner string) bool {
	ws := strings.FieldsFunc(inner, func(r rune) bool { return r == ' ' || r == ',' || r == '\t' })
	if len(ws) == 0 || len(ws) > 8 {
		return false
	}
	noun := false
	for _, w := range ws {
		lw := strings.ToLower(strings.Trim(w, ".:'’"))
		if bracketSmall[lw] {
			continue
		}
		r, _ := utf8.DecodeRuneInString(w)
		if !unicode.IsUpper(r) && len(ws) > 1 {
			return false // "[citation needed]", "[the river]"
		}
		for _, part := range strings.Split(lw, "/") {
			noun = noun || placeNouns[part]
		}
	}
	return noun
}

// bracketNoise are a bracketed prompt's words that name no field.
var bracketNoise = set(`please type enter insert add write click tap choose select pick here to your the a an or of text`)

// bracketName is the field a bracket names: its words but the prompt's
// own, lower case, joined by "_" ("Company Name" data.company_name;
// "Date" date, as {{date}}).
func bracketName(inner string) string {
	var ws []string
	for _, w := range words(inner) {
		if !bracketNoise[w] {
			ws = append(ws, w)
		}
	}
	if len(ws) == 0 {
		return ""
	}
	return FieldName(strings.Join(ws, "_"))
}

// FillerOf is the kind of filler a text is ("" if none: real text).
func FillerOf(s string) string {
	switch {
	case IsPrompt(s):
		return Prompt
	case IsLorem(s):
		return Lorem
	}
	return ""
}
