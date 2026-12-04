package anydoc

import (
	"encoding/binary"
)

// decodeDocument reads the shim's encoding of a document (wasm/src/document.rs):
// a little-endian uint32 length, the structure and text, then the assets'
// bytes. body is a view of the module's memory, so the text is copied into
// one string that every decoded string shares, and each asset into its own
// slice.
func decodeDocument(body []byte) *Document {
	length := binary.LittleEndian.Uint32(body)
	d := decoder{data: body[4+length:], text: string(body[4 : 4+length])}

	doc := &Document{Blocks: d.blocks()}

	if n := d.int(); n > 0 {
		doc.Notes = make([]Note, n)
		for i := range doc.Notes {
			doc.Notes[i] = Note{ID: d.string(), Kind: noteKinds[d.byte()], Blocks: d.blocks()}
		}
	}

	if n := d.int(); n > 0 {
		doc.Assets = make([]Asset, n)
		for i := range doc.Assets {
			doc.Assets[i] = Asset{ID: d.int(), MediaType: d.string(), OriginPart: d.string(), Data: d.bytes()}
		}
	}

	return doc
}

var (
	imageKinds = [...]ImageSourceKind{ImageExternal, ImageAsset, ImageUnavailable}
	linkKinds  = [...]LinkKind{LinkExternal, LinkRelative, LinkAnchor}
	markers    = [...]Marker{MarkerBullet, MarkerDecimal, MarkerLowerAlpha, MarkerUpperAlpha, MarkerLowerRoman, MarkerUpperRoman}
	noteKinds  = [...]NoteKind{Footnote, Endnote}
	tableKinds = [...]TableKind{TableData, TableLayout}
)

// decoder walks the encoding, which the shim and this package change
// together. Struct literals list their
// fields in the encoding's order, because Go evaluates the calls in them
// left to right.
type decoder struct {
	data []byte
	pos  int
	text string
}

func (d *decoder) blocks() []Block {
	n := d.int()
	if n == 0 {
		return nil
	}

	blocks := make([]Block, n)
	for i := range blocks {
		blocks[i] = d.block()
	}

	return blocks
}

func (d *decoder) block() Block {
	switch d.byte() {
	case 0:
		return Heading{Level: d.int(), Anchor: d.string(), Content: d.inlines()}
	case 1:
		return Paragraph{Content: d.inlines()}
	case 2:
		list := List{Marker: markers[d.byte()], Start: d.uint()}

		list.Items = make([]ListItem, d.int())
		for i := range list.Items {
			list.Items[i] = ListItem{Blocks: d.blocks(), MarkerLabel: d.string()}
		}

		return list
	case 3:
		table := Table{HeaderRows: d.int(), Kind: tableKinds[d.byte()]}

		table.Grid = make([][]CellSlot, d.int())
		for i := range table.Grid {
			row := make([]CellSlot, d.int())
			for j := range row {
				row[j] = d.slot()
			}

			table.Grid[i] = row
		}

		return table
	case 4:
		return Quote{Blocks: d.blocks()}
	case 5:
		return Code{Lang: d.string(), Text: d.string()}
	case 6:
		return Math{Text: d.string()}
	case 7:
		return Rule{}
	default:
		panic("anydoc: unknown tag in the document encoding")
	}
}

func (d *decoder) slot() CellSlot {
	if d.byte() == 1 {
		return CellSlot{OriginRow: d.int(), OriginCol: d.int()}
	}

	return CellSlot{Cell: &Cell{Blocks: d.blocks(), ColSpan: d.int(), RowSpan: d.int()}}
}

func (d *decoder) inlines() []Inline {
	n := d.int()
	if n == 0 {
		return nil
	}

	inlines := make([]Inline, n)
	for i := range inlines {
		inlines[i] = d.inline()
	}

	return inlines
}

func (d *decoder) inline() Inline {
	switch d.byte() {
	case 0:
		style := d.byte()

		return Text{
			Style: Style{Bold: style&1 != 0, Code: style&8 != 0, Italic: style&2 != 0, Strike: style&4 != 0},
			Text:  d.string(),
		}
	case 1:
		target := LinkTarget{Kind: linkKinds[d.byte()], Value: d.string()}

		return Link{Target: target, Content: d.inlines()}
	case 2:
		image := Image{Alt: d.string(), Source: ImageSource{Kind: imageKinds[d.byte()]}}

		switch image.Source.Kind {
		case ImageAsset:
			image.Source.AssetID = d.int()
		case ImageExternal:
			image.Source.URL = d.string()
		case ImageUnavailable:
		}

		return image
	case 3:
		return Anchor{Name: d.string()}
	case 4:
		return NoteReference{NoteID: d.string()}
	case 5:
		return LineBreak{}
	case 6:
		return InlineMath{Text: d.string()}
	case 7:
		return Checkbox{Checked: d.byte() != 0}
	default:
		panic("anydoc: unknown tag in the document encoding")
	}
}

func (d *decoder) byte() byte {
	b := d.text[d.pos]
	d.pos++

	return b
}

// uint reads an unsigned LEB128 integer.
func (d *decoder) uint() uint64 {
	var value uint64

	for shift := 0; ; shift += 7 {
		b := d.byte()
		value |= uint64(b&0x7f) << shift

		if b < 0x80 {
			return value
		}
	}
}

func (d *decoder) int() int {
	return int(d.uint())
}

func (d *decoder) string() string {
	n := d.int()
	s := d.text[d.pos : d.pos+n]
	d.pos += n

	return s
}

func (d *decoder) bytes() []byte {
	n := d.int()
	b := make([]byte, n)
	copy(b, d.data[:n])
	d.data = d.data[n:]

	return b
}
