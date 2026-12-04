package main

import (
	"archive/zip"
	"bytes"
	"compress/zlib"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// committed lists the fixtures from anydoc's test suite, relative to this
// directory, in the order the table shows them; generated documents follow
// their format's small fixture. Those the library's tests also use live in
// its testdata, the others in this directory's.
var committed = []string{
	"../testdata/pdf-text.pdf",
	"../testdata/docx-text.docx",
	"testdata/pptx-pres.pptx",
	"testdata/xlsx-sheet.xlsx",
	"../testdata/csv-sheet.csv",
	"testdata/abuse-deepnest--errors.ppt",
	"../testdata/abuse-deepxml--errors.docx",
	"testdata/abuse-emptyrowrepeat--errors.ods",
	"testdata/abuse-hugerepeat--errors.ods",
	"testdata/abuse-hugespan--errors.ods",
	"../testdata/abuse-hugespan--errors.pptx",
	"testdata/abuse-imagebomb--errors.docx",
	"testdata/abuse-zipbomb--errors.docx",
}

// generators writes the large fixtures, by file name.
var generators = []struct {
	after    string
	generate func() ([]byte, error)
	name     string
}{
	{after: "../testdata/pdf-text.pdf", generate: largePDF, name: "pdf-large.pdf"},
	{after: "../testdata/docx-text.docx", generate: largeDOCX, name: "docx-large.docx"},
	{after: "testdata/pptx-pres.pptx", generate: largePPTX, name: "pptx-large.pptx"},
	{after: "testdata/xlsx-sheet.xlsx", generate: largeXLSX, name: "xlsx-large.xlsx"},
	{after: "../testdata/csv-sheet.csv", generate: largeCSV, name: "csv-large.csv"},
}

// fixtures writes the large fixtures to dir and returns the path of every
// fixture, in the table's order.
func fixtures(dir string) ([]string, error) {
	var paths []string

	for _, path := range committed {
		paths = append(paths, filepath.FromSlash(path))

		for _, g := range generators {
			if g.after != path {
				continue
			}

			data, err := g.generate()
			if err != nil {
				return nil, fmt.Errorf("generate %s: %w", g.name, err)
			}

			path := filepath.Join(dir, g.name)

			if err := os.WriteFile(path, data, 0o600); err != nil {
				return nil, err
			}

			paths = append(paths, path)
		}
	}

	return paths, nil
}

// words is the vocabulary of the generated text.
var words = strings.Fields(`
	account action agreement amount analysis annual approach area balance budget
	capital change client committee company contract cost customer data decision
	delivery department design development document energy estimate evidence
	figure finance growth impact income industry information interest investment
	issue market measure method model network office operation order output
	payment period plan policy price process product program project quality
	rate record region report research resource result revenue risk sale
	schedule section service share source staff standard statement strategy
	supply system table target team term total trade transfer unit value volume
`)

// text writes deterministic pseudo-random text, so every run benchmarks the
// same documents.
type text struct {
	state uint64
}

func (t *text) next() int {
	t.state = t.state*6364136223846793005 + 1442695040888963407

	return int(t.state >> 33)
}

func (t *text) words(n int) string {
	var b strings.Builder

	for i := range n {
		if i > 0 {
			b.WriteByte(' ')
		}

		b.WriteString(words[t.next()%len(words)])
	}

	return b.String()
}

func (t *text) sentence() string {
	s := t.words(8 + t.next()%12)

	return strings.ToUpper(s[:1]) + s[1:] + "."
}

func (t *text) number() string {
	return fmt.Sprintf("%d.%02d", t.next()%100000, t.next()%100)
}

// largeCSV is a 40,000-row table of text and numbers.
func largeCSV() ([]byte, error) {
	t := &text{state: 1}

	var b bytes.Buffer

	b.WriteString("id,region,product,description,quantity,price,total,status\n")

	for i := range 40_000 {
		fmt.Fprintf(&b, "%d,%s,%s,\"%s\",%d,%s,%s,%s\n",
			i+1, t.words(1), t.words(2), t.sentence(), t.next()%1000, t.number(), t.number(), t.words(1))
	}

	return b.Bytes(), nil
}

// largeDOCX is 400 sections, each a heading, paragraphs of mixed runs, and a
// table.
func largeDOCX() ([]byte, error) {
	t := &text{state: 2}

	var body strings.Builder

	for section := range 400 {
		fmt.Fprintf(&body, `<w:p><w:pPr><w:outlineLvl w:val="%d"/></w:pPr><w:r><w:t>%d %s</w:t></w:r></w:p>`,
			section%2, section+1, t.words(4))

		for range 6 {
			fmt.Fprintf(&body, `<w:p><w:r><w:t xml:space="preserve">%s </w:t></w:r><w:r><w:rPr><w:b/></w:rPr><w:t xml:space="preserve">%s </w:t></w:r><w:r><w:rPr><w:i/></w:rPr><w:t>%s</w:t></w:r></w:p>`,
				t.sentence(), t.words(3), t.sentence())
		}

		body.WriteString(`<w:tbl>`)

		for range 6 {
			body.WriteString(`<w:tr>`)

			for range 4 {
				fmt.Fprintf(&body, `<w:tc><w:p><w:r><w:t>%s</w:t></w:r></w:p></w:tc>`, t.words(2))
			}

			body.WriteString(`</w:tr>`)
		}

		body.WriteString(`</w:tbl>`)
	}

	return zipped([][2]string{
		{"[Content_Types].xml", contentTypes(
			`<Override PartName="/word/document.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"/>`,
		)},
		{"_rels/.rels", relationships(`officeDocument`, "word/document.xml")},
		{"word/document.xml", xmlHeader + `<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body>` +
			body.String() + `</w:body></w:document>`},
	})
}

// largePPTX is 300 slides, each a title and a body of paragraphs.
func largePPTX() ([]byte, error) {
	t := &text{state: 3}

	const slides = 300

	parts := [][2]string{{"_rels/.rels", relationships("officeDocument", "ppt/presentation.xml")}}

	var (
		overrides strings.Builder
		ids       strings.Builder
		rels      strings.Builder
	)

	overrides.WriteString(`<Override PartName="/ppt/presentation.xml" ContentType="application/vnd.openxmlformats-officedocument.presentationml.presentation.main+xml"/>`)

	for i := 1; i <= slides; i++ {
		fmt.Fprintf(&overrides, `<Override PartName="/ppt/slides/slide%d.xml" ContentType="application/vnd.openxmlformats-officedocument.presentationml.slide+xml"/>`, i)
		fmt.Fprintf(&ids, `<p:sldId id="%d" r:id="rId%d"/>`, 255+i, i)
		fmt.Fprintf(&rels, `<Relationship Id="rId%d" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/slide" Target="slides/slide%d.xml"/>`, i, i)

		var body strings.Builder

		for range 6 {
			fmt.Fprintf(&body, `<a:p><a:r><a:t>%s</a:t></a:r></a:p>`, t.sentence())
		}

		parts = append(parts, [2]string{fmt.Sprintf("ppt/slides/slide%d.xml", i), xmlHeader +
			`<p:sld xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><p:cSld><p:spTree>` +
			`<p:nvGrpSpPr><p:cNvPr id="1" name=""/><p:cNvGrpSpPr/><p:nvPr/></p:nvGrpSpPr><p:grpSpPr/>` +
			`<p:sp><p:nvSpPr><p:cNvPr id="2" name="Title"/><p:cNvSpPr/><p:nvPr><p:ph type="title"/></p:nvPr></p:nvSpPr><p:spPr/><p:txBody><a:bodyPr/><a:p><a:r><a:t>` +
			fmt.Sprintf("%d %s", i, t.words(4)) +
			`</a:t></a:r></a:p></p:txBody></p:sp>` +
			`<p:sp><p:nvSpPr><p:cNvPr id="3" name="Body"/><p:cNvSpPr/><p:nvPr><p:ph idx="1"/></p:nvPr></p:nvSpPr><p:spPr/><p:txBody><a:bodyPr/>` +
			body.String() +
			`</p:txBody></p:sp></p:spTree></p:cSld></p:sld>`})
	}

	parts = append(parts,
		[2]string{"[Content_Types].xml", contentTypes(overrides.String())},
		[2]string{"ppt/presentation.xml", xmlHeader +
			`<p:presentation xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><p:sldIdLst>` +
			ids.String() + `</p:sldIdLst></p:presentation>`},
		[2]string{"ppt/_rels/presentation.xml.rels", xmlHeader +
			`<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` + rels.String() + `</Relationships>`},
	)

	return zipped(parts)
}

// largeXLSX is a 20,000-row sheet of text and numbers.
func largeXLSX() ([]byte, error) {
	t := &text{state: 4}

	var rows strings.Builder

	for r := 1; r <= 20_000; r++ {
		fmt.Fprintf(&rows, `<row r="%d">`, r)

		for c := range 8 {
			ref := fmt.Sprintf("%c%d", 'A'+c, r)

			if c%2 == 0 {
				fmt.Fprintf(&rows, `<c r="%s" t="inlineStr"><is><t>%s</t></is></c>`, ref, t.words(2))
			} else {
				fmt.Fprintf(&rows, `<c r="%s"><v>%s</v></c>`, ref, t.number())
			}
		}

		rows.WriteString(`</row>`)
	}

	return zipped([][2]string{
		{"[Content_Types].xml", contentTypes(
			`<Override PartName="/xl/workbook.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/>` +
				`<Override PartName="/xl/worksheets/sheet1.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/>`,
		)},
		{"_rels/.rels", relationships("officeDocument", "xl/workbook.xml")},
		{"xl/workbook.xml", xmlHeader +
			`<workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><sheets><sheet name="Data" sheetId="1" r:id="rId1"/></sheets></workbook>`},
		{"xl/_rels/workbook.xml.rels", relationships("worksheet", "worksheets/sheet1.xml")},
		{"xl/worksheets/sheet1.xml", xmlHeader +
			`<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><sheetData>` + rows.String() + `</sheetData></worksheet>`},
	})
}

// largePDF is 120 pages of headings and paragraphs in the standard
// Helvetica fonts, with compressed content streams.
func largePDF() ([]byte, error) {
	t := &text{state: 5}

	const pages = 120

	var (
		b       bytes.Buffer
		offsets []int
	)

	object := func(body string) {
		offsets = append(offsets, b.Len())
		fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", len(offsets), body)
	}

	b.WriteString("%PDF-1.7\n%\xe2\xe3\xcf\xd3\n")

	// Objects 1 to 4 are the catalog, the page tree, and the fonts; each
	// page then adds its page and content objects.
	kids := make([]string, pages)
	for i := range kids {
		kids[i] = fmt.Sprintf("%d 0 R", 5+2*i)
	}

	object("<< /Type /Catalog /Pages 2 0 R >>")
	object(fmt.Sprintf("<< /Type /Pages /Kids [%s] /Count %d >>", strings.Join(kids, " "), pages))
	object("<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica /Encoding /WinAnsiEncoding >>")
	object("<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica-Bold /Encoding /WinAnsiEncoding >>")

	for page := range pages {
		var content strings.Builder

		y := 790

		heading := func(size int, s string) {
			y -= size + 8
			fmt.Fprintf(&content, "BT /F2 %d Tf 56 %d Td (%s) Tj ET\n", size, y, s)
			y -= 6
		}

		heading(18, fmt.Sprintf("%d %s", page+1, strings.ToUpper(t.words(3))))

		for y > 80 {
			if t.next()%7 == 0 {
				heading(13, t.words(4))
			}

			// A paragraph of four to eight lines.
			for range 4 + t.next()%5 {
				if y <= 80 {
					break
				}

				y -= 13
				fmt.Fprintf(&content, "BT /F1 10 Tf 56 %d Td (%s) Tj ET\n", y, t.words(13))
			}

			y -= 8
		}

		var stream bytes.Buffer

		w := zlib.NewWriter(&stream)
		if _, err := w.Write([]byte(content.String())); err != nil {
			return nil, err
		}

		if err := w.Close(); err != nil {
			return nil, err
		}

		object(fmt.Sprintf("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 595 842] /Resources << /Font << /F1 3 0 R /F2 4 0 R >> >> /Contents %d 0 R >>", 6+2*page))
		object(fmt.Sprintf("<< /Length %d /Filter /FlateDecode >>\nstream\n%s\nendstream", stream.Len(), stream.Bytes()))
	}

	xref := b.Len()

	fmt.Fprintf(&b, "xref\n0 %d\n0000000000 65535 f \n", len(offsets)+1)

	for _, offset := range offsets {
		fmt.Fprintf(&b, "%010d 00000 n \n", offset)
	}

	fmt.Fprintf(&b, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%EOF\n", len(offsets)+1, xref)

	return b.Bytes(), nil
}

const xmlHeader = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` + "\n"

func contentTypes(overrides string) string {
	return xmlHeader + `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">` +
		`<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>` +
		`<Default Extension="xml" ContentType="application/xml"/>` + overrides + `</Types>`
}

func relationships(kind, target string) string {
	return xmlHeader + `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` +
		`<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/` + kind +
		`" Target="` + target + `"/></Relationships>`
}

// zipped packs parts, each a name and its content, with a fixed timestamp.
func zipped(parts [][2]string) ([]byte, error) {
	var b bytes.Buffer

	w := zip.NewWriter(&b)

	for _, part := range parts {
		f, err := w.CreateHeader(&zip.FileHeader{
			Method:   zip.Deflate,
			Modified: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
			Name:     part[0],
		})
		if err != nil {
			return nil, err
		}

		if _, err := f.Write([]byte(part[1])); err != nil {
			return nil, err
		}
	}

	if err := w.Close(); err != nil {
		return nil, err
	}

	return b.Bytes(), nil
}
