// Command bench compares the library's conversion times with native
// anydoc's and prints a Markdown table. Run it with mise run bench, which
// builds the native harness in native/ first.
package main

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"runtime/debug"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/hosmelq/anydoc-go"
	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/imports/wasi_snapshot_preview1"
)

func main() {
	native := flag.String("native", "native/target/release/anydoc-native", "path to the native harness")
	samples := flag.Int("samples", 5, "samples per fixture; the table shows their median")
	benchtime := flag.Duration("benchtime", 500*time.Millisecond, "how long each sample converts")
	flag.Parse()

	if err := run(os.Stdout, *native, *samples, *benchtime); err != nil {
		fmt.Fprintln(os.Stderr, "bench:", err)
		os.Exit(1)
	}
}

func run(w io.Writer, native string, samples int, benchtime time.Duration) error {
	dir, err := os.MkdirTemp("", "anydoc-bench-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(dir) }()

	paths, err := fixtures(dir)
	if err != nil {
		return err
	}

	fmt.Fprintln(os.Stderr, "Timing native anydoc")

	nativeTimes, err := nativeBench(native, samples, benchtime, paths, nil)
	if err != nil {
		return err
	}

	fmt.Fprintln(os.Stderr, "Timing native anydoc on one thread")

	singleTimes, err := nativeBench(native, samples, benchtime, paths, []string{"RAYON_NUM_THREADS=1"})
	if err != nil {
		return err
	}

	fmt.Fprintln(os.Stderr, "Timing the library")

	goTimes, err := goBench(samples, benchtime, paths)
	if err != nil {
		return err
	}

	memory, err := baseMemory()
	if err != nil {
		return err
	}

	var b strings.Builder

	fmt.Fprintf(&b, "anydoc %s, wazero %s, %s, %s/%s, %d CPUs. Median of %d samples of %s.\n\n",
		anydocVersion(), wazeroVersion(), runtime.Version(), runtime.GOOS, runtime.GOARCH, runtime.NumCPU(), samples, benchtime)
	fmt.Fprintln(&b, "| Fixture | Size | Native | Native, 1 thread | Go | Go/native | Go/native, 1 thread |")
	fmt.Fprintln(&b, "| --- | ---: | ---: | ---: | ---: | ---: | ---: |")

	for _, path := range paths {
		info, err := os.Stat(path)
		if err != nil {
			return err
		}

		name := filepath.Base(path)
		n, s, g := nativeTimes[name], singleTimes[name], goTimes[name]

		fmt.Fprintf(&b, "| %s | %s | %s | %s | %s | %.2f | %.2f |\n",
			name, size(info.Size()), duration(n), duration(s), duration(g), float64(g)/float64(n), float64(g)/float64(s))
	}

	fmt.Fprintf(&b, "\nAn instance starts with %s of memory.\n", size(int64(memory)))

	_, err = io.WriteString(w, b.String())

	return err
}

// nativeBench runs the native harness and returns each fixture's median
// time, by file name.
func nativeBench(native string, samples int, benchtime time.Duration, paths, env []string) (map[string]time.Duration, error) {
	args := append([]string{"bench", strconv.Itoa(samples), strconv.FormatInt(benchtime.Milliseconds(), 10)}, paths...)

	cmd := exec.Command(native, args...)
	cmd.Env = append(os.Environ(), env...)
	cmd.Stderr = os.Stderr

	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("run the native harness (mise run bench builds it): %w", err)
	}

	times := map[string]time.Duration{}
	scanner := bufio.NewScanner(bytes.NewReader(out))

	for scanner.Scan() {
		name, nanos, ok := strings.Cut(scanner.Text(), "\t")
		if !ok {
			return nil, fmt.Errorf("unexpected native output %q", scanner.Text())
		}

		ns, err := strconv.ParseInt(nanos, 10, 64)
		if err != nil {
			return nil, err
		}

		times[name] = time.Duration(ns)
	}

	return times, nil
}

// goBench times each fixture with testing.Benchmark and returns the median
// of the samples' times per conversion, by file name.
func goBench(samples int, benchtime time.Duration, paths []string) (map[string]time.Duration, error) {
	testing.Init()

	if err := flag.Set("test.benchtime", benchtime.String()); err != nil {
		return nil, err
	}

	converter := anydoc.New(anydoc.Config{})
	defer func() { _ = converter.Close(context.Background()) }()

	if err := converter.Precompile(context.Background()); err != nil {
		return nil, err
	}

	times := map[string]time.Duration{}

	for _, path := range paths {
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}

		var (
			failure error
			results []time.Duration
		)

		for range samples {
			result := testing.Benchmark(func(b *testing.B) {
				if err := benchMarkdown(b, converter, path, data); err != nil {
					failure = err
				}
			})

			if failure != nil {
				return nil, fmt.Errorf("%s: %w", path, failure)
			}

			results = append(results, time.Duration(result.NsPerOp()))
		}

		slices.Sort(results)
		times[filepath.Base(path)] = results[len(results)/2]
	}

	return times, nil
}

// benchMarkdown converts data to Markdown b.N times with the format the
// path's extension names, as the native harness does. A conversion may fail
// with a *ConvertError, as the abuse cases do; any other error stops it.
func benchMarkdown(b *testing.B, converter *anydoc.Converter, path string, data []byte) error {
	format, _ := anydoc.FormatFromPath(path)
	ctx := context.Background()

	for b.Loop() {
		_, err := converter.Markdown(ctx, data, anydoc.WithFormat(format))

		var convertErr *anydoc.ConvertError
		if err != nil && !errors.As(err, &convertErr) {
			return err
		}
	}

	return nil
}

// baseMemory returns the memory of a new instance of the embedded module.
func baseMemory() (uint32, error) {
	ctx := context.Background()

	wasm, err := os.ReadFile(filepath.Join("..", "wasm", "anydoc.wasm"))
	if err != nil {
		return 0, err
	}

	r := wazero.NewRuntime(ctx)
	defer func() { _ = r.Close(ctx) }()

	wasi_snapshot_preview1.MustInstantiate(ctx, r)

	instance, err := r.InstantiateWithConfig(ctx, wasm, wazero.NewModuleConfig().WithName("").WithStartFunctions("_initialize"))
	if err != nil {
		return 0, err
	}

	return instance.Memory().Size(), nil
}

func anydocVersion() string {
	manifest, err := os.ReadFile(filepath.Join("..", "wasm", "Cargo.toml"))
	if err != nil {
		return "unknown"
	}

	match := regexp.MustCompile(`anydoc = "=([^"]+)"`).FindSubmatch(manifest)
	if match == nil {
		return "unknown"
	}

	return string(match[1])
}

func wazeroVersion() string {
	if info, ok := debug.ReadBuildInfo(); ok {
		for _, dep := range info.Deps {
			if dep.Path == "github.com/tetratelabs/wazero" {
				return dep.Version
			}
		}
	}

	return "unknown"
}

// duration shows d in milliseconds to three significant digits, and to the
// millisecond from 100 ms up.
func duration(d time.Duration) string {
	ms := float64(d) / float64(time.Millisecond)

	switch {
	case ms < 1:
		return fmt.Sprintf("%.3f ms", ms)
	case ms < 10:
		return fmt.Sprintf("%.2f ms", ms)
	case ms < 100:
		return fmt.Sprintf("%.1f ms", ms)
	default:
		return fmt.Sprintf("%.0f ms", ms)
	}
}

func size(n int64) string {
	switch {
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MiB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.0f KiB", float64(n)/(1<<10))
	default:
		return fmt.Sprintf("%d B", n)
	}
}
