package main

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/hosmelq/anydoc-go"
)

// BenchmarkMarkdown converts each fixture to Markdown, as mise run bench
// does through testing.Benchmark.
func BenchmarkMarkdown(b *testing.B) {
	converter := anydoc.New(anydoc.Config{})
	b.Cleanup(func() { _ = converter.Close(context.Background()) })

	if err := converter.Precompile(context.Background()); err != nil {
		b.Fatal(err)
	}

	for _, path := range paths {
		data, err := os.ReadFile(path)
		if err != nil {
			b.Fatal(err)
		}

		b.Run(filepath.Base(path), func(b *testing.B) {
			b.SetBytes(int64(len(data)))

			if err := benchMarkdown(b, converter, path, data); err != nil {
				b.Fatal(err)
			}
		})
	}
}
