package anydoc

import (
	"bytes"
	"testing"
)

func idle(c *Converter) int {
	return len(c.module.idle)
}

func TestReusesAnInstanceAfterAConversion(t *testing.T) {
	t.Parallel()

	converter := New(Config{})

	for range 3 {
		if _, err := converter.Markdown(t.Context(), []byte("a,b\n"), WithFormat(CSV)); err != nil {
			t.Fatal(err)
		}

		if got := idle(converter); got != 1 {
			t.Fatalf("got %d idle instances, want 1", got)
		}
	}
}

func TestClosesAnInstanceThatGrewPast64MiB(t *testing.T) {
	t.Parallel()

	converter := New(Config{})

	if _, err := converter.Markdown(t.Context(), []byte("a,b\n"), WithFormat(CSV)); err != nil {
		t.Fatal(err)
	}

	// Converting 1 MiB of CSV grows the instance's memory to about 90 MiB.
	csv := bytes.Repeat([]byte("a,b,c,d\n"), 128<<10)

	if _, err := converter.Markdown(t.Context(), csv, WithFormat(CSV)); err != nil {
		t.Fatal(err)
	}

	if got := idle(converter); got != 0 {
		t.Fatalf("got %d idle instances, want the grown one closed", got)
	}
}

func TestClosesAnInstanceThatTrapped(t *testing.T) {
	t.Parallel()

	converter := New(Config{memoryLimitPages: 64})

	csv := bytes.Repeat([]byte("a,b,c,d\n"), 32<<10)

	if _, err := converter.Markdown(t.Context(), csv, WithFormat(CSV)); err == nil {
		t.Fatal("got no error, want ErrAborted")
	}

	if got := idle(converter); got != 0 {
		t.Fatalf("got %d idle instances, want the trapped one closed", got)
	}
}
