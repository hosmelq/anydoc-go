---
title: "OCR"
description: "Send scanned PDFs to Firecrawl for OCR and handle its failures."
weight: 2
---

A scanned PDF, or one with image-only pages that have no text for anydoc to extract, fails with `anydoc.ErrNeedsOCR`. Pass `anydoc.WithOCR()` to send such a PDF to [Firecrawl Parse](https://docs.firecrawl.dev) and get its Markdown back:

```go
markdown, err := anydoc.MarkdownFile(ctx, "scans/contract.pdf", anydoc.WithOCR())
```

The document still converts locally first, so `WithOCR()` costs nothing for documents that do not need it. Only a PDF that fails with `ErrNeedsOCR` goes to Firecrawl, whole, pages with text included. Without `WithOCR()`, it fails with `ErrNeedsOCR` and nothing is sent.

OCR produces Markdown only, so `WithOCR()` works with `Markdown` and `MarkdownFile`. Passing it to `ToDocument` or `ToDocumentFile` does not compile.

## Configuration

The package-level functions read the API key from `FIRECRAWL_API_KEY` and the base URL from `FIRECRAWL_API_URL`. Firecrawl also accepts requests without a key, at lower limits.

A converter from `anydoc.New` reads no environment variables. Set the same values in its `Config`:

```go
converter := anydoc.New(anydoc.Config{
	FirecrawlAPIKey:  os.Getenv("FIRECRAWL_API_KEY"),
	FirecrawlAPIURL:  "https://firecrawl.internal.example.com",
	FirecrawlTimeout: time.Minute,
	HTTPClient:       &http.Client{Transport: transport},
})
```

| Field | Default | Purpose |
| --- | --- | --- |
| `FirecrawlAPIKey` | None | Sent as a bearer token when set |
| `FirecrawlAPIURL` | `https://api.firecrawl.dev` | Firecrawl's base URL, for a self-hosted Firecrawl or a proxy |
| `FirecrawlTimeout` | 300 seconds | A deadline on each request's context. The client's own `Timeout` still applies |
| `HTTPClient` | `http.DefaultClient` | The client that sends each request, to route it through your own transport |

## Firecrawl requests

The request goes to `{FirecrawlAPIURL}/v2/parse`. The PDF is sent under the file's base name, or `document.pdf` for bytes. When the bytes came from a named upload or file, pass its name with `anydoc.WithFileName`:

```go
markdown, err := anydoc.Markdown(ctx, upload, anydoc.WithOCR(), anydoc.WithFileName(header.Filename))
```

When the context is canceled or passes its deadline during the request, the call returns the context's error at once.

## Errors

When Firecrawl fails, the conversion fails with `*anydoc.OCRError`. Its `Kind` says why, `Status` holds the response's status (0 when no response arrived), and `Message` holds Firecrawl's error, or `HTTP {status}` when the response has none. For `OCRConnectionFailed`, `Message` holds the client's error instead:

| Kind | When |
| --- | --- |
| `anydoc.OCRConnectionFailed` | The request got no complete response, for example because the connection failed or `FirecrawlTimeout` passed. `Err` holds the client's error |
| `anydoc.OCRInvalidAPIKey` | Firecrawl rejected the API key, with `401` |
| `anydoc.OCRMissingMarkdown` | Firecrawl responded without Markdown, or with a body that is not the expected JSON |
| `anydoc.OCROutOfCredits` | The Firecrawl account is out of credits, with `402` |
| `anydoc.OCRRateLimited` | Firecrawl limited the request rate, with `429`. Without an API key, `Error()` suggests setting `Config.FirecrawlAPIKey`, or `FIRECRAWL_API_KEY` for the package-level functions |
| `anydoc.OCRRejected` | Firecrawl responded with success but did not parse the document |
| `anydoc.OCRRequestFailed` | Firecrawl responded with another status |

Use `errors.As` to handle one of these cases:

```go
markdown, err := anydoc.MarkdownFile(ctx, "scans/contract.pdf", anydoc.WithOCR())

var ocrErr *anydoc.OCRError

switch {
case errors.As(err, &ocrErr) && ocrErr.Kind == anydoc.OCROutOfCredits:
	return "OCR is unavailable right now.", nil
case err != nil:
	return "", err
}
```

## Testing

Point `FirecrawlAPIURL` at an `httptest.Server` to test OCR without calling Firecrawl:

```go
server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	_, _ = io.WriteString(w, `{"success":true,"data":{"markdown":"# Scanned\n"}}`)
}))
defer server.Close()

converter := anydoc.New(anydoc.Config{FirecrawlAPIURL: server.URL})
```
