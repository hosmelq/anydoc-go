---
title: "Document Model"
description: "Convert documents to anydoc's document model and walk its blocks, inlines, tables, notes, and assets."
weight: 2
---

Markdown is one rendering of a document. anydoc first parses each document into a model of typed blocks and inlines, and `anydoc.ToDocument` and `anydoc.ToDocumentFile` return that model, for programs that need the structure: headings with their levels, table cells with their spans, or the bytes of embedded images.

## Converting

`anydoc.ToDocumentFile(ctx, path)` and `anydoc.ToDocument(ctx, data)` work like `MarkdownFile` and `Markdown`, including the format detection and `anydoc.WithFormat`, and return a `*anydoc.Document`:

```go
doc, err := anydoc.ToDocumentFile(ctx, "slides.pptx")

doc, err = anydoc.ToDocument(ctx, data, anydoc.WithFormat(anydoc.CSV))
```

A converter has the same methods. PDFs convert to Markdown directly and have no document model, so they fail with `anydoc.ErrUnsupported`.

Options that only apply to Markdown are `anydoc.MarkdownOption` values, which `ToDocument` and `ToDocumentFile` do not accept, so passing one does not compile.

## Documents

A `Document` has three fields:

| Field | Holds |
| --- | --- |
| `Assets` | The embedded files, such as images, with their bytes |
| `Blocks` | The body, in reading order |
| `Notes` | The footnotes and endnotes |

## Blocks

`Block` is an interface that only this package's block types implement. Walk the body with a type switch:

```go
for _, block := range doc.Blocks {
	switch block := block.(type) {
	case anydoc.Heading:
		fmt.Println("heading", block.Level)
	case anydoc.Table:
		fmt.Println("table with", len(block.Grid), "rows")
	}
}
```

| Type | Fields |
| --- | --- |
| `Code` | `Lang`, empty when the source names none, and `Text` |
| `Heading` | `Anchor`, empty unless the document links to the heading, `Content`, and `Level`, from 1 |
| `List` | `Items`, `Marker`, and `Start`, the number of the first item |
| `Math` | `Text`, a displayed formula as LaTeX without delimiters |
| `Paragraph` | `Content` |
| `Quote` | `Blocks` |
| `Rule` | None |
| `Table` | `Grid`, `HeaderRows`, and `Kind` |

A `ListItem` holds `Blocks`, which may include nested lists, and `MarkerLabel`, the literal marker when the source numbering cannot be rebuilt from the list's marker, such as `1-a)`. `Marker` is one of `MarkerBullet`, `MarkerDecimal`, `MarkerLowerAlpha`, `MarkerLowerRoman`, `MarkerUpperAlpha`, and `MarkerUpperRoman`.

## Inlines

`Inline` is an interface that only this package's inline types implement:

| Type | Fields |
| --- | --- |
| `Anchor` | `Name`, a target for links within the document |
| `Checkbox` | `Checked` |
| `Image` | `Alt` and `Source` |
| `InlineMath` | `Text`, an inline formula as LaTeX without delimiters |
| `LineBreak` | None |
| `Link` | `Content` and `Target` |
| `NoteReference` | `NoteID`, the `ID` of a note in `Document.Notes` |
| `Text` | `Style` and `Text` |

`Style` has the `Bold`, `Code`, `Italic`, and `Strike` flags.

A link's `Target` has a `Kind` and a `Value`: `LinkExternal` for an absolute URL, `LinkRelative` for a relative reference kept as written, and `LinkAnchor` for the name of an `Anchor` or a heading's `Anchor`.

An image's `Source` has a `Kind`: `ImageAsset` with the asset's index in `Document.Assets` in `AssetID`, `ImageExternal` with the image's address in `URL`, or `ImageUnavailable` when the bytes are missing and only the alternative text remains.

## Tables

`Table.Grid` holds the rows of the table, and every position in a row holds one `CellSlot`. A cell that spans several positions appears once, at its origin, where `CellSlot.Cell` holds its `Blocks`, `ColSpan`, and `RowSpan`. Each other position it covers has a nil `Cell`, and `OriginRow` and `OriginCol` point at the origin:

```go
for _, row := range table.Grid {
	for _, slot := range row {
		if slot.Cell == nil {
			continue // covered by the cell at slot.OriginRow, slot.OriginCol
		}

		fmt.Println(slot.Cell.ColSpan, slot.Cell.RowSpan)
	}
}
```

`HeaderRows` counts the leading header rows. `Kind` is `TableData`, or `TableLayout` for tables the source uses to place content.

## Notes and assets

A `Note` has `Blocks`, the `ID` that `NoteReference` carries, and a `Kind`, `Footnote` or `Endnote`.

An `Asset` has its bytes in `Data`, its `MediaType`, such as `image/png`, the package part it came from in `OriginPart`, and its `ID`, which is its index in `Document.Assets`. A document holds the bytes of everything it embeds, so it stays usable without the source file.
