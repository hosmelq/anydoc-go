---
title: "Converting Documents"
description: "Convert files and bytes to Markdown, and name or detect their format."
weight: 1
---

`anydoc.MarkdownFile` converts a file and `anydoc.Markdown` converts bytes you already hold. Both take a `context.Context` and return the Markdown as a `string`.

## Files

`anydoc.MarkdownFile(ctx, path)` reads the file and converts it:

```go
markdown, err := anydoc.MarkdownFile(ctx, "reports/q1.docx")
```

The format is detected from the content, then from the path's extension, so a CSV file converts without naming its format.

## Bytes

`anydoc.Markdown(ctx, data)` converts bytes:

```go
markdown, err := anydoc.Markdown(ctx, data)
```

Bytes have no extension, so the format is detected from the content alone. CSV carries no signature, so name it:

```go
markdown, err := anydoc.Markdown(ctx, data, anydoc.WithFormat(anydoc.CSV))
```

## Formats

`anydoc.WithFormat` names the format instead of detecting it. The formats are `anydoc.CSV`, `DOC`, `DOCX`, `EPUB`, `ODP`, `ODS`, `ODT`, `PDF`, `PPT`, `PPTX`, `RTF`, and `XLSX`, which stands for every Excel workbook. Each `Format` is a string with the format's name, such as `"docx"`.

Detect a format without converting:

```go
format, ok, err := anydoc.FormatFromBytes(ctx, data) // anydoc's detection, from the content
format, ok = anydoc.FormatFromExtension(".docx")      // case-insensitive, dot optional
format, ok = anydoc.FormatFromPath("reports/q1.pptx")
```

`ok` is false when nothing is recognized, such as CSV content. `FormatFromBytes` runs anydoc's own detection, so it agrees with the conversion; its error reports a canceled or expired context, or a module that failed to load or stopped.

## Converters

The package-level functions use a default converter. `anydoc.New(anydoc.Config{})` creates your own, with the same methods:

```go
converter := anydoc.New(anydoc.Config{})

markdown, err := converter.MarkdownFile(ctx, "reports/q1.docx")
```

A converter is safe for concurrent use. [How it works](../advanced-usage/how-it-works) covers compiling at startup, caching compiled code on disk, and releasing a converter.

To work with a document's structure instead of its Markdown, convert it to the [document model](document-model).
