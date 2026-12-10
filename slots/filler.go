package slots

import (
	"regexp"
	"strings"
	"unicode"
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
		`^(click|tap)( or (click|tap))? (here )?to (enter|add|type|insert|edit|select|replace|choose)\b`,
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
		// bracketed
		`^\[(type|enter|insert|add|your|typ|klik|tapez|escriba|digite|geben)[^\]]*\]$`, `^<[^<>]{1,40}>$`,
	} {
		out = append(out, regexp.MustCompile(`(?i)`+p))
	}
	return out
}()

// IsPrompt reports whether a text is a template's prompt.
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
	return false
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
