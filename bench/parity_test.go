package main

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/hosmelq/anydoc-go"
)

// native returns the native harness the parity tests compare with, which
// mise run parity builds and names in ANYDOC_NATIVE.
func native(t *testing.T) string {
	t.Helper()

	path := os.Getenv("ANYDOC_NATIVE")
	if path == "" {
		t.Fatal("ANYDOC_NATIVE must name the native harness: run mise run parity")
	}

	return path
}

// parityFixtures returns the benchmark's fixtures and the library's other
// test documents.
func parityFixtures(t *testing.T) []string {
	t.Helper()

	documents, err := filepath.Glob(filepath.Join("..", "testdata", "*"))
	if err != nil {
		t.Fatal(err)
	}

	all := slices.Clone(paths)

	for _, path := range documents {
		if filepath.Ext(path) != ".md" && !slices.Contains(paths, path) {
			all = append(all, path)
		}
	}

	return all
}

func TestParity(t *testing.T) {
	native := native(t)
	converter := anydoc.New(anydoc.Config{})

	t.Cleanup(func() { _ = converter.Close(context.Background()) })

	for _, path := range parityFixtures(t) {
		t.Run(filepath.Base(path), func(t *testing.T) {
			t.Parallel()

			want, err := exec.Command(native, "report", path).Output()
			if err != nil {
				t.Fatalf("native harness: %v", err)
			}

			if got := report(t, converter, path); got != string(want) {
				t.Errorf("the library's report differs from native anydoc's:\n%s", firstDifference(got, string(want)))
			}
		})
	}
}

func TestFormatFromExtensionParity(t *testing.T) {
	extensions := []string{
		"", "csv", "doc", "docm", "docx", "epub", "odp", "ods", "odt", "pdf", "pot", "pps", "ppsm", "ppsx",
		"ppt", "pptm", "pptx", "rtf", "xls", "xlsb", "xlsm", "xlsx",
		"CSV", "Docx", "PDF", "XlsX",
		"doc.", "docxx", "htm", "html", "md", "odg", "pdfa", "txt", "xml", "zip",
	}

	out, err := exec.Command(native(t), append([]string{"extensions"}, extensions...)...).Output()
	if err != nil {
		t.Fatalf("native harness: %v", err)
	}

	lines := strings.Split(strings.TrimSuffix(string(out), "\n"), "\n")
	if len(lines) != len(extensions) {
		t.Fatalf("native harness printed %d lines for %d extensions", len(lines), len(extensions))
	}

	for i, extension := range extensions {
		want := strings.TrimPrefix(lines[i], extension+"\t")

		// anydoc takes the extension without its dot; FormatFromExtension
		// also accepts one.
		for _, input := range []string{extension, "." + extension} {
			format, ok := anydoc.FormatFromExtension(input)

			got := string(format)
			if !ok {
				got = "none"
			}

			if got != want {
				t.Errorf("FormatFromExtension(%q) = %s, anydoc's from_extension(%q) = %s", input, got, extension, want)
			}
		}
	}
}

// report writes the detected format, the Markdown, and the document model
// for the file at path, in the form the native harness's report.rs writes.
func report(t *testing.T, converter *anydoc.Converter, path string) string {
	t.Helper()

	ctx := context.Background()

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	var b strings.Builder

	format, ok, err := converter.FormatFromBytes(ctx, data)
	if err != nil {
		t.Fatal(err)
	}

	if !ok {
		format = "none"
	}

	fmt.Fprintf(&b, "detect %s\n", format)

	markdown, err := converter.MarkdownFile(ctx, path)
	if err != nil {
		writeError(t, &b, "markdown", err)
	} else {
		fmt.Fprintf(&b, "markdown %d\n%s\n", len(markdown), markdown)
	}

	doc, err := converter.ToDocumentFile(ctx, path)
	if err != nil {
		writeError(t, &b, "document", err)
	} else {
		b.WriteString("document\n")
		writeDocument(&b, doc)
	}

	return b.String()
}

func writeError(t *testing.T, b *strings.Builder, section string, err error) {
	t.Helper()

	var convertErr *anydoc.ConvertError
	if !errors.As(err, &convertErr) {
		t.Fatalf("%s: %v", section, err)
	}

	pages := make([]string, len(convertErr.Pages))
	for i, page := range convertErr.Pages {
		pages[i] = strconv.Itoa(page)
	}

	fmt.Fprintf(b, "%s error code=%s message=%s detail=%s part=%s limit=%s pageCount=%d pages=[%s]\n",
		section, quote(convertErr.Code), quote(convertErr.Message), quote(convertErr.Detail), quote(convertErr.Part),
		quote(convertErr.Limit), convertErr.PageCount, strings.Join(pages, ","))
}

func writeDocument(b *strings.Builder, doc *anydoc.Document) {
	writeBlocks(b, 1, doc.Blocks)

	for _, note := range doc.Notes {
		line(b, 1, "note id=%s kind=%s", quote(note.ID), note.Kind)
		writeBlocks(b, 2, note.Blocks)
	}

	for _, asset := range doc.Assets {
		line(b, 1, "asset id=%d mediaType=%s originPart=%s data=%s",
			asset.ID, quote(asset.MediaType), quote(asset.OriginPart), hex.EncodeToString(asset.Data))
	}
}

func writeBlocks(b *strings.Builder, depth int, blocks []anydoc.Block) {
	for _, block := range blocks {
		switch block := block.(type) {
		case anydoc.Heading:
			line(b, depth, "heading level=%d anchor=%s", block.Level, optional(block.Anchor))
			writeInlines(b, depth+1, block.Content)
		case anydoc.Paragraph:
			line(b, depth, "paragraph")
			writeInlines(b, depth+1, block.Content)
		case anydoc.List:
			line(b, depth, "list marker=%s start=%d", block.Marker, block.Start)

			for _, item := range block.Items {
				line(b, depth+1, "item label=%s", optional(item.MarkerLabel))
				writeBlocks(b, depth+2, item.Blocks)
			}
		case anydoc.Table:
			line(b, depth, "table headerRows=%d kind=%s", block.HeaderRows, block.Kind)

			for _, row := range block.Grid {
				line(b, depth+1, "row")

				for _, slot := range row {
					if slot.Cell == nil {
						line(b, depth+2, "covered originRow=%d originCol=%d", slot.OriginRow, slot.OriginCol)

						continue
					}

					line(b, depth+2, "cell colSpan=%d rowSpan=%d", slot.Cell.ColSpan, slot.Cell.RowSpan)
					writeBlocks(b, depth+3, slot.Cell.Blocks)
				}
			}
		case anydoc.Quote:
			line(b, depth, "quote")
			writeBlocks(b, depth+1, block.Blocks)
		case anydoc.Code:
			line(b, depth, "code lang=%s text=%s", optional(block.Lang), quote(block.Text))
		case anydoc.Rule:
			line(b, depth, "rule")
		case anydoc.Math:
			line(b, depth, "math text=%s", quote(block.Text))
		default:
			panic(fmt.Sprintf("unknown block %T", block))
		}
	}
}

func writeInlines(b *strings.Builder, depth int, inlines []anydoc.Inline) {
	for _, inline := range inlines {
		switch inline := inline.(type) {
		case anydoc.Text:
			line(b, depth, "text bold=%t code=%t italic=%t strike=%t text=%s",
				inline.Style.Bold, inline.Style.Code, inline.Style.Italic, inline.Style.Strike, quote(inline.Text))
		case anydoc.Link:
			line(b, depth, "link kind=%s value=%s", inline.Target.Kind, quote(inline.Target.Value))
			writeInlines(b, depth+1, inline.Content)
		case anydoc.Image:
			var source string

			switch inline.Source.Kind {
			case anydoc.ImageAsset:
				source = "asset:" + strconv.Itoa(inline.Source.AssetID)
			case anydoc.ImageExternal:
				source = "external:" + quote(inline.Source.URL)
			default:
				source = string(inline.Source.Kind)
			}

			line(b, depth, "image alt=%s source=%s", quote(inline.Alt), source)
		case anydoc.Anchor:
			line(b, depth, "anchor name=%s", quote(inline.Name))
		case anydoc.NoteReference:
			line(b, depth, "noteReference id=%s", quote(inline.NoteID))
		case anydoc.LineBreak:
			line(b, depth, "lineBreak")
		case anydoc.InlineMath:
			line(b, depth, "inlineMath text=%s", quote(inline.Text))
		case anydoc.Checkbox:
			line(b, depth, "checkbox checked=%t", inline.Checked)
		default:
			panic(fmt.Sprintf("unknown inline %T", inline))
		}
	}
}

func line(b *strings.Builder, depth int, format string, args ...any) {
	b.WriteString(strings.Repeat("  ", depth))
	fmt.Fprintf(b, format, args...)
	b.WriteByte('\n')
}

// optional writes an optional string. The model can't tell an empty string
// from a missing one, so both are none, which native anydoc writes only for
// a missing one: the report differs if anydoc ever returns an empty string.
func optional(value string) string {
	if value == "" {
		return "none"
	}

	return quote(value)
}

var quoter = strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`, "\r", `\r`)

func quote(value string) string {
	return `"` + quoter.Replace(value) + `"`
}

// firstDifference shows the first line where got and want differ.
func firstDifference(got, want string) string {
	gotLines, wantLines := strings.Split(got, "\n"), strings.Split(want, "\n")

	for i := range max(len(gotLines), len(wantLines)) {
		var g, w string

		if i < len(gotLines) {
			g = gotLines[i]
		}

		if i < len(wantLines) {
			w = wantLines[i]
		}

		if g != w {
			return fmt.Sprintf("line %d\n  go:     %s\n  native: %s", i+1, g, w)
		}
	}

	return "same lines"
}
