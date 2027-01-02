package check

import (
	"sort"

	iwcheck "github.com/LaPingvino/inqwire/check"
)

// DiagramPrefix starts the code of what InqWire finds in a diagram
// block: InqWire's own code behind it (diagram.label_overlap), with
// InqWire's severity and meaning (docs/CHECKS.md, "Diagrams").
const DiagramPrefix = "diagram."

// The codes of the problems this batch of checks added (the others are
// written where they are found); every code is in Codes, and
// docs/CHECKS.md lists them all.
const (
	CodeUnknownProperty   = "unknown_property"
	CodeTableOnlyProperty = "table_only_property"
	CodeBoxProperty       = "box_property"
	CodeUnknownLayoutKey  = "unknown_layout_key"
	CodePictureUnreadable = "picture_unreadable"
	CodeSVGUnsupported    = "svg_unsupported"
	CodeFontSubstituted   = "font_substituted"
	CodeFontStandIn       = "font_stand_in"
	CodeFontFace          = "font_face"
	CodeGlyphMissing      = "glyph_missing"
	CodeUnknownCheckCode  = "unknown_check_code"
	CodeUnknownProfile    = "unknown_profile"
	CodeCheckSetting      = "check_setting"
	CodeLowResolution     = "low_resolution"
	CodeInBleed           = "in_bleed"
	CodeOutsideSafe       = "outside_safe_margin"
	CodePastTrim          = "past_trim"
	CodeGutter            = "gutter_too_small"
	CodeRGBColor          = "rgb_color"
	CodeTotalInk          = "total_ink_exceeded"
	CodeCustomTrim        = "custom_trim"
	CodeOutOfGamut        = "out_of_gamut"
	CodeRichBlack         = "rich_black_text"
	CodeFontNotEmbedded   = "font_not_embedded"
	CodeKeepTooTall       = "keep_too_tall"
	CodeFrameOnBlankPage  = "frame_on_blank_page"
	CodeFieldBraces       = "field_braces"
	CodeLayoutValue       = "layout_value"
	CodeUnknownPart       = "unknown_part"
	CodeUnknownMaster     = "unknown_master"
	CodeUnknownFrame      = "unknown_frame"
	CodeUnknownAnchor     = "unknown_anchor"
	CodeFrameOverflow     = "frame_overflow"
	CodePictureFit        = "picture_fit"
	CodeBarcodeInvalid    = "barcode_invalid"
	CodeTOCUnsettled      = "toc_unsettled"
	CodeNoHyphenation     = "no_hyphenation"
	CodeFrontMatterTable  = "front_matter_table"
)

// CodeInfo is a problem code: its usual severity and what it means.
// Profile names the profile that finds it ("" every check).
type CodeInfo struct {
	Code     string `json:"code"`
	Severity string `json:"severity"`
	Profile  string `json:"profile,omitempty"`
	Means    string `json:"means"`
}

// Codes are every problem code check gives, by code.
var Codes = func() map[string]CodeInfo {
	m := map[string]CodeInfo{}
	for _, c := range []CodeInfo{
		{"duplicate_id", Error, "", "an id used by more than one block"},
		{"duplicate_note", Error, "", "a footnote label defined twice"},
		{"missing_note", Error, "", "a footnote reference without its note"},
		{"unused_note", Warning, "", "a footnote no text refers to"},
		{"missing_asset", Error, "", "a picture or file the document names that is not there"},
		{"broken_link", Error, "", "a #link to no id"},
		{"unknown_style", Warning, "", "a block or table in a style the styles do not have (a div: info)"},
		{"unknown_field", Warning, "", "a {{field}} with no value"},
		{"barcode_invalid", Warning, "", "a {{barcode:…}} field that cannot be encoded (a wrong check digit, a kind or character it has not got): it prints as written"},
		{"unknown_citation", Warning, "", "a [@key] no work in the bibliography has (with the near key meant)"},
		{"bibliography", Warning, "", "the bibliography file is missing or unreadable (error), or part of it was skipped"},
		{"duplicate_reference", Warning, "", "two bibliography keys that look like the same work, or differ only in case"},
		{"incomplete_reference", Warning, "", "a cited work with no title, author/publisher or year (a legal work by siglum needs no author)"},
		{"unused_reference", Warning, "", "works in the bibliography nothing cites and nocite does not list (said once, with a count)"},
		{"unknown_layer", Warning, "", "a .toml file in a bundle that is no layer"},
		{"unknown_meta", Warning, "", "a [meta] key that is no metadata"},
		{"unmapped", Warning, "", "an office element InQuire does not model, kept as a plain paragraph"},
		{"raw_text", Warning, "", "a passthrough block holding text other formats lose"},
		{"raw_block", Warning, "", "a raw block of another format"},
		{"passthrough_missing", Warning, "", "a passthrough block whose source is gone"},
		{"passthrough_lost", Warning, "", "passthrough content an edit drops"},
		{"span_overrun", Warning, "", "a table cell's span running past the table's edge"},
		{"span_overlap", Warning, "", "two table cells' spans covering the same cell"},
		{"span_covered_text", Warning, "", "a table cell a span covers, holding text of its own"},
		{"passthrough_index", Warning, "", "an unreadable passthrough index"},
		{"tracked_changes", Info, "", "tracked changes left open"},
		{"shadowed_leading", Warning, "", "a leading a line height in the same style overrides"},
		{"list_continues", Warning, "", "a list continuing one that does not exist"},
		{"list_name_once", Warning, "", "a named list used once"},
		{"counter_once", Warning, "", "a counter used once"},
		{"dialect_spelling", Warning, "", "a word in another dialect's spelling"},
		{"glossary", Warning, "", "a translation not using a glossary's term (check --glossary)"},
		{"glossary_language", Warning, "", "a glossary without the translation's language"},
		{"overflow", Warning, "", "a slide's text or a fixed frame's text that does not fit"},
		{"render_failed", Error, "", "the document could not be laid out"},
		{CodeUnknownProperty, Warning, "", "a style property InQuire does not have: ignored (with the one meant)"},
		{CodeTableOnlyProperty, Warning, "", "a property its style's family does not draw: header-bold off a table style, " +
			"a box's border or badge on a character style"},
		{CodeBoxProperty, Warning, "", "a box's property (a callout's: border, padding, badge) InQuire cannot read or draw as written"},
		{CodeUnknownLayoutKey, Warning, "", "a layout.toml key InQuire does not have: ignored (with the one meant)"},
		{CodePictureUnreadable, Warning, "", "a picture that cannot be drawn: a placeholder box prints instead"},
		{CodeSVGUnsupported, Warning, "", "an SVG element or feature the PDF does not draw (named); the rest is drawn"},
		{CodeFontSubstituted, Warning, "", "a font family the computer lacks: another family prints"},
		{CodeFontStandIn, Info, "", "a family printed in its metric-compatible stand-in (Arial in Liberation Sans)"},
		{CodeFontFace, Warning, "", "a weight or style of a family the computer lacks: another face of it prints"},
		{CodeGlyphMissing, Warning, "", "a character no font has (or only a colour font): named, with its code point"},
		{CodeKeepTooTall, Warning, "", "a block kept together (keep-together) that is taller than a page: it is split"},
		{CodeFrameOnBlankPage, Warning, "", "a frame anchored to a page left blank (a break to a recto or verso, padding): not drawn"},
		{CodeLayoutValue, Warning, "", "a layout.toml value its key does not take (number-format, openings, a part's start…): its default"},
		{CodeUnknownPart, Warning, "", "a block's {part=name} with no [parts.name] in layout.toml"},
		{CodeUnknownMaster, Warning, "", "a master named where layout.toml has none: a block's {master=name}, a part's master, " +
			"a sequence step's, a master's based-on (the sequence's master, or none, is used instead)"},
		{CodeUnknownFrame, Warning, "", "a frame named where layout.toml has none: a block's {frame=name} with no anchored frame " +
			"of that name and no master flow frame of that name (the block flows where it is instead)"},
		{CodeUnknownAnchor, Warning, "", "a page frame's anchor-to naming no block id in the document: " +
			"the frame stands on its page number (or page 1) instead of following a block"},
		{CodeFrameOverflow, Warning, "", "the flowing text overflowing a master frame: the content before a frame break " +
			"spilling into the next frame(s), so the break lands a frame later than written (the frame, master, page and " +
			"excess named; grow = true on the frame lets it take the room from the frames below), or content set past a " +
			"frame's foot over what follows"},
		{CodeTOCUnsettled, Warning, "", "a table of contents whose page numbers kept changing over layings out: the last is printed"},
		{CodeFrontMatterTable, Warning, "", "a layout or styles table at the top of the front matter ([master.X]): read as data"},
		{CodeNoHyphenation, Warning, "", "hyphenation = true on text whose language has no hyphenation patterns: its words are not hyphenated"},
		{CodeFieldBraces, Warning, "", "a running head or foot with {page} in single braces: printed as written ({{page}} is the field)"},
		{CodeUnknownCheckCode, Warning, "", "a code in --error, --ignore or [check] that check does not have"},
		{CodeUnknownProfile, Warning, "", "a check profile that does not exist"},
		{CodeCheckSetting, Warning, "", "a [check] setting that cannot be read"},
		{CodeLowContrast, Warning, "", "text too close in colour to its background (a style's, a span's, the page): under WCAG's 4.5:1"},
		{"cell_overflow", Warning, "", "a table cell's content wider than its column (a word broken, a picture): with its page"},
		{"word_broken", Warning, "", "a word too long for its line (a URL, a long compound) broken across lines to fit: with its page"},
		{"text_outside", Warning, "", "a line running past its column (a picture in it, a word that cannot break): with its page"},
		{CodeFigureNoText, Warning, "", "a picture standing as a block with neither alt text nor a caption"},
		{CodeCaptionAlone, Warning, "", "a caption (style Caption, a figure or table counter) with no picture or table beside it"},
		{"svg_labels", Warning, "", "an SVG picture's text overlapping other text in it, or cut by its edges (the viewBox): with its page"},
		{"picture_shrunk", Warning, "", "a picture asked wider than its column, or taller than a page: set smaller, with its page"},
		{CodePictureFit, Warning, "", "a picture's fit (cover or contain) or focal point as InQuire cannot use it: a value neither cover nor contain, a focal point it cannot read, or a fit with no slot height to crop or letterbox into (a block picture's height=, a frame's h): the picture prints stretched or at its own proportions, centred"},
		{"heading_at_foot", Warning, "layout", "a heading alone at a page's (or column's) foot, what follows it on the next"},
		{"table_apart", Warning, "layout", "a heading or caption on another page than its table"},
		{"header_at_foot", Warning, "layout", "a table's header row alone at a page's foot, its first row on the next"},
		{"widow_line", Warning, "layout", "a paragraph's lines at a page's top fewer than its widows: layout could not keep them"},
		{"orphan_line", Warning, "layout", "a paragraph's lines at a page's foot fewer than its orphans: layout could not keep them"},
		{"sparse_page", Warning, "layout", "a page whose text (with its own frames' content) fills less than [check] min-fill (30%) " +
			"of it, not allowed by sparse-pages"},
		{CodeLowResolution, Warning, "print", "a picture under the profile's resolution (300 dpi) at its placed size"},
		{CodeInBleed, Warning, "print", "ink in the bleed that does not reach the trim (cut off, or a hairline left)"},
		{CodeOutsideSafe, Warning, "print", "ink between the trim and the safe margin, which a cut may take"},
		{CodePastTrim, Warning, "print", "a frame running past the trim (and its bleed)"},
		{CodeGutter, Warning, "kdp", "an inside margin under the house's least gutter for the page count (package houses)"},
		{CodeFontNotEmbedded, Error, "print", "a font the PDF uses without embedding it (a standard font: Helvetica, Times…), " +
			"which a press, KDP among them, turns down"},
		{CodeRGBColor, Warning, "print", "colours a press PDF paints in RGB: the document's (no color-space = \"cmyk\"), its RGB pictures"},
		{CodeCustomTrim, Warning, "kdp", "a custom trim size: it prints, but distribution is narrower (KDP: Amazon only, no Expanded Distribution)"},
		{CodeTotalInk, Warning, "fogra39", "a page's most total ink over the limit (300% coated, 260% uncoated, a house's own: Ingram 240%, Lulu 270%): the page and coverage named"},
		{CodeOutOfGamut, Warning, "fogra39", "a picture with colours estimated outside the press gamut: its share named, before or after separation"},
		{CodeRichBlack, Warning, "fogra39", "text printed in a rich black (chromatic inks under a heavy black) where K100 is wanted: small text misregisters"},
		{"diagram_unreadable", Error, "", "a diagram block whose spec does not read (TOML or DOT InqWire cannot read, an attribute " +
			"that does not read): nothing is drawn"},
		{CodeDiagramStyle, Error, "", "a diagram's style sheet (its style=, its spec's own, or the document's diagram-style) cannot be " +
			"used: a name InqWire does not ship (the shipped sheets named), or a sheet that does not read (its place named); " +
			"the diagram is drawn without it"},
	} {
		m[c.Code] = c
	}
	for _, c := range iwcheck.Codes { // InqWire's, behind diagram.
		m[DiagramPrefix+c.Code] = CodeInfo{Code: DiagramPrefix + c.Code, Severity: c.Severity, Means: c.Means}
	}
	// the fit note says more in InQuire: the frame's changes and the
	// placement
	m[CodeDiagramFit] = CodeInfo{Code: CodeDiagramFit, Severity: Info, Means: "how a diagram was fitted and placed, said " +
		"for every diagram (also when nothing had to give): size class, box, scale, type size, printed size, a reflow, " +
		"a growth limit that held, a shrink to the room, what gave way, every name left out by giving way " +
		"and every one still without a place; the frame's changes; " +
		"how the document placed it (fitted exactly, fitted to what was left of the page, moved to page N, frame grown), " +
		"with what it needs with nothing given when that was asked (or, moved or fitted to what was left giving nothing, " +
		"that it gives nothing in the frame it has); and the style sheet it was drawn in"}
	return m
}()

// CodeList is Codes sorted by code.
func CodeList() []CodeInfo {
	var out []CodeInfo
	for _, c := range Codes {
		out = append(out, c)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Code < out[j].Code })
	return out
}
