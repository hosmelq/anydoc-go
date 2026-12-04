//! Encodes anydoc's document model for the Go host, which decodes it in
//! `document.go`. Both sides change together; the encoding is not an API.
//!
//! The payload is a little-endian `u32` length, that many bytes of structure
//! and text, then the assets' bytes back to back. Keeping the bytes apart
//! lets the host copy the text in one piece and each asset on its own.
//!
//! In the structure, integers and lengths are unsigned LEB128, strings are a
//! length and UTF-8 bytes, and sequences are a count and their elements. A
//! document is its blocks, notes, and assets. Each block and inline starts
//! with a tag byte, in the order of the variants below.

use anydoc::model::{
    Asset, Block, CellSlot, Document, ImageSource, Inline, LinkTarget, MarkerKind, Note, NoteKind,
    TableKind,
};

pub fn encode(document: &Document) -> Vec<u8> {
    let mut out = Vec::with_capacity(4096);
    out.extend_from_slice(&[0; 4]);

    blocks(&mut out, &document.blocks);
    seq(&mut out, &document.notes, note);
    seq(&mut out, &document.assets, asset);

    let length = (out.len() - 4) as u32;
    out[..4].copy_from_slice(&length.to_le_bytes());

    for asset in &document.assets {
        out.extend_from_slice(&asset.bytes);
    }

    out
}

fn blocks(out: &mut Vec<u8>, blocks: &[Block]) {
    seq(out, blocks, block);
}

fn block(out: &mut Vec<u8>, block: &Block) {
    match block {
        Block::Heading {
            level,
            anchor,
            content,
        } => {
            out.push(0);
            uint(out, u64::from(*level));
            string(out, anchor.as_deref().unwrap_or(""));
            inlines(out, content);
        }
        Block::Paragraph(content) => {
            out.push(1);
            inlines(out, content);
        }
        Block::List(list) => {
            out.push(2);
            out.push(match list.marker {
                MarkerKind::Bullet => 0,
                MarkerKind::Decimal => 1,
                MarkerKind::LowerAlpha => 2,
                MarkerKind::UpperAlpha => 3,
                MarkerKind::LowerRoman => 4,
                MarkerKind::UpperRoman => 5,
            });
            uint(out, list.start);
            seq(out, &list.items, |out, item| {
                blocks(out, &item.blocks);
                string(out, item.marker_label.as_deref().unwrap_or(""));
            });
        }
        Block::Table(table) => {
            out.push(3);
            uint(out, table.header_rows as u64);
            out.push(match table.kind {
                TableKind::Data => 0,
                TableKind::Layout => 1,
            });
            seq(out, &table.grid, |out, row| seq(out, row, slot));
        }
        Block::BlockQuote(content) => {
            out.push(4);
            blocks(out, content);
        }
        Block::CodeBlock { lang, text } => {
            out.push(5);
            string(out, lang.as_deref().unwrap_or(""));
            string(out, text);
        }
        Block::Math(text) => {
            out.push(6);
            string(out, text);
        }
        Block::Rule => out.push(7),
    }
}

fn slot(out: &mut Vec<u8>, slot: &CellSlot) {
    match slot {
        CellSlot::Origin(cell) => {
            out.push(0);
            blocks(out, &cell.blocks);
            uint(out, u64::from(cell.col_span));
            uint(out, u64::from(cell.row_span));
        }
        CellSlot::Covered {
            origin_row,
            origin_col,
        } => {
            out.push(1);
            uint(out, *origin_row as u64);
            uint(out, *origin_col as u64);
        }
    }
}

fn inlines(out: &mut Vec<u8>, inlines: &[Inline]) {
    seq(out, inlines, inline);
}

fn inline(out: &mut Vec<u8>, inline: &Inline) {
    match inline {
        Inline::Text { text, style } => {
            out.push(0);
            out.push(
                u8::from(style.bold)
                    | u8::from(style.italic) << 1
                    | u8::from(style.strike) << 2
                    | u8::from(style.code) << 3,
            );
            string(out, text);
        }
        Inline::Link { content, target } => {
            out.push(1);
            let (kind, value) = match target {
                LinkTarget::External(value) => (0, value),
                LinkTarget::Relative(value) => (1, value),
                LinkTarget::Anchor(value) => (2, value),
            };
            out.push(kind);
            string(out, value);
            inlines(out, content);
        }
        Inline::Image { alt, source } => {
            out.push(2);
            string(out, alt);
            match source {
                ImageSource::External(url) => {
                    out.push(0);
                    string(out, url);
                }
                ImageSource::Asset(id) => {
                    out.push(1);
                    uint(out, id.0 as u64);
                }
                ImageSource::Unavailable => out.push(2),
            }
        }
        Inline::Anchor(name) => {
            out.push(3);
            string(out, name);
        }
        Inline::NoteRef(id) => {
            out.push(4);
            string(out, id);
        }
        Inline::LineBreak => out.push(5),
        Inline::Math(text) => {
            out.push(6);
            string(out, text);
        }
        Inline::Checkbox(checked) => {
            out.push(7);
            out.push(u8::from(*checked));
        }
    }
}

fn note(out: &mut Vec<u8>, note: &Note) {
    string(out, &note.id);
    out.push(match note.kind {
        NoteKind::Footnote => 0,
        NoteKind::Endnote => 1,
    });
    blocks(out, &note.blocks);
}

fn asset(out: &mut Vec<u8>, asset: &Asset) {
    uint(out, asset.id.0 as u64);
    string(out, &asset.media_type);
    string(out, &asset.origin_part);
    uint(out, asset.bytes.len() as u64);
}

fn seq<T>(out: &mut Vec<u8>, items: &[T], mut each: impl FnMut(&mut Vec<u8>, &T)) {
    uint(out, items.len() as u64);

    for item in items {
        each(out, item);
    }
}

fn string(out: &mut Vec<u8>, value: &str) {
    uint(out, value.len() as u64);
    out.extend_from_slice(value.as_bytes());
}

fn uint(out: &mut Vec<u8>, mut value: u64) {
    while value >= 0x80 {
        out.push(value as u8 | 0x80);
        value >>= 7;
    }

    out.push(value as u8);
}
