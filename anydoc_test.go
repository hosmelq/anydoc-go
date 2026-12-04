package anydoc_test

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/hosmelq/anydoc-go"
)

// Each fixture comes from anydoc's own test suite, with its expected output
// in a .md file beside it: the Markdown, or "ERROR: " and anydoc's message.
var fixtures = []struct {
	format anydoc.Format
	name   string
}{
	{anydoc.CSV, "csv-sheet.csv"},
	{anydoc.DOC, "doc-handmade-blockstyle.doc"},
	{anydoc.DOCX, "docx-handmade-tables.docx"},
	{anydoc.EPUB, "epub-handmade-features.epub"},
	{anydoc.ODP, "odp-pres.odp"},
	{anydoc.ODS, "ods-handmade-gaps.ods"},
	{anydoc.ODT, "odt-handmade-lists.odt"},
	{anydoc.PDF, "pdf-text.pdf"},
	{anydoc.PPT, "ppt-handmade-sparsenotes.ppt"},
	{anydoc.PPTX, "pptx-handmade-order.pptx"},
	{anydoc.RTF, "rtf-handmade-blockstyle.rtf"},
	{anydoc.XLSX, "xls-sheet.xls"},
	{anydoc.XLSX, "xlsx-handmade-merged.xlsx"},
}

func fixture(t *testing.T, name string) []byte {
	t.Helper()

	data, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}

	return data
}

func expected(t *testing.T, name string) string {
	t.Helper()

	return strings.TrimRight(string(fixture(t, name+".md")), "\n")
}

func assertMarkdown(t *testing.T, name, markdown string, err error) {
	t.Helper()

	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}

	if got, want := strings.TrimRight(markdown, "\n"), expected(t, name); got != want {
		t.Errorf("%s: got\n%s\nwant\n%s", name, got, want)
	}
}

func TestConvertsFilesToMarkdown(t *testing.T) {
	for _, f := range fixtures {
		markdown, err := anydoc.MarkdownFile(t.Context(), filepath.Join("testdata", f.name))
		assertMarkdown(t, f.name, markdown, err)
	}
}

func TestConvertsBytesToMarkdown(t *testing.T) {
	for _, f := range fixtures {
		var opts []anydoc.MarkdownOption
		if f.format == anydoc.CSV {
			opts = append(opts, anydoc.WithFormat(anydoc.CSV))
		}

		markdown, err := anydoc.Markdown(t.Context(), fixture(t, f.name), opts...)
		assertMarkdown(t, f.name, markdown, err)
	}
}

func TestBytesWithoutASignatureNeedTheirFormat(t *testing.T) {
	_, err := anydoc.Markdown(t.Context(), fixture(t, "csv-sheet.csv"))

	if !errors.Is(err, anydoc.ErrUnsupported) {
		t.Fatalf("got %v, want ErrUnsupported", err)
	}
}

func TestFilesFallBackToTheirExtension(t *testing.T) {
	path := filepath.Join(t.TempDir(), "report.csv")
	if err := os.WriteFile(path, []byte("name,total\nNorth,42\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	markdown, err := anydoc.MarkdownFile(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}

	if want := "| name | total |\n| --- | --- |\n| North | 42 |"; strings.TrimRight(markdown, "\n") != want {
		t.Fatalf("got %q, want %q", markdown, want)
	}
}

func TestTheNamedFormatWinsOverDetection(t *testing.T) {
	_, err := anydoc.Markdown(t.Context(), fixture(t, "docx-handmade-tables.docx"), anydoc.WithFormat(anydoc.PDF))

	var convertErr *anydoc.ConvertError
	if !errors.As(err, &convertErr) {
		t.Fatalf("got %v, want a ConvertError from parsing the DOCX as a PDF", err)
	}
}

func TestRejectsAnUnknownFormat(t *testing.T) {
	_, err := anydoc.Markdown(t.Context(), []byte("a,b\n"), anydoc.WithFormat("markdown"))

	var convertErr *anydoc.ConvertError
	if !errors.Is(err, anydoc.ErrUnsupported) || !errors.As(err, &convertErr) || convertErr.Detail != `unknown format "markdown"` {
		t.Fatalf("got %v, want an unsupported ConvertError naming the format", err)
	}
}

func TestDetectsFormatsFromContent(t *testing.T) {
	for _, f := range fixtures {
		format, ok, err := anydoc.FormatFromBytes(t.Context(), fixture(t, f.name))
		if err != nil {
			t.Fatal(err)
		}

		want, wantOK := f.format, f.format != anydoc.CSV
		if !wantOK {
			want = ""
		}

		if format != want || ok != wantOK {
			t.Errorf("%s: got (%q, %v), want (%q, %v)", f.name, format, ok, want, wantOK)
		}
	}
}

func TestDetectsFormatsFromExtensionsAndPaths(t *testing.T) {
	cases := map[string]anydoc.Format{
		"csv": anydoc.CSV, "doc": anydoc.DOC, "docm": anydoc.DOCX, "docx": anydoc.DOCX, "epub": anydoc.EPUB,
		"odp": anydoc.ODP, "ods": anydoc.ODS, "odt": anydoc.ODT, "pdf": anydoc.PDF, "pot": anydoc.PPT,
		"pps": anydoc.PPT, "ppsm": anydoc.PPTX, "ppsx": anydoc.PPTX, "ppt": anydoc.PPT, "pptm": anydoc.PPTX,
		"pptx": anydoc.PPTX, "rtf": anydoc.RTF, "xls": anydoc.XLSX, "xlsb": anydoc.XLSX, "xlsm": anydoc.XLSX,
		"xlsx": anydoc.XLSX,
	}

	for extension, want := range cases {
		for _, input := range []string{extension, "." + extension, strings.ToUpper(extension)} {
			if got, ok := anydoc.FormatFromExtension(input); got != want || !ok {
				t.Errorf("FormatFromExtension(%q) = (%q, %v), want (%q, true)", input, got, ok, want)
			}
		}

		if got, ok := anydoc.FormatFromPath("reports/q1." + extension); got != want || !ok {
			t.Errorf("FormatFromPath(%q) = (%q, %v), want (%q, true)", "reports/q1."+extension, got, ok, want)
		}
	}

	for _, input := range []string{"", ".", "md", "zip"} {
		if got, ok := anydoc.FormatFromExtension(input); ok {
			t.Errorf("FormatFromExtension(%q) = %q, want none", input, got)
		}
	}

	if got, ok := anydoc.FormatFromPath("README"); ok {
		t.Errorf("FormatFromPath(README) = %q, want none", got)
	}
}

func TestReportsWhyADocumentCannotBeConverted(t *testing.T) {
	cases := []struct {
		name     string
		sentinel error
		check    func(*anydoc.ConvertError) bool
	}{
		{"malformed-empty--errors.docx", anydoc.ErrMalformed, nil},
		{"malformed-encrypted--errors.odt", anydoc.ErrEncrypted, nil},
		{"malformed-truncated--errors.doc", anydoc.ErrMalformed, nil},
		{"malformed-truncated--errors.docx", anydoc.ErrMalformed, func(e *anydoc.ConvertError) bool {
			return strings.Contains(e.Detail, "not a readable zip archive")
		}},
		{"pdf-handmade-scanned.pdf", anydoc.ErrNeedsOCR, func(e *anydoc.ConvertError) bool {
			return slices.Equal(e.Pages, []int{1, 2}) && e.PageCount == 2
		}},
	}

	for _, c := range cases {
		_, err := anydoc.MarkdownFile(t.Context(), filepath.Join("testdata", c.name))

		var convertErr *anydoc.ConvertError
		if !errors.As(err, &convertErr) || !errors.Is(err, c.sentinel) {
			t.Errorf("%s: got %v, want a ConvertError matching %v", c.name, err, c.sentinel)

			continue
		}

		if want := expected(t, c.name); "ERROR: "+convertErr.Message != want {
			t.Errorf("%s: got message %q, want %q", c.name, convertErr.Message, want)
		}

		if c.check != nil && !c.check(convertErr) {
			t.Errorf("%s: unexpected fields %+v", c.name, convertErr)
		}
	}
}

func TestReportsResourceLimits(t *testing.T) {
	for _, name := range []string{"abuse-deepxml--errors.docx", "abuse-hugespan--errors.pptx"} {
		_, err := anydoc.MarkdownFile(t.Context(), filepath.Join("testdata", name))

		var convertErr *anydoc.ConvertError
		if !errors.Is(err, anydoc.ErrResourceLimit) || !errors.As(err, &convertErr) || convertErr.Limit == "" || convertErr.Detail == "" {
			t.Errorf("%s: got %#v, want a resourceLimit ConvertError with its limit and detail", name, err)
		}
	}
}

func TestReportsMissingParts(t *testing.T) {
	var buf bytes.Buffer

	archive := zip.NewWriter(&buf)

	w, err := archive.Create("[Content_Types].xml")
	if err != nil {
		t.Fatal(err)
	}

	_, _ = w.Write([]byte(`<?xml version="1.0"?><Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Override PartName="/word/document.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"/></Types>`))

	if err := archive.Close(); err != nil {
		t.Fatal(err)
	}

	_, err = anydoc.Markdown(t.Context(), buf.Bytes(), anydoc.WithFormat(anydoc.DOCX))

	var convertErr *anydoc.ConvertError
	if !errors.Is(err, anydoc.ErrMissingPart) || !errors.As(err, &convertErr) || convertErr.Part == "" {
		t.Fatalf("got %#v, want a missingPart ConvertError naming the part", err)
	}
}

func TestMatchesEveryCodeToItsSentinel(t *testing.T) {
	sentinels := map[string]error{
		"encrypted":     anydoc.ErrEncrypted,
		"io":            anydoc.ErrIO,
		"malformed":     anydoc.ErrMalformed,
		"missingPart":   anydoc.ErrMissingPart,
		"needsOcr":      anydoc.ErrNeedsOCR,
		"resourceLimit": anydoc.ErrResourceLimit,
		"unsupported":   anydoc.ErrUnsupported,
	}

	for code, sentinel := range sentinels {
		err := error(&anydoc.ConvertError{Code: code})

		for _, other := range sentinels {
			if errors.Is(err, other) != (other == sentinel) {
				t.Errorf("code %s: errors.Is(%v) = %v", code, other, other != sentinel)
			}
		}
	}

	if err := error(&anydoc.ConvertError{Code: "laterCode"}); errors.Is(err, anydoc.ErrUnsupported) {
		t.Error("an unknown code matched a sentinel")
	}
}

func TestPassesFileErrorsThrough(t *testing.T) {
	_, err := anydoc.MarkdownFile(t.Context(), filepath.Join(t.TempDir(), "missing.docx"))

	if !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("got %v, want fs.ErrNotExist", err)
	}
}

func TestStopsBeforeConvertingWhenTheContextIsDone(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	if _, err := anydoc.Markdown(ctx, fixture(t, "docx-handmade-tables.docx")); !errors.Is(err, context.Canceled) {
		t.Fatalf("got %v, want context.Canceled", err)
	}
}

func TestReturnsAsSoonAsTheContextIsDoneMidConversion(t *testing.T) {
	converter := anydoc.New(anydoc.Config{})

	// Compile the module first, so the deadline falls during the conversion.
	if _, err := converter.Markdown(t.Context(), []byte("a,b\n"), anydoc.WithFormat(anydoc.CSV)); err != nil {
		t.Fatal(err)
	}

	csv := bytes.Repeat([]byte("north,42,south,7\n"), 2<<20)

	// The whole conversion takes seconds, so the deadline falls during it.
	ctx, cancel := context.WithTimeout(t.Context(), 300*time.Millisecond)
	defer cancel()

	start := time.Now()

	if _, err := converter.Markdown(ctx, csv, anydoc.WithFormat(anydoc.CSV)); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("got %v, want context.DeadlineExceeded", err)
	}

	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Fatalf("returned after %v, want soon after the deadline", elapsed)
	}
}
