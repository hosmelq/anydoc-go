// Package anydoc converts Word, PowerPoint, Excel, OpenDocument, RTF, EPUB,
// CSV, and PDF documents to GitHub-Flavored Markdown, or to anydoc's document
// model, with Firecrawl's anydoc.
//
// anydoc is compiled to WebAssembly, embedded in this package, and run with
// wazero, so the package needs no cgo and works on any platform Go supports.
package anydoc

import (
	"context"
	"os"
	"sync"
)

// defaultConverter is the converter the package-level functions use. Unlike
// [New], it reads FIRECRAWL_API_KEY and FIRECRAWL_API_URL.
var defaultConverter = sync.OnceValue(func() *Converter {
	return New(Config{
		FirecrawlAPIKey: os.Getenv("FIRECRAWL_API_KEY"),
		FirecrawlAPIURL: os.Getenv("FIRECRAWL_API_URL"),
	})
})

// Markdown converts data to Markdown with the default converter.
func Markdown(ctx context.Context, data []byte, opts ...MarkdownOption) (string, error) {
	return defaultConverter().Markdown(ctx, data, opts...)
}

// MarkdownFile converts the file at path to Markdown with the default
// converter.
func MarkdownFile(ctx context.Context, path string, opts ...MarkdownOption) (string, error) {
	return defaultConverter().MarkdownFile(ctx, path, opts...)
}

// ToDocument converts data to anydoc's document model with the default
// converter.
func ToDocument(ctx context.Context, data []byte, opts ...Option) (*Document, error) {
	return defaultConverter().ToDocument(ctx, data, opts...)
}

// ToDocumentFile converts the file at path to anydoc's document model with
// the default converter.
func ToDocumentFile(ctx context.Context, path string, opts ...Option) (*Document, error) {
	return defaultConverter().ToDocumentFile(ctx, path, opts...)
}

// FormatFromBytes detects the format from data's content with the default
// converter.
func FormatFromBytes(ctx context.Context, data []byte) (Format, bool, error) {
	return defaultConverter().FormatFromBytes(ctx, data)
}
