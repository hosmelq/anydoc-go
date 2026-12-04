---
title: "Performance"
description: "How fast the package converts documents compared with native anydoc, and how its output is checked against native anydoc's."
weight: 3
---

The package runs anydoc as WebAssembly, so a conversion takes about twice as long as with anydoc compiled natively for the machine. A benchmark measures the difference on a fixed set of documents, and a parity test checks that the output is the same.

## Benchmark

Measured on 2026-12-04 with anydoc 0.2.5, wazero v1.12.0, and Go 1.27.4 on an Apple M4 Pro with 14 CPUs:

| Fixture | Size | Native | Native, 1 thread | Go | Go/native | Go/native, 1 thread |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| pdf-text.pdf | 88 KiB | 3.10 ms | 3.26 ms | 6.64 ms | 2.14 | 2.04 |
| pdf-large.pdf | 233 KiB | 78.3 ms | 77.3 ms | 163 ms | 2.09 | 2.12 |
| docx-text.docx | 10 KiB | 0.384 ms | 0.388 ms | 1.03 ms | 2.67 | 2.65 |
| docx-large.docx | 222 KiB | 32.1 ms | 31.7 ms | 71.0 ms | 2.21 | 2.24 |
| pptx-pres.pptx | 15 KiB | 0.311 ms | 0.314 ms | 0.764 ms | 2.45 | 2.43 |
| pptx-large.pptx | 236 KiB | 7.46 ms | 7.31 ms | 20.2 ms | 2.71 | 2.77 |
| xlsx-sheet.xlsx | 7 KiB | 0.172 ms | 0.173 ms | 0.406 ms | 2.36 | 2.35 |
| xlsx-large.xlsx | 1.3 MiB | 220 ms | 212 ms | 409 ms | 1.86 | 1.92 |
| csv-sheet.csv | 210 B | 0.071 ms | 0.072 ms | 0.121 ms | 1.70 | 1.69 |
| csv-large.csv | 6.2 MiB | 195 ms | 193 ms | 437 ms | 2.24 | 2.26 |
| abuse-deepnest--errors.ppt | 6 KiB | 0.004 ms | 0.004 ms | 0.012 ms | 3.48 | 3.45 |
| abuse-deepxml--errors.docx | 1 KiB | 0.254 ms | 0.246 ms | 0.509 ms | 2.00 | 2.07 |
| abuse-emptyrowrepeat--errors.ods | 466 B | 0.006 ms | 0.006 ms | 0.022 ms | 4.02 | 4.05 |
| abuse-hugerepeat--errors.ods | 483 B | 0.006 ms | 0.006 ms | 0.024 ms | 4.14 | 4.18 |
| abuse-hugespan--errors.ods | 465 B | 0.005 ms | 0.005 ms | 0.022 ms | 4.10 | 4.13 |
| abuse-hugespan--errors.pptx | 2 KiB | 0.020 ms | 0.020 ms | 0.061 ms | 3.00 | 3.07 |
| abuse-imagebomb--errors.docx | 192 KiB | 0.014 ms | 0.014 ms | 0.047 ms | 3.43 | 3.46 |
| abuse-zipbomb--errors.docx | 192 KiB | 0.005 ms | 0.004 ms | 0.023 ms | 5.05 | 5.17 |

The fixtures are anydoc's own test documents and its abuse cases, such as zip bombs and deep nesting, plus larger documents the benchmark generates: a 120-page PDF, a 400-section Word document, a 300-slide presentation, a 20,000-row workbook, and a 40,000-row CSV file.

- **Native** converts with anydoc's `to_markdown_bytes`, built with the same release profile as the module, using every CPU and then a single thread.
- **Go** converts with `Converter.Markdown`, including copying the document into the module and the Markdown out of it.
- Each time is the median of five samples, each the mean time of a conversion over half a second.

Documents take 1.7 to 2.8 times as long as natively. The abuse cases fail on one of anydoc's safety limits within microseconds, so their times mostly show the fixed cost of a call, 10 to 20 microseconds.

A new instance starts with 3 MiB of memory, which grows with the documents it converts. See [concurrent conversions](how-it-works#concurrent-conversions) for how the package bounds it.

## Build flags

The module is built with `opt-level = 3`, fat link-time optimization, one codegen unit, `panic = "abort"`, and stripped symbols. Each other flag stays only if the benchmark shows it does not slow conversion down:

| Flag | Result | Decision |
| --- | --- | --- |
| `+simd128` | Without it, conversions take 2 percent longer overall and up to 12 percent longer for spreadsheets and CSV files | Kept |
| `+bulk-memory` | Rust enables it for `wasm32-wasip1` by default, and turning it off builds the same module | Kept, as the default |
| `wasm-opt -O3` | No measurable change for documents, while the fastest conversions take 2 to 14 percent longer. It makes the module 6 percent smaller and does not change the compile time | Dropped |

## Output parity

On every push, CI converts every fixture, and the package's test documents, with the package and with native anydoc, and fails unless the Markdown, the document model, the detected format, and any error match byte for byte. It also checks that `FormatFromExtension` agrees with anydoc's `from_extension`.

The document model represents a missing optional string, such as a heading without an anchor, as an empty string. The parity test fails if anydoc ever returns an empty string there instead, which the model could not tell apart.

## Running the benchmark

The benchmark runs by hand, not in CI, on every change to anydoc, wazero, or the build flags, and this page publishes its latest table. The repository's README describes how to run it.
