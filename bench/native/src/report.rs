//! Writes what native anydoc makes of a document as text that
//! `bench/parity_test.go` writes the same way from the Go library's results.
//!
//! The report has three sections: `detect`, `markdown`, and `document`. A
//! failed conversion is a single `error` line. The document model is one node
//! per line, indented two spaces per level. Strings are quoted with `\`, `"`,
//! newline, and carriage return escaped. An optional string the source leaves
//! out is `none`, which the Go side writes for an empty string, so the report
//! differs if anydoc ever returns an empty string the Go model can't tell
//! apart from a missing one.

use std::fmt::Write;

use anydoc::model::{
    Block, CellSlot, Document, ImageSource, Inline, LinkTarget, MarkerKind, NoteKind, TableKind,
};
use anydoc::{ConvertError, Format};

/// The report for a document, with the format resolved as the Go library
/// resolves it for a file: from the content, then from the extension.
pub fn report(data: &[u8], fallback: Option<Format>) -> String {
    let detected = Format::from_bytes(data);
    let format = detected.or(fallback);
    let mut out = String::new();

    writeln!(out, "detect {}", self::format(detected)).unwrap();

    match anydoc::to_markdown_bytes(data, format) {
        Ok(markdown) => writeln!(out, "markdown {}\n{markdown}", markdown.len()).unwrap(),
        Err(error) => write_error(&mut out, "markdown", &error),
    }

    match anydoc::to_document(data, format) {
        Ok(document) => {
            out.push_str("document\n");
            write_document(&mut out, &document);
        }
        Err(error) => write_error(&mut out, "document", &error),
    }

    out
}

/// The Go library's name for a format, or `none`.
pub fn format(format: Option<Format>) -> &'static str {
    match format {
        None => "none",
        Some(Format::Csv) => "csv",
        Some(Format::Doc) => "doc",
        Some(Format::Docx) => "docx",
        Some(Format::Epub) => "epub",
        Some(Format::Excel) => "xlsx",
        Some(Format::Odp) => "odp",
        Some(Format::Ods) => "ods",
        Some(Format::Odt) => "odt",
        Some(Format::Pdf) => "pdf",
        Some(Format::Ppt) => "ppt",
        Some(Format::Pptx) => "pptx",
        Some(Format::Rtf) => "rtf",
    }
}

fn write_error(out: &mut String, section: &str, error: &ConvertError) {
    let (detail, part, limit, pages, page_count): (&str, &str, &str, &[u32], u32) = match error {
        ConvertError::Malformed { detail, part } => {
            (detail, part.as_deref().unwrap_or(""), "", &[], 0)
        }
        ConvertError::MissingPart { part } => ("", part, "", &[], 0),
        ConvertError::NeedsOcr { page_count, pages } => ("", "", "", pages, *page_count),
        ConvertError::ResourceLimit { limit, detail } => (detail, "", limit, &[], 0),
        ConvertError::Unsupported(detail) => (detail, "", "", &[], 0),
        _ => ("", "", "", &[], 0),
    };

    let pages: Vec<String> = pages.iter().map(u32::to_string).collect();

    writeln!(
        out,
        "{section} error code={} message={} detail={} part={} limit={} pageCount={page_count} pages=[{}]",
        quote(error.code()),
        quote(&error.to_string()),
        quote(detail),
        quote(part),
        quote(limit),
        pages.join(","),
    )
    .unwrap();
}

fn write_document(out: &mut String, document: &Document) {
    write_blocks(out, 1, &document.blocks);

    for note in &document.notes {
        let kind = match note.kind {
            NoteKind::Endnote => "endnote",
            NoteKind::Footnote => "footnote",
        };

        line(
            out,
            1,
            format_args!("note id={} kind={kind}", quote(&note.id)),
        );
        write_blocks(out, 2, &note.blocks);
    }

    for asset in &document.assets {
        let data: String = asset
            .bytes
            .iter()
            .map(|byte| format!("{byte:02x}"))
            .collect();

        line(
            out,
            1,
            format_args!(
                "asset id={} mediaType={} originPart={} data={data}",
                asset.id.0,
                quote(&asset.media_type),
                quote(&asset.origin_part),
            ),
        );
    }
}

fn write_blocks(out: &mut String, depth: usize, blocks: &[Block]) {
    for block in blocks {
        match block {
            Block::Heading {
                level,
                anchor,
                content,
            } => {
                line(
                    out,
                    depth,
                    format_args!("heading level={level} anchor={}", optional(anchor)),
                );
                write_inlines(out, depth + 1, content);
            }
            Block::Paragraph(content) => {
                line(out, depth, format_args!("paragraph"));
                write_inlines(out, depth + 1, content);
            }
            Block::List(list) => {
                let marker = match list.marker {
                    MarkerKind::Bullet => "bullet",
                    MarkerKind::Decimal => "decimal",
                    MarkerKind::LowerAlpha => "lowerAlpha",
                    MarkerKind::LowerRoman => "lowerRoman",
                    MarkerKind::UpperAlpha => "upperAlpha",
                    MarkerKind::UpperRoman => "upperRoman",
                };

                line(
                    out,
                    depth,
                    format_args!("list marker={marker} start={}", list.start),
                );

                for item in &list.items {
                    line(
                        out,
                        depth + 1,
                        format_args!("item label={}", optional(&item.marker_label)),
                    );
                    write_blocks(out, depth + 2, &item.blocks);
                }
            }
            Block::Table(table) => {
                let kind = match table.kind {
                    TableKind::Data => "data",
                    TableKind::Layout => "layout",
                };

                line(
                    out,
                    depth,
                    format_args!("table headerRows={} kind={kind}", table.header_rows),
                );

                for row in &table.grid {
                    line(out, depth + 1, format_args!("row"));

                    for slot in row {
                        match slot {
                            CellSlot::Origin(cell) => {
                                line(
                                    out,
                                    depth + 2,
                                    format_args!(
                                        "cell colSpan={} rowSpan={}",
                                        cell.col_span, cell.row_span
                                    ),
                                );
                                write_blocks(out, depth + 3, &cell.blocks);
                            }
                            CellSlot::Covered {
                                origin_row,
                                origin_col,
                            } => line(
                                out,
                                depth + 2,
                                format_args!(
                                    "covered originRow={origin_row} originCol={origin_col}"
                                ),
                            ),
                        }
                    }
                }
            }
            Block::BlockQuote(blocks) => {
                line(out, depth, format_args!("quote"));
                write_blocks(out, depth + 1, blocks);
            }
            Block::CodeBlock { lang, text } => line(
                out,
                depth,
                format_args!("code lang={} text={}", optional(lang), quote(text)),
            ),
            Block::Rule => line(out, depth, format_args!("rule")),
            Block::Math(text) => line(out, depth, format_args!("math text={}", quote(text))),
        }
    }
}

fn write_inlines(out: &mut String, depth: usize, inlines: &[Inline]) {
    for inline in inlines {
        match inline {
            Inline::Text { text, style } => line(
                out,
                depth,
                format_args!(
                    "text bold={} code={} italic={} strike={} text={}",
                    style.bold,
                    style.code,
                    style.italic,
                    style.strike,
                    quote(text),
                ),
            ),
            Inline::Link { content, target } => {
                let (kind, value) = match target {
                    LinkTarget::Anchor(value) => ("anchor", value),
                    LinkTarget::External(value) => ("external", value),
                    LinkTarget::Relative(value) => ("relative", value),
                };

                line(
                    out,
                    depth,
                    format_args!("link kind={kind} value={}", quote(value)),
                );
                write_inlines(out, depth + 1, content);
            }
            Inline::Image { alt, source } => {
                let source = match source {
                    ImageSource::Asset(id) => format!("asset:{}", id.0),
                    ImageSource::External(url) => format!("external:{}", quote(url)),
                    ImageSource::Unavailable => "unavailable".to_owned(),
                };

                line(
                    out,
                    depth,
                    format_args!("image alt={} source={source}", quote(alt)),
                );
            }
            Inline::Anchor(name) => line(out, depth, format_args!("anchor name={}", quote(name))),
            Inline::NoteRef(id) => line(out, depth, format_args!("noteReference id={}", quote(id))),
            Inline::LineBreak => line(out, depth, format_args!("lineBreak")),
            Inline::Math(text) => line(out, depth, format_args!("inlineMath text={}", quote(text))),
            Inline::Checkbox(checked) => {
                line(out, depth, format_args!("checkbox checked={checked}"))
            }
        }
    }
}

fn line(out: &mut String, depth: usize, args: std::fmt::Arguments) {
    for _ in 0..depth {
        out.push_str("  ");
    }

    out.write_fmt(args).unwrap();
    out.push('\n');
}

fn optional(value: &Option<String>) -> String {
    value.as_deref().map_or_else(|| "none".to_owned(), quote)
}

fn quote(value: &str) -> String {
    let mut out = String::with_capacity(value.len() + 2);
    out.push('"');

    for c in value.chars() {
        match c {
            '\\' => out.push_str("\\\\"),
            '"' => out.push_str("\\\""),
            '\n' => out.push_str("\\n"),
            '\r' => out.push_str("\\r"),
            c => out.push(c),
        }
    }

    out.push('"');
    out
}
