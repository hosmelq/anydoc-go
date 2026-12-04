# anydoc for Go

anydoc for Go converts Word, PowerPoint, Excel, OpenDocument, RTF, EPUB, CSV, and PDF files to
GitHub-Flavored Markdown, or to anydoc's document model, with [anydoc](https://github.com/firecrawl/anydoc),
using only Go: no cgo, no system libraries.

```bash
go get github.com/hosmelq/anydoc-go
```

Read the [full documentation](https://hosmelq.com/docs/anydoc-go/v0.1/introduction/).

## Development

Install the tools with [mise](https://mise.jdx.dev), then run the test suite:

```bash
mise install
go test ./...
```

`mise run wasm` rebuilds the embedded WebAssembly module from the Rust shim in `wasm/`. Its bytes depend on
the build host's platform, so build the committed module on an Apple Silicon Mac: CI rebuilds it on macOS
arm64 and fails when it differs.

`mise run parity` checks that the library's output matches native anydoc's byte for byte, and `mise run bench`
compares their conversion times. Run both on every anydoc, wazero, or build-flag change, and update the
table in `docs/advanced-usage/performance.md`.

Renovate opens a separate pull request for each anydoc update. Before merging it, run `mise run wasm`,
`mise run parity`, and `mise run bench` on an Apple Silicon Mac, commit the rebuilt module, and name the new
anydoc version in `docs/advanced-usage/how-it-works.md` and in the changelog.

## Changelog

See [CHANGELOG.md](CHANGELOG.md) for a list of changes.

## Contributing

Pull requests are welcome. Please run the test suite before submitting changes.

## License

The MIT License (MIT). Please see [License File](LICENSE.md) for more information.
