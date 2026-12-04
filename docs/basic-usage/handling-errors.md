---
title: "Handling Errors"
description: "Tell why a conversion failed and respond to each error."
weight: 3
---

## Conversion errors

A document anydoc cannot convert fails with `*anydoc.ConvertError`. Its `Code` says why, and `errors.Is` matches it against a sentinel for each code:

| Sentinel | Code | When |
| --- | --- | --- |
| `anydoc.ErrEncrypted` | `encrypted` | The document is encrypted or password-protected |
| `anydoc.ErrIO` | `io` | anydoc could not read part of the input |
| `anydoc.ErrMalformed` | `malformed` | The document is structurally unusable. `Detail` says what was wrong and `Part` names the part when known |
| `anydoc.ErrMissingPart` | `missingPart` | A required part is missing. `Part` names it |
| `anydoc.ErrNeedsOCR` | `needsOcr` | A PDF has scanned pages. `Pages` lists them, 1-indexed, and `PageCount` counts the document's pages |
| `anydoc.ErrResourceLimit` | `resourceLimit` | The document crossed one of anydoc's safety limits, such as a zip bomb or deep nesting. `Limit` names it and `Detail` says by how much |
| `anydoc.ErrUnsupported` | `unsupported` | The format is unknown or cannot be converted. `Detail` says why |

`Message` holds anydoc's description, which `Error()` returns after an `anydoc: ` prefix:

```go
markdown, err := anydoc.MarkdownFile(ctx, "scans/contract.pdf")

var convertErr *anydoc.ConvertError

switch {
case errors.Is(err, anydoc.ErrNeedsOCR) && errors.As(err, &convertErr):
	log.Printf("pages %v of %d are scanned", convertErr.Pages, convertErr.PageCount)
case errors.Is(err, anydoc.ErrEncrypted):
	log.Print("the contract is encrypted")
case err != nil:
	return err
}
```

A later anydoc may add codes. A conversion error with a new code is still a `*ConvertError`, and matches no sentinel.

## Other errors

- `*anydoc.OCRError` means Firecrawl failed to OCR a scanned PDF sent with `anydoc.WithOCR()`. See [OCR](../advanced-usage/ocr#errors).
- `anydoc.ErrAborted` means anydoc stopped mid-conversion: a bug inside anydoc or a document too large for memory. The next conversion runs normally.
- `anydoc.ErrClosed` means the converter was closed with `Close`.
- Errors reading a file pass through unchanged, so `errors.Is(err, fs.ErrNotExist)` works.
- When the context is canceled or passes its deadline, the call returns the context's error at once. A conversion already running finishes in the background and its result is discarded. See [cancellation](../advanced-usage/how-it-works#cancellation).
