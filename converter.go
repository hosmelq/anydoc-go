package anydoc

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

// Config configures a [Converter].
type Config struct {
	// CacheDir is a directory for wazero's compilation cache. With it, a
	// process compiles the module from the cache in tens of milliseconds
	// instead of seconds; without it, compiled code stays in memory.
	CacheDir string
	// FirecrawlAPIKey is sent to Firecrawl as a bearer token when set.
	// Firecrawl accepts requests without a key at lower limits.
	FirecrawlAPIKey string
	// FirecrawlAPIURL is Firecrawl's base URL; empty means
	// https://api.firecrawl.dev.
	FirecrawlAPIURL string
	// FirecrawlTimeout bounds each Firecrawl request; zero means 300
	// seconds. It applies as a deadline on the request's context, leaving
	// HTTPClient's own timeout untouched.
	FirecrawlTimeout time.Duration
	// HTTPClient sends Firecrawl requests; nil means http.DefaultClient.
	HTTPClient *http.Client

	// memoryLimitPages caps each instance's memory in 64 KiB pages; zero
	// keeps wazero's default. Tests lower it to make conversions trap.
	memoryLimitPages uint32
}

// Converter converts documents. It is safe for concurrent use.
type Converter struct {
	firecrawl *firecrawl
	module    *module
}

// New returns a converter. It compiles anydoc's module on first use. It reads
// no environment variables.
func New(config Config) *Converter {
	return &Converter{firecrawl: newFirecrawl(config), module: newModule(config.CacheDir, config.memoryLimitPages)}
}

// Precompile compiles anydoc's module now instead of on first use, for
// applications that prefer to pay for it at startup. It returns ctx's error
// as soon as ctx is done, and the compile goes on in the background.
func (c *Converter) Precompile(ctx context.Context) error {
	_, err := c.module.compile(ctx)

	return err
}

// Close releases the compiled module and the converter's instances. Call it
// once no conversion is running; later calls return [ErrClosed].
func (c *Converter) Close(ctx context.Context) error {
	return c.module.close(ctx)
}

// Markdown converts data to Markdown. Without [WithFormat], the format is
// detected from the content.
func (c *Converter) Markdown(ctx context.Context, data []byte, opts ...MarkdownOption) (string, error) {
	s := settingsOf(opts)

	format, err := c.formatCode(ctx, s)
	if err != nil {
		return "", err
	}

	return c.markdown(ctx, data, format, 0, s, "document.pdf")
}

// MarkdownFile converts the file at path to Markdown. Without [WithFormat],
// the format is detected from the content, then from the path's extension.
func (c *Converter) MarkdownFile(ctx context.Context, path string, opts ...MarkdownOption) (string, error) {
	s := settingsOf(opts)

	format, err := c.formatCode(ctx, s)
	if err != nil {
		return "", err
	}

	data, fallback, err := readFile(path)
	if err != nil {
		return "", err
	}

	return c.markdown(ctx, data, format, fallback, s, filepath.Base(path))
}

// markdown converts data and, with [WithOCR], sends a PDF that needs OCR to
// Firecrawl under s's file name, or fileName without one.
func (c *Converter) markdown(ctx context.Context, data []byte, format, fallback uint32, s settings, fileName string) (string, error) {
	markdown, err := c.module.markdown(ctx, data, format, fallback)
	if !s.ocr || !errors.Is(err, ErrNeedsOCR) {
		return markdown, err
	}

	if s.fileName != "" {
		fileName = s.fileName
	}

	return c.firecrawl.markdown(ctx, data, fileName)
}

// ToDocument converts data to anydoc's document model. Without [WithFormat],
// the format is detected from the content. PDFs have no document model, so
// they fail with [ErrUnsupported].
func (c *Converter) ToDocument(ctx context.Context, data []byte, opts ...Option) (*Document, error) {
	format, err := c.formatCode(ctx, settingsOf(opts))
	if err != nil {
		return nil, err
	}

	return c.module.document(ctx, data, format, 0)
}

// ToDocumentFile converts the file at path to anydoc's document model.
// Without [WithFormat], the format is detected from the content, then from
// the path's extension. PDFs have no document model, so they fail with
// [ErrUnsupported].
func (c *Converter) ToDocumentFile(ctx context.Context, path string, opts ...Option) (*Document, error) {
	format, err := c.formatCode(ctx, settingsOf(opts))
	if err != nil {
		return nil, err
	}

	data, fallback, err := readFile(path)
	if err != nil {
		return nil, err
	}

	return c.module.document(ctx, data, format, fallback)
}

// FormatFromBytes detects the format from data's content with anydoc's own
// detection. It reports false for content without a signature, such as CSV.
func (c *Converter) FormatFromBytes(ctx context.Context, data []byte) (Format, bool, error) {
	code, err := c.module.detect(ctx, data)
	if err != nil {
		return "", false, err
	}

	format, ok := formatOf(code)

	return format, ok, nil
}

// formatCode returns the module's code for the format s names, or 0 to
// detect it, unless c is closed, ctx is done, or the format is unknown.
func (c *Converter) formatCode(ctx context.Context, s settings) (uint32, error) {
	if c.module.isClosed() {
		return 0, ErrClosed
	}

	if err := ctx.Err(); err != nil {
		return 0, err
	}

	if s.format != "" && s.format.code() == 0 {
		message := fmt.Sprintf("unknown format %q", s.format)

		return 0, &ConvertError{Code: "unsupported", Detail: message, Message: message}
	}

	return s.format.code(), nil
}

// readFile reads the file at path and returns it with the module's code for
// the format its extension names, or 0.
func readFile(path string) ([]byte, uint32, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, 0, err
	}

	fallback, _ := FormatFromPath(path)

	return data, fallback.code(), nil
}
