//nolint:lll // office XML written out as Word, LibreOffice and PowerPoint write it
package workbook

const odfNS = `xmlns:office="urn:oasis:names:tc:opendocument:xmlns:office:1.0" ` +
	`xmlns:style="urn:oasis:names:tc:opendocument:xmlns:style:1.0" xmlns:text="urn:oasis:names:tc:opendocument:xmlns:text:1.0" ` +
	`xmlns:table="urn:oasis:names:tc:opendocument:xmlns:table:1.0" xmlns:draw="urn:oasis:names:tc:opendocument:xmlns:drawing:1.0" ` +
	`xmlns:fo="urn:oasis:names:tc:opendocument:xmlns:xsl-fo-compatible:1.0" xmlns:svg="urn:oasis:names:tc:opendocument:xmlns:svg-compatible:1.0" ` +
	`xmlns:xlink="http://www.w3.org/1999/xlink" xmlns:dc="http://purl.org/dc/elements/1.1/" ` +
	`xmlns:meta="urn:oasis:names:tc:opendocument:xmlns:meta:1.0" office:version="1.3"`

// SampleODT is the workbook's first page as LibreOffice's gallery
// would ship it: text:placeholder fields for the title and an exercise,
// Lorem Ipsum in the body, a sidebar frame and a table, {{title}} in the
// master page's header and the page number in its footer.
func SampleODT() []byte {
	content := xmlHead + `<office:document-content ` + odfNS + `><office:automatic-styles>` +
		`<style:style style:name="fr1" style:family="graphic"><style:graphic-properties fo:background-color="#eaf3fb" ` +
		`fo:border="0.5pt solid #4a90c2" fo:padding="0.15cm" style:wrap="parallel" style:vertical-pos="top" style:vertical-rel="paragraph" ` +
		`style:horizontal-pos="right" style:horizontal-rel="paragraph"/></style:style></office:automatic-styles>` +
		`<office:body><office:text>` +
		`<text:p text:style-name="Title"><text:placeholder text:placeholder-type="text" text:description="The book's title">&lt;Title&gt;</text:placeholder></text:p>` +
		`<text:h text:style-name="Heading_20_1" text:outline-level="1">` + esc(Sample.Heading) + `</text:h>` +
		`<text:p text:style-name="Text_20_body"><draw:frame draw:style-name="fr1" draw:name="Sidebar" text:anchor-type="paragraph" ` +
		`svg:width="6cm" svg:height="4cm" draw:z-index="0"><draw:text-box>` +
		`<text:p text:style-name="Sidebar">` + esc(Sample.SideBody) + `</text:p></draw:text-box></draw:frame>` + esc(Sample.Body1) + `</text:p>` +
		`<text:p text:style-name="Text_20_body">` + esc(Sample.Body2) + `</text:p>` +
		`<text:p text:style-name="Quotations">` + esc(Sample.Quote) + `</text:p>` +
		`<text:h text:style-name="Heading_20_2" text:outline-level="2">` + esc(Sample.Exercise) + `</text:h>` +
		`<text:p text:style-name="Text_20_body"><text:placeholder text:placeholder-type="text" text:description="What the children do">` +
		`&lt;Click here to enter text&gt;</text:placeholder></text:p>` +
		`<table:table table:name="Words"><table:table-column table:number-columns-repeated="2"/>` +
		`<table:table-row><table:table-cell office:value-type="string"><text:p>Lorem</text:p></table:table-cell>` +
		`<table:table-cell office:value-type="string"><text:p>Ipsum</text:p></table:table-cell></table:table-row>` +
		`<table:table-row><table:table-cell office:value-type="string"><text:p>Dolor sit</text:p></table:table-cell>` +
		`<table:table-cell office:value-type="string"><text:p>Amet, consectetur adipiscing elit.</text:p></table:table-cell></table:table-row>` +
		`</table:table></office:text></office:body></office:document-content>`
	styles := xmlHead + `<office:document-styles ` + odfNS + `><office:styles>` +
		`<style:style style:name="Standard" style:family="paragraph"><style:text-properties style:font-name="Liberation Serif" fo:font-size="12pt"/></style:style>` +
		`<style:style style:name="Text_20_body" style:display-name="Text body" style:family="paragraph" style:parent-style-name="Standard">` +
		`<style:paragraph-properties fo:margin-bottom="0.25cm"/></style:style>` +
		`<style:style style:name="Title" style:family="paragraph" style:parent-style-name="Standard"><style:paragraph-properties fo:text-align="center"/>` +
		`<style:text-properties fo:font-size="28pt" fo:font-weight="bold" fo:color="#1f4e79"/></style:style>` +
		`<style:style style:name="Heading_20_1" style:display-name="Heading 1" style:family="paragraph" style:parent-style-name="Standard" style:default-outline-level="1">` +
		`<style:text-properties fo:font-size="18pt" fo:font-weight="bold"/></style:style>` +
		`<style:style style:name="Heading_20_2" style:display-name="Heading 2" style:family="paragraph" style:parent-style-name="Standard" style:default-outline-level="2">` +
		`<style:text-properties fo:font-size="14pt" fo:font-weight="bold"/></style:style>` +
		`<style:style style:name="Quotations" style:family="paragraph" style:parent-style-name="Standard"><style:paragraph-properties fo:margin-left="1.5cm" fo:margin-right="1.5cm"/>` +
		`<style:text-properties fo:font-style="italic"/></style:style>` +
		`<style:style style:name="Sidebar" style:family="paragraph" style:parent-style-name="Standard"><style:text-properties fo:font-size="10pt"/></style:style>` +
		`<style:style style:name="Header" style:family="paragraph" style:parent-style-name="Standard"><style:text-properties fo:font-size="9pt" fo:color="#7f7f7f"/></style:style>` +
		`<style:style style:name="Footer" style:family="paragraph" style:parent-style-name="Standard"><style:paragraph-properties fo:text-align="center"/></style:style>` +
		`</office:styles><office:automatic-styles><style:page-layout style:name="pm1"><style:page-layout-properties fo:page-width="21cm" fo:page-height="29.7cm" ` +
		`fo:margin-top="2cm" fo:margin-bottom="2cm" fo:margin-left="2.5cm" fo:margin-right="2.5cm"/></style:page-layout></office:automatic-styles>` +
		`<office:master-styles><style:master-page style:name="Standard" style:page-layout-name="pm1">` +
		`<style:header><text:p text:style-name="Header">{{title}}</text:p></style:header>` +
		`<style:footer><text:p text:style-name="Footer">Page <text:page-number text:select-page="current">1</text:page-number></text:p></style:footer>` +
		`</style:master-page></office:master-styles></office:document-styles>`
	meta := xmlHead + `<office:document-meta ` + odfNS + `><office:meta><meta:generator>InQuire fixtures</meta:generator></office:meta></office:document-meta>`
	manifest := xmlHead + `<manifest:manifest xmlns:manifest="urn:oasis:names:tc:opendocument:xmlns:manifest:1.0" manifest:version="1.3">` +
		`<manifest:file-entry manifest:full-path="/" manifest:media-type="application/vnd.oasis.opendocument.text"/>` +
		`<manifest:file-entry manifest:full-path="content.xml" manifest:media-type="text/xml"/>` +
		`<manifest:file-entry manifest:full-path="styles.xml" manifest:media-type="text/xml"/>` +
		`<manifest:file-entry manifest:full-path="meta.xml" manifest:media-type="text/xml"/></manifest:manifest>`
	return pack([]part{{"mimetype", "application/vnd.oasis.opendocument.text"}, {"META-INF/manifest.xml", manifest},
		{"content.xml", content}, {"styles.xml", styles}, {"meta.xml", meta}}, nil)
}
