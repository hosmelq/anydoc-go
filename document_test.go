package anydoc_test

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/hosmelq/anydoc-go"
)

func assertDocument(t *testing.T, name string, got *anydoc.Document, err error, want *anydoc.Document) {
	t.Helper()

	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}

	if !reflect.DeepEqual(got, want) {
		t.Errorf("%s: got\n%#v\nwant\n%#v", name, got, want)
	}
}

func TestConvertsBytesToTheDocumentModel(t *testing.T) {
	doc, err := anydoc.ToDocument(t.Context(), []byte("Name,Age\nAda,36\n"), anydoc.WithFormat(anydoc.CSV))

	cell := func(text string) anydoc.CellSlot {
		return anydoc.CellSlot{Cell: &anydoc.Cell{
			Blocks:  []anydoc.Block{anydoc.Paragraph{Content: []anydoc.Inline{anydoc.Text{Text: text}}}},
			ColSpan: 1,
			RowSpan: 1,
		}}
	}

	assertDocument(t, "csv", doc, err, &anydoc.Document{
		Blocks: []anydoc.Block{anydoc.Table{
			Grid:       [][]anydoc.CellSlot{{cell("Name"), cell("Age")}, {cell("Ada"), cell("36")}},
			HeaderRows: 1,
			Kind:       anydoc.TableData,
		}},
	})
}

func TestConvertsFilesToTheDocumentModel(t *testing.T) {
	doc, err := anydoc.ToDocumentFile(t.Context(), filepath.Join("testdata", "docx-text.docx"))

	png := archived(t, "docx-text.docx", "word/media/image1.png")

	assertDocument(t, "docx-text.docx", doc, err, &anydoc.Document{
		Assets: []anydoc.Asset{
			{Data: png, ID: 0, MediaType: "image/png", OriginPart: "word/media/image1.png"},
		},
		Blocks: []anydoc.Block{
			anydoc.Heading{Content: []anydoc.Inline{anydoc.Text{Text: "Fixture Document"}}, Level: 1},
			anydoc.Paragraph{Content: []anydoc.Inline{anydoc.Text{Text: "Plain paragraph with "}, anydoc.Text{Style: anydoc.Style{Bold: true}, Text: "bold"}, anydoc.Text{Text: ", "}, anydoc.Text{Style: anydoc.Style{Italic: true}, Text: "italic"}, anydoc.Text{Text: ", and "}, anydoc.Text{Style: anydoc.Style{Strike: true}, Text: "struck"}, anydoc.Text{Text: " runs."}}},
			anydoc.Paragraph{Content: []anydoc.Inline{anydoc.Text{Style: anydoc.Style{Bold: true}, Text: "Style-bold paragraph with a "}, anydoc.Text{Style: anydoc.Style{Bold: true}, Text: "NotBold-styled span"}, anydoc.Text{Style: anydoc.Style{Bold: true}, Text: " inside."}}},
			anydoc.Heading{Content: []anydoc.Inline{anydoc.Text{Text: "Lists"}}, Level: 2},
			anydoc.List{Items: []anydoc.ListItem{
				{Blocks: []anydoc.Block{
					anydoc.Paragraph{Content: []anydoc.Inline{anydoc.Text{Text: "First numbered"}}},
				}},
				{Blocks: []anydoc.Block{
					anydoc.Paragraph{Content: []anydoc.Inline{anydoc.Text{Text: "Second numbered"}}},
					anydoc.List{Items: []anydoc.ListItem{
						{Blocks: []anydoc.Block{
							anydoc.Paragraph{Content: []anydoc.Inline{anydoc.Text{Text: "Alpha sub one"}}},
						}, MarkerLabel: "a)"},
						{Blocks: []anydoc.Block{
							anydoc.Paragraph{Content: []anydoc.Inline{anydoc.Text{Text: "Alpha sub two"}}},
							anydoc.List{Items: []anydoc.ListItem{
								{Blocks: []anydoc.Block{
									anydoc.Paragraph{Content: []anydoc.Inline{anydoc.Text{Text: "Roman sub sub"}}},
								}},
							}, Marker: anydoc.MarkerLowerRoman, Start: 1},
						}, MarkerLabel: "b)"},
					}, Marker: anydoc.MarkerLowerAlpha, Start: 1},
				}},
				{Blocks: []anydoc.Block{
					anydoc.Paragraph{Content: []anydoc.Inline{anydoc.Text{Text: "Third numbered"}}},
				}},
			}, Marker: anydoc.MarkerDecimal, Start: 1},
			anydoc.Paragraph{Content: []anydoc.Inline{anydoc.Text{Text: "Interrupting paragraph between lists."}}},
			anydoc.List{Items: []anydoc.ListItem{
				{Blocks: []anydoc.Block{
					anydoc.Paragraph{Content: []anydoc.Inline{anydoc.Text{Text: "Fourth, continuing the count"}}},
				}},
			}, Marker: anydoc.MarkerDecimal, Start: 4},
			anydoc.List{Items: []anydoc.ListItem{
				{Blocks: []anydoc.Block{
					anydoc.Paragraph{Content: []anydoc.Inline{anydoc.Text{Text: "Roman starting at four"}}},
				}},
			}, Marker: anydoc.MarkerUpperRoman, Start: 4},
			anydoc.List{Items: []anydoc.ListItem{
				{Blocks: []anydoc.Block{
					anydoc.Paragraph{Content: []anydoc.Inline{anydoc.Text{Text: "Roman five"}}},
				}},
			}, Marker: anydoc.MarkerUpperRoman, Start: 1},
			anydoc.List{Items: []anydoc.ListItem{
				{Blocks: []anydoc.Block{
					anydoc.Paragraph{Content: []anydoc.Inline{anydoc.Text{Text: "Bullet one"}}},
				}},
				{Blocks: []anydoc.Block{
					anydoc.Paragraph{Content: []anydoc.Inline{anydoc.Text{Text: "Bullet two"}}},
					anydoc.List{Items: []anydoc.ListItem{
						{Blocks: []anydoc.Block{
							anydoc.Paragraph{Content: []anydoc.Inline{anydoc.Text{Text: "Nested bullet"}}},
						}},
					}, Marker: anydoc.MarkerBullet, Start: 1},
				}},
			}, Marker: anydoc.MarkerBullet, Start: 1},
			anydoc.Heading{Content: []anydoc.Inline{anydoc.Text{Text: "Table"}}, Level: 2},
			anydoc.Table{Grid: [][]anydoc.CellSlot{
				{
					{Cell: &anydoc.Cell{Blocks: []anydoc.Block{
						anydoc.Paragraph{Content: []anydoc.Inline{anydoc.Text{Text: "Wide head"}}},
					}, ColSpan: 2, RowSpan: 1}},
					{OriginCol: 0, OriginRow: 0},
					{Cell: &anydoc.Cell{Blocks: []anydoc.Block{
						anydoc.Paragraph{Content: []anydoc.Inline{anydoc.Text{Text: "End"}}},
					}, ColSpan: 1, RowSpan: 1}},
				},
				{
					{Cell: &anydoc.Cell{Blocks: []anydoc.Block{
						anydoc.Paragraph{Content: []anydoc.Inline{anydoc.Text{Text: "Tall"}}},
					}, ColSpan: 1, RowSpan: 2}},
					{Cell: &anydoc.Cell{Blocks: []anydoc.Block{
						anydoc.Paragraph{Content: []anydoc.Inline{anydoc.Text{Text: "B2"}}},
					}, ColSpan: 1, RowSpan: 1}},
					{Cell: &anydoc.Cell{Blocks: []anydoc.Block{
						anydoc.Paragraph{Content: []anydoc.Inline{anydoc.Text{Text: "C2"}}},
					}, ColSpan: 1, RowSpan: 1}},
				},
				{
					{OriginCol: 0, OriginRow: 1},
					{Cell: &anydoc.Cell{Blocks: []anydoc.Block{
						anydoc.Paragraph{Content: []anydoc.Inline{anydoc.Text{Text: "B3"}}},
					}, ColSpan: 1, RowSpan: 1}},
					{Cell: &anydoc.Cell{Blocks: []anydoc.Block{
						anydoc.Paragraph{Content: []anydoc.Inline{anydoc.Text{Text: "C3"}}},
					}, ColSpan: 1, RowSpan: 1}},
				},
			}, HeaderRows: 0, Kind: anydoc.TableData},
			anydoc.Heading{Content: []anydoc.Inline{anydoc.Text{Text: "Notes and special text"}}, Level: 2},
			anydoc.Paragraph{Content: []anydoc.Inline{anydoc.Text{Text: "Music clef 𝄞 appears before this footnote"}, anydoc.NoteReference{NoteID: "fn2"}, anydoc.Text{Text: " reference."}}},
			anydoc.Paragraph{Content: []anydoc.Inline{anydoc.Text{Text: "An endnote follows here"}, anydoc.NoteReference{NoteID: "en2"}, anydoc.Text{Text: "."}}},
			anydoc.Paragraph{Content: []anydoc.Inline{anydoc.Text{Text: "Persian with ZWNJ: "}, anydoc.Text{Text: "می\u200cخواهم"}, anydoc.Text{Text: ". Family emoji: 👨\u200d👩\u200d👧."}}},
			anydoc.Paragraph{Content: []anydoc.Inline{anydoc.Text{Text: "Markdown specials: *stars* _under_ [bracket] `tick` #hash 1. dotted | pipe."}}},
			anydoc.Heading{Content: []anydoc.Inline{anydoc.Text{Text: "Links and anchors"}}, Level: 2},
			anydoc.Paragraph{Content: []anydoc.Inline{anydoc.Text{Text: "External link to "}, anydoc.Link{Content: []anydoc.Inline{anydoc.Text{Text: "example"}}, Target: anydoc.LinkTarget{Kind: anydoc.LinkExternal, Value: "https://example.com/page"}}, anydoc.Text{Text: "."}}},
			anydoc.Paragraph{Content: []anydoc.Inline{anydoc.Text{Text: "Relative link to "}, anydoc.Link{Content: []anydoc.Inline{anydoc.Text{Text: "a sibling file"}}, Target: anydoc.LinkTarget{Kind: anydoc.LinkRelative, Value: "../../fixture-src/sibling.odt"}}, anydoc.Text{Text: "."}}},
			anydoc.Paragraph{Content: []anydoc.Inline{anydoc.Anchor{Name: "plainmark"}, anydoc.Text{Text: "This plain paragraph carries a bookmark."}}},
			anydoc.Paragraph{Content: []anydoc.Inline{anydoc.Text{Text: "Jump to "}, anydoc.Link{Content: []anydoc.Inline{anydoc.Text{Text: "the bookmarked paragraph"}}, Target: anydoc.LinkTarget{Kind: anydoc.LinkAnchor, Value: "plainmark"}}, anydoc.Text{Text: "."}}},
			anydoc.Heading{Content: []anydoc.Inline{anydoc.Text{Text: "Objects"}}, Level: 2},
			anydoc.Paragraph{Content: []anydoc.Inline{anydoc.Text{Text: "Inline image: "}, anydoc.Image{Alt: "tiny red dot", Source: anydoc.ImageSource{AssetID: 0, Kind: anydoc.ImageAsset}}, anydoc.Text{Text: " done."}}},
			anydoc.Paragraph{Content: []anydoc.Inline{anydoc.Text{Text: "Text box: "}, anydoc.Text{Text: " after the box."}}},
			anydoc.Paragraph{Content: []anydoc.Inline{anydoc.Text{Text: "Inside the text box."}}},
			anydoc.Heading{Content: []anydoc.Inline{anydoc.Text{Text: "Quote and code"}}, Level: 2},
			anydoc.Paragraph{Content: []anydoc.Inline{anydoc.Text{Text: "Value below one millionth: 0.0000004 should survive."}}},
		},
		Notes: []anydoc.Note{
			{Blocks: []anydoc.Block{
				anydoc.Paragraph{Content: []anydoc.Inline{anydoc.Text{Text: " "}, anydoc.Text{Text: "Footnote after an astral character."}}},
			}, ID: "fn2", Kind: anydoc.Footnote},
			{Blocks: []anydoc.Block{
				anydoc.Paragraph{Content: []anydoc.Inline{anydoc.Text{Text: " "}, anydoc.Text{Text: "Endnote body text."}}},
			}, ID: "en2", Kind: anydoc.Endnote},
		},
	})
}

// archived returns a file from inside a ZIP-based fixture.
func archived(t *testing.T, name, file string) []byte {
	t.Helper()

	archive, err := zip.OpenReader(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = archive.Close() }()

	data, err := fs.ReadFile(archive, file)
	if err != nil {
		t.Fatal(err)
	}

	return data
}

func TestConvertsHeadingAnchorsMathCodeAndQuotes(t *testing.T) {
	cases := []struct {
		name string
		want *anydoc.Document
	}{
		{"doc-handmade-blockstyle.doc", &anydoc.Document{Blocks: []anydoc.Block{
			anydoc.Paragraph{Content: []anydoc.Inline{anydoc.Text{Text: "Body before."}}},
			anydoc.Code{Text: "fn main() {\n}"},
			anydoc.Quote{Blocks: []anydoc.Block{
				anydoc.Paragraph{Content: []anydoc.Inline{anydoc.Text{Text: "A quotation."}}},
			}},
			anydoc.Paragraph{Content: []anydoc.Inline{anydoc.Text{Text: "Body after."}}},
		}}},
		{"docx-handmade-math.docx", &anydoc.Document{Blocks: []anydoc.Block{
			anydoc.Paragraph{Content: []anydoc.Inline{
				anydoc.Text{Text: "The roots are "},
				anydoc.InlineMath{Text: `x=\frac{-b\pm\sqrt{b^{2}-4ac}}{2a}`},
				anydoc.Text{Text: " for any a."},
			}},
			anydoc.Math{Text: `\sum_{i=1}^{n}{x_{i}}=\sin{\left(\theta\right)}`},
			anydoc.Math{Text: `\text{where }\mathbf{x} \in \mathbb{R}`},
			anydoc.Paragraph{Content: []anydoc.Inline{anydoc.Text{Text: "A price of $5 or $6 is not math."}}},
		}}},
		{"pptx-handmade-order.pptx", &anydoc.Document{
			Assets: []anydoc.Asset{{
				Data:       archived(t, "pptx-handmade-order.pptx", "ppt/embeddings/oleObject1.bin"),
				ID:         0,
				MediaType:  "application/vnd.ms-ole-object",
				OriginPart: "ppt/embeddings/oleObject1.bin",
			}},
			Blocks: []anydoc.Block{
				anydoc.Paragraph{Content: []anydoc.Inline{anydoc.Text{Text: "Kicker before the title"}}},
				anydoc.Heading{
					Anchor:  "Title placed second",
					Content: []anydoc.Inline{anydoc.Text{Text: "Title placed second"}},
					Level:   2,
				},
				anydoc.Paragraph{Content: []anydoc.Inline{anydoc.Text{Text: "Body after the title"}}},
				anydoc.Paragraph{Content: []anydoc.Inline{anydoc.Image{
					Alt:    "Quarterly numbers",
					Source: anydoc.ImageSource{AssetID: 0, Kind: anydoc.ImageAsset},
				}}},
			},
		}},
	}

	for _, c := range cases {
		doc, err := anydoc.ToDocument(t.Context(), fixture(t, c.name))
		assertDocument(t, c.name, doc, err, c.want)
	}
}

func TestConvertsRulesLineBreaksImagesAndCodeText(t *testing.T) {
	epub := packaged(t, "application/epub+zip",
		"META-INF/container.xml", `<?xml version="1.0"?>
<container version="1.0" xmlns="urn:oasis:names:tc:opendocument:xmlns:container">
<rootfiles><rootfile full-path="content.opf" media-type="application/oebps-package+xml"/></rootfiles>
</container>`,
		"content.opf", `<?xml version="1.0"?>
<package xmlns="http://www.idpf.org/2007/opf" version="3.0">
<manifest><item id="c" href="chapter.xhtml" media-type="application/xhtml+xml"/></manifest>
<spine><itemref idref="c"/></spine>
</package>`,
		"chapter.xhtml", `<html xmlns="http://www.w3.org/1999/xhtml"><body>`+
			`<p>One<br/>two</p><hr/><p>Run <code>go test</code></p>`+
			`<p><img src="https://example.com/logo.png" alt="Logo"/> <img src="missing.png" alt="Gone"/></p>`+
			`<ol type="A"><li>First</li></ol>`+
			`</body></html>`,
	)

	doc, err := anydoc.ToDocument(t.Context(), epub)

	assertDocument(t, "epub", doc, err, &anydoc.Document{Blocks: []anydoc.Block{
		anydoc.Paragraph{Content: []anydoc.Inline{anydoc.Anchor{Name: "chapter.xhtml"}}},
		anydoc.Paragraph{Content: []anydoc.Inline{anydoc.Text{Text: "One"}, anydoc.LineBreak{}, anydoc.Text{Text: "two"}}},
		anydoc.Rule{},
		anydoc.Paragraph{Content: []anydoc.Inline{anydoc.Text{Text: "Run "}, anydoc.Text{Style: anydoc.Style{Code: true}, Text: "go test"}}},
		anydoc.Paragraph{Content: []anydoc.Inline{
			anydoc.Image{Alt: "Logo", Source: anydoc.ImageSource{Kind: anydoc.ImageExternal, URL: "https://example.com/logo.png"}},
			anydoc.Text{Text: " "},
			anydoc.Image{Alt: "Gone", Source: anydoc.ImageSource{Kind: anydoc.ImageUnavailable}},
		}},
		anydoc.List{
			Items:  []anydoc.ListItem{{Blocks: []anydoc.Block{anydoc.Paragraph{Content: []anydoc.Inline{anydoc.Text{Text: "First"}}}}}},
			Marker: anydoc.MarkerUpperAlpha,
			Start:  1,
		},
	}})
}

func TestConvertsCheckboxes(t *testing.T) {
	ods := packaged(t, "application/vnd.oasis.opendocument.spreadsheet",
		"META-INF/manifest.xml", `<?xml version="1.0"?>
<manifest:manifest xmlns:manifest="urn:oasis:names:tc:opendocument:xmlns:manifest:1.0">
<manifest:file-entry manifest:full-path="/" manifest:media-type="application/vnd.oasis.opendocument.spreadsheet"/>
<manifest:file-entry manifest:full-path="content.xml" manifest:media-type="text/xml"/>
</manifest:manifest>`,
		"content.xml", `<?xml version="1.0"?>
<office:document-content office:version="1.3"
	xmlns:draw="urn:oasis:names:tc:opendocument:xmlns:drawing:1.0"
	xmlns:form="urn:oasis:names:tc:opendocument:xmlns:form:1.0"
	xmlns:office="urn:oasis:names:tc:opendocument:xmlns:office:1.0"
	xmlns:table="urn:oasis:names:tc:opendocument:xmlns:table:1.0"
	xmlns:text="urn:oasis:names:tc:opendocument:xmlns:text:1.0">
<office:body><office:spreadsheet><table:table table:name="Tasks">
<office:forms><form:form><form:checkbox xml:id="done" form:id="done" form:current-state="checked" form:label="Done"/></form:form></office:forms>
<table:table-row><table:table-cell office:value-type="string"><text:p>Ship</text:p><draw:control draw:control="done"/></table:table-cell></table:table-row>
</table:table></office:spreadsheet></office:body>
</office:document-content>`,
	)

	doc, err := anydoc.ToDocument(t.Context(), ods)

	assertDocument(t, "ods", doc, err, &anydoc.Document{Blocks: []anydoc.Block{anydoc.Table{
		Grid: [][]anydoc.CellSlot{{{Cell: &anydoc.Cell{
			Blocks: []anydoc.Block{anydoc.Paragraph{Content: []anydoc.Inline{
				anydoc.Text{Text: "Ship"},
				anydoc.Text{Text: " "},
				anydoc.Checkbox{Checked: true},
				anydoc.Text{Text: " Done"},
			}}},
			ColSpan: 1,
			RowSpan: 1,
		}}}},
		Kind: anydoc.TableData,
	}}})
}

// packaged builds a ZIP package with its stored mimetype entry first, as
// EPUB and OpenDocument require, followed by the named files and contents.
func packaged(t *testing.T, mimetype string, files ...string) []byte {
	t.Helper()

	var buf bytes.Buffer

	archive := zip.NewWriter(&buf)

	w, err := archive.CreateHeader(&zip.FileHeader{Method: zip.Store, Name: "mimetype"})
	if err == nil {
		_, err = w.Write([]byte(mimetype))
	}

	for i := 0; err == nil && i < len(files); i += 2 {
		if w, err = archive.Create(files[i]); err == nil {
			_, err = w.Write([]byte(files[i+1]))
		}
	}

	if err == nil {
		err = archive.Close()
	}

	if err != nil {
		t.Fatal(err)
	}

	return buf.Bytes()
}

func TestPDFsHaveNoDocumentModel(t *testing.T) {
	_, err := anydoc.ToDocumentFile(t.Context(), filepath.Join("testdata", "pdf-text.pdf"))

	var convertErr *anydoc.ConvertError
	if !errors.Is(err, anydoc.ErrUnsupported) || !errors.As(err, &convertErr) || convertErr.Code != "unsupported" {
		t.Fatalf("got %v, want an unsupported ConvertError", err)
	}
}

func TestDocumentFilesFallBackToTheirExtensionAndPassFileErrorsThrough(t *testing.T) {
	path := filepath.Join(t.TempDir(), "report.csv")
	if err := os.WriteFile(path, []byte("name\nNorth\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	doc, err := anydoc.ToDocumentFile(t.Context(), path)
	if err != nil || len(doc.Blocks) != 1 {
		t.Fatalf("got (%#v, %v), want the CSV's table", doc, err)
	}

	if _, err := anydoc.ToDocumentFile(t.Context(), filepath.Join(t.TempDir(), "missing.docx")); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("got %v, want fs.ErrNotExist", err)
	}
}

func TestStopsBeforeConvertingToTheDocumentModelWhenTheContextIsDone(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	if _, err := anydoc.ToDocument(ctx, fixture(t, "docx-text.docx")); !errors.Is(err, context.Canceled) {
		t.Fatalf("got %v, want context.Canceled", err)
	}
}
