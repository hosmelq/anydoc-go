---
title: "Installation"
description: "Install anydoc for Go with go get."
weight: 2
---

## Requirements

anydoc for Go requires Go 1.27 or later. It builds with `CGO_ENABLED=0` on every platform Go supports.

## Install the package

```bash
go get github.com/hosmelq/anydoc-go
```

Import it as `anydoc`:

```go
import "github.com/hosmelq/anydoc-go"
```

## Versioning

Releases stay at 0.x while anydoc is at 0.x, because the [document model](basic-usage/document-model) mirrors anydoc's and a Go module cannot move past v1 without changing its import path. Versions are independent of anydoc's, and the changelog names the anydoc version each release embeds.

## Next steps

[Convert your first document](basic-usage/converting-documents).
