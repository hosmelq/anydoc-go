package anydoc_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/hosmelq/anydoc-go"
)

func TestConvertsConcurrentlyThroughOneConverter(t *testing.T) {
	t.Parallel()

	converter := anydoc.New(anydoc.Config{})

	var wg sync.WaitGroup

	for range 4 {
		for _, f := range fixtures {
			wg.Go(func() {
				markdown, err := converter.MarkdownFile(t.Context(), filepath.Join("testdata", f.name))
				assertMarkdown(t, f.name, markdown, err)
			})
		}
	}

	wg.Wait()
}

func TestCompilesFromTheCacheDirectory(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()

	precompile := func() time.Duration {
		converter := anydoc.New(anydoc.Config{CacheDir: dir})
		start := time.Now()

		if err := converter.Precompile(t.Context()); err != nil {
			t.Fatal(err)
		}

		elapsed := time.Since(start)

		markdown, err := converter.Markdown(t.Context(), fixture(t, "csv-sheet.csv"), anydoc.WithFormat(anydoc.CSV))
		assertMarkdown(t, "csv-sheet.csv", markdown, err)

		if err := converter.Close(t.Context()); err != nil {
			t.Fatal(err)
		}

		return elapsed
	}

	cold := precompile()

	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) == 0 {
		t.Fatalf("got %d cache entries (%v), want the compiled module", len(entries), err)
	}

	// A cold compile takes seconds and a cached one tens of milliseconds.
	if warm := precompile(); warm > cold/4 {
		t.Fatalf("compiled from the cache in %v after a cold compile in %v", warm, cold)
	}
}

func TestReturnsAsSoonAsTheContextIsDoneWhileCompiling(t *testing.T) {
	t.Parallel()

	converter := anydoc.New(anydoc.Config{})

	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()

	start := time.Now()

	if _, err := converter.Markdown(ctx, []byte("a,b\n"), anydoc.WithFormat(anydoc.CSV)); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("got %v, want context.DeadlineExceeded", err)
	}

	if elapsed := time.Since(start); elapsed > time.Second {
		t.Fatalf("returned after %v, want soon after the deadline", elapsed)
	}

	if err := converter.Precompile(t.Context()); err != nil {
		t.Fatalf("got %v after a canceled compile, want the module compiled", err)
	}
}

func TestRefusesToConvertAfterClose(t *testing.T) {
	t.Parallel()

	converter := anydoc.New(anydoc.Config{})

	if _, err := converter.Markdown(t.Context(), []byte("a,b\n"), anydoc.WithFormat(anydoc.CSV)); err != nil {
		t.Fatal(err)
	}

	if err := converter.Close(t.Context()); err != nil {
		t.Fatal(err)
	}

	if _, err := converter.Markdown(t.Context(), []byte("a,b\n"), anydoc.WithFormat(anydoc.CSV)); !errors.Is(err, anydoc.ErrClosed) {
		t.Fatalf("got %v, want ErrClosed", err)
	}

	if err := converter.Close(t.Context()); err != nil {
		t.Fatalf("got %v closing twice, want nil", err)
	}
}

func TestRefusesFilesAfterCloseBeforeReadingThem(t *testing.T) {
	t.Parallel()

	converter := anydoc.New(anydoc.Config{})

	if err := converter.Close(t.Context()); err != nil {
		t.Fatal(err)
	}

	missing := filepath.Join(t.TempDir(), "missing.docx")

	if _, err := converter.MarkdownFile(t.Context(), missing, anydoc.WithFormat("bogus")); !errors.Is(err, anydoc.ErrClosed) {
		t.Errorf("MarkdownFile got %v, want ErrClosed", err)
	}

	if _, err := converter.ToDocumentFile(t.Context(), missing); !errors.Is(err, anydoc.ErrClosed) {
		t.Errorf("ToDocumentFile got %v, want ErrClosed", err)
	}
}
