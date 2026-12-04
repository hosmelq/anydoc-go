//! The WebAssembly side of anydoc-go: a C ABI over the `anydoc` crate.
//!
//! The Go host copies its input into memory from `anydoc_alloc`, calls a
//! conversion, reads the result buffer it returns, and releases both with
//! `anydoc_free`. A result buffer is a little-endian `u32` status, a `u32`
//! payload length, and the payload: Markdown or an encoded `Document` when
//! the status is `0`, an encoded `ConvertError` when it is `1`.

mod document;

use std::alloc::{Layout, alloc, dealloc, handle_alloc_error};

use anydoc::{ConvertError, Format};

const STATUS_OK: u32 = 0;
const STATUS_ERROR: u32 = 1;

/// The formats by the code the Go host uses, from 1.
const FORMATS: [Format; 12] = [
    Format::Csv,
    Format::Doc,
    Format::Docx,
    Format::Epub,
    Format::Excel,
    Format::Odp,
    Format::Ods,
    Format::Odt,
    Format::Pdf,
    Format::Ppt,
    Format::Pptx,
    Format::Rtf,
];

/// Allocates `len` bytes for the host to write into. Running out of memory
/// traps instead of returning null.
#[unsafe(no_mangle)]
pub extern "C" fn anydoc_alloc(len: usize) -> *mut u8 {
    if len == 0 {
        return std::ptr::NonNull::dangling().as_ptr();
    }

    let layout = Layout::from_size_align(len, 1).expect("allocation too large");
    let ptr = unsafe { alloc(layout) };

    if ptr.is_null() {
        handle_alloc_error(layout);
    }

    ptr
}

/// Frees a buffer from `anydoc_alloc` or a result buffer.
///
/// # Safety
///
/// `ptr` and `len` must describe a buffer this module returned.
#[unsafe(no_mangle)]
pub unsafe extern "C" fn anydoc_free(ptr: *mut u8, len: usize) {
    if len != 0 {
        unsafe { dealloc(ptr, Layout::from_size_align_unchecked(len, 1)) }
    }
}

/// Detects the format from the content, returning its code or `0`.
///
/// # Safety
///
/// `ptr` and `len` must describe a buffer from `anydoc_alloc`.
#[unsafe(no_mangle)]
pub unsafe extern "C" fn anydoc_detect(ptr: *const u8, len: usize) -> u32 {
    let input = unsafe { input(ptr, len) };

    Format::from_bytes(input).map_or(0, code)
}

/// Converts to Markdown. `format` names the format, or is `0` to detect it
/// from the content, falling back to `fallback` (`0` for none).
///
/// # Safety
///
/// `ptr` and `len` must describe a buffer from `anydoc_alloc`.
#[unsafe(no_mangle)]
pub unsafe extern "C" fn anydoc_markdown(
    ptr: *const u8,
    len: usize,
    format: u32,
    fallback: u32,
) -> *mut u8 {
    let input = unsafe { input(ptr, len) };

    match anydoc::to_markdown_bytes(input, resolve(input, format, fallback)) {
        Ok(markdown) => result(STATUS_OK, markdown.into_bytes()),
        Err(error) => result(STATUS_ERROR, encode_error(&error)),
    }
}

/// Converts to the document model, encoded as `document::encode` describes.
/// `format` and `fallback` work as in `anydoc_markdown`.
///
/// # Safety
///
/// `ptr` and `len` must describe a buffer from `anydoc_alloc`.
#[unsafe(no_mangle)]
pub unsafe extern "C" fn anydoc_document(
    ptr: *const u8,
    len: usize,
    format: u32,
    fallback: u32,
) -> *mut u8 {
    let input = unsafe { input(ptr, len) };

    match anydoc::to_document(input, resolve(input, format, fallback)) {
        Ok(document) => result(STATUS_OK, document::encode(&document)),
        Err(error) => result(STATUS_ERROR, encode_error(&error)),
    }
}

/// The named format, else the one the content shows, else the fallback.
fn resolve(input: &[u8], format: u32, fallback: u32) -> Option<Format> {
    format_of(format)
        .or_else(|| Format::from_bytes(input))
        .or_else(|| format_of(fallback))
}

unsafe fn input<'a>(ptr: *const u8, len: usize) -> &'a [u8] {
    if len == 0 {
        return &[];
    }

    unsafe { std::slice::from_raw_parts(ptr, len) }
}

fn code(format: Format) -> u32 {
    FORMATS
        .iter()
        .position(|&f| f == format)
        .map_or(0, |i| i as u32 + 1)
}

fn format_of(code: u32) -> Option<Format> {
    FORMATS.get(code.checked_sub(1)? as usize).copied()
}

/// Encodes an error as length-prefixed strings (code, message, detail,
/// part, limit), then the page count and the pages that need OCR.
fn encode_error(error: &ConvertError) -> Vec<u8> {
    let (detail, part, limit, pages, page_count) = match error {
        ConvertError::Malformed { detail, part } => (
            detail.as_str(),
            part.as_deref().unwrap_or(""),
            "",
            &[][..],
            0,
        ),
        ConvertError::MissingPart { part } => ("", part.as_str(), "", &[][..], 0),
        ConvertError::NeedsOcr { page_count, pages } => ("", "", "", pages.as_slice(), *page_count),
        ConvertError::ResourceLimit { limit, detail } => (detail.as_str(), "", *limit, &[][..], 0),
        ConvertError::Unsupported(detail) => (detail.as_str(), "", "", &[][..], 0),
        _ => ("", "", "", &[][..], 0),
    };

    let mut out = Vec::new();

    for field in [error.code(), &error.to_string(), detail, part, limit] {
        out.extend_from_slice(&(field.len() as u32).to_le_bytes());
        out.extend_from_slice(field.as_bytes());
    }

    out.extend_from_slice(&page_count.to_le_bytes());
    out.extend_from_slice(&(pages.len() as u32).to_le_bytes());

    for page in pages {
        out.extend_from_slice(&page.to_le_bytes());
    }

    out
}

fn result(status: u32, payload: Vec<u8>) -> *mut u8 {
    let mut out = Vec::with_capacity(8 + payload.len());

    out.extend_from_slice(&status.to_le_bytes());
    out.extend_from_slice(&(payload.len() as u32).to_le_bytes());
    out.extend_from_slice(&payload);

    Box::into_raw(out.into_boxed_slice()).cast()
}
