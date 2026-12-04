---
title: "How It Works"
description: "How the package runs anydoc without cgo, compiles and caches it, converts concurrently, and handles cancellation."
weight: 1
---

[anydoc](https://github.com/firecrawl/anydoc) is a Rust crate. This package compiles it to WebAssembly through a small Rust shim in its `wasm/` directory, embeds the module, and runs it with [wazero](https://wazero.io), a WebAssembly runtime written in Go. Your program needs only Go, builds with `CGO_ENABLED=0`, and cross-compiles like any other Go program.

## Versions

Each release embeds one anydoc version. This version embeds anydoc 0.2.5.

## Compiling the module

A converter compiles the module to native code once, on first use, and every later call on it reuses the compiled code. A cold compile takes about 2.5 seconds, so reuse one converter, or the package-level functions, instead of creating one per call.

### Compiling at startup

`Precompile` compiles the module ahead of the first conversion, for applications that prefer to pay for it at startup:

```go
converter := anydoc.New(anydoc.Config{})

if err := converter.Precompile(ctx); err != nil {
	log.Fatal(err)
}
```

### Caching compiled code on disk

Without a cache directory, compiled code stays in memory for the life of the process, and each new process compiles again. `Config.CacheDir` turns on wazero's compilation cache in that directory, so later processes load the compiled module in about 50 milliseconds:

```go
converter := anydoc.New(anydoc.Config{CacheDir: "/var/cache/anydoc"})
```

The cache takes about 21 MB.

### Releasing a converter

`Close` releases the compiled module and the converter's instances. Call it once no conversion is running on the converter; later calls return `anydoc.ErrClosed`:

```go
defer converter.Close(ctx)
```

## Concurrent conversions

A converter is safe for concurrent use. A WebAssembly instance runs one conversion at a time, so each conversion takes an idle instance, or creates one in about 0.1 milliseconds, and hands it back when it finishes. Every instance shares the compiled code.

WebAssembly memory never shrinks, so the converter bounds what it keeps idle:

- At most one idle instance per CPU (`GOMAXPROCS`) stays around. Extra ones are closed.
- An instance whose memory grew past 64 MiB during a conversion is closed instead of kept.
- An instance that stopped mid-conversion, with `anydoc.ErrAborted`, is always closed.

Idle memory therefore stays under `GOMAXPROCS` × 64 MiB, while a single large conversion may use more for as long as it runs.

## Cancellation

When the context is canceled or passes its deadline, before or during a conversion, or while the module compiles, the call returns the context's error at once. A compile goes on in the background for later calls. A conversion already running keeps going in the background until it finishes, then its instance is closed.

wazero can stop a running conversion only if it checks the context throughout, which makes every conversion 5 to 7 times slower, so the package lets it finish instead. anydoc's fixed safety limits, such as the size of archive entries and the depth and node count of XML, bound how long that takes.

## Platforms

wazero compiles the module to native code on amd64 and arm64 for Linux, macOS, Windows, FreeBSD, and NetBSD, and on amd64 for DragonFly BSD, illumos, and Solaris. On amd64 it needs SSE4.1. Every other platform, such as 32-bit or RISC-V, falls back to wazero's interpreter: conversions still work, about 100 times slower.
