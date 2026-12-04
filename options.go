package anydoc

// Option configures any conversion, to Markdown or to the document model.
type Option func(*settings)

// MarkdownOption configures a conversion to Markdown: an [Option], or an
// option only Markdown takes. Passing a Markdown-only option to
// [ToDocument] or [ToDocumentFile] doesn't compile.
type MarkdownOption interface {
	applyMarkdown(s *settings)
}

func (o Option) applyMarkdown(s *settings) {
	o(s)
}

// markdownOnly is an option only conversions to Markdown take.
type markdownOnly func(*settings)

func (o markdownOnly) applyMarkdown(s *settings) {
	o(s)
}

type settings struct {
	fileName string
	format   Format
	ocr      bool
}

// WithFormat names the document's format instead of detecting it. CSV has no
// signature, so bytes need WithFormat(CSV).
func WithFormat(format Format) Option {
	return func(s *settings) {
		s.format = format
	}
}

// WithFileName sets the file name sent to Firecrawl with [WithOCR], for bytes
// that came from a named upload or file. Without it, bytes are sent as
// document.pdf and files under their base name.
func WithFileName(name string) MarkdownOption {
	return markdownOnly(func(s *settings) {
		s.fileName = name
	})
}

// WithOCR sends a PDF that fails with [ErrNeedsOCR] to Firecrawl Parse and
// returns its Markdown. The document still converts locally first, so other
// documents send nothing. Firecrawl failures return an [*OCRError].
func WithOCR() MarkdownOption {
	return markdownOnly(func(s *settings) {
		s.ocr = true
	})
}

func settingsOf[O MarkdownOption](opts []O) settings {
	var s settings

	for _, opt := range opts {
		opt.applyMarkdown(&s)
	}

	return s
}
