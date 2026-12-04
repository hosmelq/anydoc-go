package anydoc

// Document is anydoc's document model: the body, its notes, and the bytes of
// everything it embeds. It stays usable without the source document.
type Document struct {
	// Assets holds every embedded asset; an asset's ID is its index.
	Assets []Asset
	// Blocks is the body, in reading order.
	Blocks []Block
	// Notes holds the footnotes and endnotes, in the order the document
	// defines them. Text refers to them with [NoteReference].
	Notes []Note
}

// Block is a block-level piece of a document: [Code], [Heading], [List],
// [Math], [Paragraph], [Quote], [Rule], or [Table]. Walk blocks with a type
// switch:
//
//	switch block := block.(type) {
//	case anydoc.Heading:
//		...
//	}
type Block interface {
	block()
}

// Code is preformatted text.
type Code struct {
	// Lang is the language the source names, or empty.
	Lang string
	// Text is the literal text, newlines intact.
	Text string
}

// Heading is a section heading.
type Heading struct {
	// Anchor is the heading's own anchor when the document links to it, or
	// empty. Links with an anchor [LinkTarget] point at it.
	Anchor string
	// Content is the heading's text.
	Content []Inline
	// Level is the outline depth from 1. Word outline levels reach past 6.
	Level int
}

// List is a list with its numbering resolved.
type List struct {
	// Items holds the items, in order.
	Items []ListItem
	// Marker is the marker family every item uses.
	Marker Marker
	// Start is the number of the first item.
	Start uint64
}

// ListItem is one item of a [List]. Its blocks may hold nested lists.
type ListItem struct {
	// Blocks is the item's content.
	Blocks []Block
	// MarkerLabel is the literal marker text, such as "1-a)", when the source
	// numbering can't be rebuilt from the list's marker and position, or
	// empty.
	MarkerLabel string
}

// Marker is the marker family of a [List].
type Marker string

// The marker families.
const (
	MarkerBullet     Marker = "bullet"
	MarkerDecimal    Marker = "decimal"
	MarkerLowerAlpha Marker = "lowerAlpha"
	MarkerLowerRoman Marker = "lowerRoman"
	MarkerUpperAlpha Marker = "upperAlpha"
	MarkerUpperRoman Marker = "upperRoman"
)

// Math is a displayed formula, as LaTeX without delimiters.
type Math struct {
	Text string
}

// Paragraph is a run of body text.
type Paragraph struct {
	Content []Inline
}

// Quote is quoted content, which nests.
type Quote struct {
	Blocks []Block
}

// Rule is a horizontal rule.
type Rule struct{}

// Table is a table grid. Every grid position holds exactly one [CellSlot]:
// a cell at its origin, and a covered slot at each other position its span
// covers.
type Table struct {
	// Grid holds the rows of slots. Rows may differ in length when the
	// source is ragged.
	Grid [][]CellSlot
	// HeaderRows is the number of leading header rows.
	HeaderRows int
	// Kind says whether the table holds data or lays content out.
	Kind TableKind
}

// TableKind says what a [Table] is for.
type TableKind string

// The table kinds.
const (
	// TableData is a table of data.
	TableData TableKind = "data"
	// TableLayout is layout scaffolding, such as text boxes.
	TableLayout TableKind = "layout"
)

// CellSlot is one position in a [Table] grid: a cell at its origin, or a
// position covered by a cell spanning from elsewhere.
type CellSlot struct {
	// Cell is the cell whose origin this is, or nil for a covered position.
	Cell *Cell
	// OriginCol is the column of the covering cell's origin, for a covered
	// position.
	OriginCol int
	// OriginRow is the row of the covering cell's origin, for a covered
	// position.
	OriginRow int
}

// Cell is a table cell and the positions it spans.
type Cell struct {
	// Blocks is the cell's content.
	Blocks []Block
	// ColSpan is the number of columns the cell spans, at least 1.
	ColSpan int
	// RowSpan is the number of rows the cell spans, at least 1.
	RowSpan int
}

// Inline is a span of inline content: [Anchor], [Checkbox], [Image],
// [InlineMath], [LineBreak], [Link], [NoteReference], or [Text].
type Inline interface {
	inline()
}

// Anchor is a zero-width target for links with an anchor [LinkTarget].
type Anchor struct {
	Name string
}

// Checkbox is a checkbox control.
type Checkbox struct {
	Checked bool
}

// Image is an image.
type Image struct {
	// Alt is the alternative text, or empty.
	Alt string
	// Source says where the image's bytes are.
	Source ImageSource
}

// ImageSource says where an [Image]'s bytes are.
type ImageSource struct {
	// AssetID is the index in [Document.Assets], for ImageAsset.
	AssetID int
	// Kind says which of the fields applies.
	Kind ImageSourceKind
	// URL is the image's absolute URL, for ImageExternal.
	URL string
}

// ImageSourceKind says where an [Image]'s bytes are.
type ImageSourceKind string

// The image source kinds.
const (
	// ImageAsset is an image embedded in the document, in [Document.Assets].
	ImageAsset ImageSourceKind = "asset"
	// ImageExternal is an image at an absolute URL.
	ImageExternal ImageSourceKind = "external"
	// ImageUnavailable is an image whose bytes are missing or unreadable;
	// only its alternative text remains.
	ImageUnavailable ImageSourceKind = "unavailable"
)

// InlineMath is an inline formula, as LaTeX without delimiters.
type InlineMath struct {
	Text string
}

// LineBreak is a line break inside a block.
type LineBreak struct{}

// Link is a hyperlink around its own inline content.
type Link struct {
	// Content is the link text, which may carry its own style.
	Content []Inline
	// Target says where the link points.
	Target LinkTarget
}

// LinkTarget says where a [Link] points.
type LinkTarget struct {
	// Kind says what Value holds.
	Kind LinkKind
	// Value is the URL, the relative reference, or the anchor name.
	Value string
}

// LinkKind says what a [LinkTarget] holds.
type LinkKind string

// The link kinds.
const (
	// LinkAnchor points at a [Heading]'s anchor or an [Anchor] in the
	// document.
	LinkAnchor LinkKind = "anchor"
	// LinkExternal points at an absolute URL.
	LinkExternal LinkKind = "external"
	// LinkRelative points at a relative reference, kept as written.
	LinkRelative LinkKind = "relative"
)

// NoteReference refers to the [Note] with NoteID.
type NoteReference struct {
	NoteID string
}

// Text is a run of text in one style.
type Text struct {
	Style Style
	Text  string
}

// Style is the character style of a [Text].
type Style struct {
	Bold   bool
	Code   bool
	Italic bool
	Strike bool
}

// Note is a footnote or endnote.
type Note struct {
	// Blocks is the note's content.
	Blocks []Block
	// ID is the ID that [NoteReference] carries.
	ID string
	// Kind says where the source places the note.
	Kind NoteKind
}

// NoteKind says where a source document places a [Note].
type NoteKind string

// The note kinds.
const (
	// Endnote is placed at the end of the document or section.
	Endnote NoteKind = "endnote"
	// Footnote is placed at the foot of the page that refers to it.
	Footnote NoteKind = "footnote"
)

// Asset is an embedded file, such as an image.
type Asset struct {
	// Data is the asset's bytes, as stored in the document.
	Data []byte
	// ID is the asset's index in [Document.Assets].
	ID int
	// MediaType is the asset's media type, such as "image/png".
	MediaType string
	// OriginPart is the package part or stream the asset came from.
	OriginPart string
}

func (Code) block()      {}
func (Heading) block()   {}
func (List) block()      {}
func (Math) block()      {}
func (Paragraph) block() {}
func (Quote) block()     {}
func (Rule) block()      {}
func (Table) block()     {}

func (Anchor) inline()        {}
func (Checkbox) inline()      {}
func (Image) inline()         {}
func (InlineMath) inline()    {}
func (LineBreak) inline()     {}
func (Link) inline()          {}
func (NoteReference) inline() {}
func (Text) inline()          {}
