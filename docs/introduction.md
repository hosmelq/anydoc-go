---
title: "Introduction"
description: "anydoc for Go converts Word, PowerPoint, Excel, OpenDocument, RTF, EPUB, CSV, and PDF files to Markdown from Go."
weight: 1
---

anydoc for Go converts Word, PowerPoint, Excel, OpenDocument, RTF, EPUB, CSV, and PDF files to GitHub-Flavored Markdown, or to anydoc's document model, with [anydoc](https://github.com/firecrawl/anydoc). anydoc is compiled to WebAssembly and embedded in the package, so it needs only Go: no cgo, no system libraries, and no binaries to install.

## Quick start

After [installing the package](installation), convert a file:

```go
package main

import (
	"context"
	"fmt"
	"log"

	"github.com/hosmelq/anydoc-go"
)

func main() {
	markdown, err := anydoc.MarkdownFile(context.Background(), "report.docx")
	if err != nil {
		log.Fatal(err)
	}

	fmt.Print(markdown)
}
```

## Supported formats

| Format | Extensions |
| --- | --- |
| CSV | `.csv` |
| EPUB | `.epub` |
| Excel | `.xls`, `.xlsb`, `.xlsm`, `.xlsx` |
| OpenDocument | `.odp`, `.ods`, `.odt` |
| PDF | `.pdf` |
| PowerPoint | `.pot`, `.pps`, `.ppsm`, `.ppsx`, `.ppt`, `.pptm`, `.pptx` |
| Rich Text Format | `.rtf` |
| Word | `.doc`, `.docm`, `.docx` |

## Next steps

- [Converting documents](basic-usage/converting-documents) covers files, bytes, and formats.
- [Document model](basic-usage/document-model) covers the blocks, inlines, tables, notes, and assets of a document.
- [Handling errors](basic-usage/handling-errors) explains why a conversion fails and how to respond.
- [How it works](advanced-usage/how-it-works) explains how the package runs anydoc.
- [OCR](advanced-usage/ocr) sends scanned PDFs to Firecrawl.
- [Performance](advanced-usage/performance) compares the package's speed with native anydoc's.
