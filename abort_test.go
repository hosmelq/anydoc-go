package anydoc

import (
	"bytes"
	"errors"
	"testing"
)

func TestAbortsWhenTheModuleTrapsAndKeepsConverting(t *testing.T) {
	// 64 pages leave room for the 256 KiB input but not for converting it,
	// so the module runs out of memory mid-conversion and traps.
	converter := New(Config{memoryLimitPages: 64})

	csv := bytes.Repeat([]byte("a,b,c,d\n"), 32<<10)

	if _, err := converter.Markdown(t.Context(), csv, WithFormat(CSV)); !errors.Is(err, ErrAborted) {
		t.Fatalf("got %v, want ErrAborted", err)
	}

	markdown, err := converter.Markdown(t.Context(), []byte("name,total\nNorth,42\n"), WithFormat(CSV))
	if err != nil || markdown == "" {
		t.Fatalf("got (%q, %v) after a trap, want Markdown", markdown, err)
	}
}
