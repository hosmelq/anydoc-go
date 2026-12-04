package anydoc

import (
	"context"
	_ "embed"
	"encoding/binary"
	"errors"
	"fmt"
	"runtime"
	"sync"

	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/api"
	"github.com/tetratelabs/wazero/imports/wasi_snapshot_preview1"
)

//go:embed wasm/anydoc.wasm
var wasm []byte

// statusOK marks a result buffer that holds the conversion's output.
const statusOK = 0

// ErrAborted reports that anydoc's module stopped mid-conversion, from a
// panic inside anydoc or from running out of memory.
var ErrAborted = errors.New("anydoc: conversion aborted")

// ErrClosed reports a call on a [Converter] after [Converter.Close].
var ErrClosed = errors.New("anydoc: converter closed")

// maxIdleMemory is the memory past which an instance is closed after its
// conversion instead of kept idle, because WebAssembly memory never shrinks.
const maxIdleMemory = 64 << 20

// module compiles anydoc's WebAssembly module once, shared by all its
// instances, and keeps up to one idle instance per CPU for later calls,
// because an instance runs one call at a time.
type module struct {
	cacheDir         string
	idle             chan api.Module
	memoryLimitPages uint32

	mu        sync.Mutex
	closed    bool
	compiled  *compiled
	compiling chan struct{}
	err       error
}

type compiled struct {
	cache   wazero.CompilationCache
	code    wazero.CompiledModule
	runtime wazero.Runtime
}

func newModule(cacheDir string, memoryLimitPages uint32) *module {
	return &module{
		cacheDir:         cacheDir,
		idle:             make(chan api.Module, runtime.GOMAXPROCS(0)),
		memoryLimitPages: memoryLimitPages,
	}
}

// compile returns the compiled module, compiling it on the first call. It
// returns ctx's error as soon as ctx is done; the compile goes on in the
// background for later calls.
func (m *module) compile(ctx context.Context) (*compiled, error) {
	m.mu.Lock()

	if m.closed {
		m.mu.Unlock()

		return nil, ErrClosed
	}

	if m.compiling == nil {
		m.compiling = make(chan struct{})

		go m.build()
	}

	compiling := m.compiling
	m.mu.Unlock()

	select {
	case <-compiling:
	case <-ctx.Done():
		return nil, ctx.Err()
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	if m.closed {
		return nil, ErrClosed
	}

	return m.compiled, m.err
}

func (m *module) build() {
	compiled, err := m.newCompiled(context.Background())

	m.mu.Lock()
	defer m.mu.Unlock()

	if m.closed && compiled != nil {
		_ = compiled.close(context.Background())
	}

	m.compiled, m.err = compiled, err
	close(m.compiling)
}

// setup serializes creating runtimes and caches, because wazero caches its
// own version in a global without synchronization when it first does either.
var setup sync.Mutex

func (m *module) newCompiled(ctx context.Context) (*compiled, error) {
	setup.Lock()

	config := wazero.NewRuntimeConfig()
	if m.memoryLimitPages > 0 {
		config = config.WithMemoryLimitPages(m.memoryLimitPages)
	}

	c := &compiled{}

	if m.cacheDir != "" {
		cache, err := wazero.NewCompilationCacheWithDir(m.cacheDir)
		if err != nil {
			setup.Unlock()

			return nil, fmt.Errorf("anydoc: open cache directory: %w", err)
		}

		c.cache = cache
		config = config.WithCompilationCache(cache)
	}

	c.runtime = wazero.NewRuntimeWithConfig(ctx, config)

	setup.Unlock()

	if _, err := wasi_snapshot_preview1.Instantiate(ctx, c.runtime); err != nil {
		_ = c.close(ctx)

		return nil, fmt.Errorf("anydoc: instantiate WASI: %w", err)
	}

	code, err := c.runtime.CompileModule(ctx, wasm)
	if err != nil {
		_ = c.close(ctx)

		return nil, fmt.Errorf("anydoc: compile module: %w", err)
	}

	c.code = code

	return c, nil
}

func (c *compiled) close(ctx context.Context) error {
	err := c.runtime.Close(ctx)

	if c.cache != nil {
		err = errors.Join(err, c.cache.Close(ctx))
	}

	return err
}

// close releases the compiled module and every instance. Later calls return
// ErrClosed.
func (m *module) close(ctx context.Context) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.closed {
		return nil
	}

	m.closed = true

	for {
		select {
		case instance := <-m.idle:
			_ = instance.Close(ctx)
		default:
			if m.compiled == nil {
				return nil
			}

			return m.compiled.close(ctx)
		}
	}
}

func (m *module) isClosed() bool {
	m.mu.Lock()
	defer m.mu.Unlock()

	return m.closed
}

// instance returns an idle instance or creates one.
func (m *module) instance(ctx context.Context, compiled *compiled) (api.Module, error) {
	select {
	case instance := <-m.idle:
		return instance, nil
	default:
	}

	instance, err := compiled.runtime.InstantiateModule(ctx, compiled.code, wazero.NewModuleConfig().WithName("").WithStartFunctions("_initialize"))
	if err != nil {
		return nil, fmt.Errorf("anydoc: instantiate module: %w", err)
	}

	return instance, nil
}

// release keeps instance idle for a later call, unless its memory grew past
// maxIdleMemory or enough instances are idle already.
func (m *module) release(ctx context.Context, instance api.Module) {
	if instance.Memory().Size() <= maxIdleMemory {
		select {
		case m.idle <- instance:
			return
		default:
		}
	}

	_ = instance.Close(ctx)
}

// detect returns the format code anydoc detects in data, or 0.
func (m *module) detect(ctx context.Context, data []byte) (uint32, error) {
	var code uint32

	err := m.run(ctx, data, func(ctx context.Context, instance api.Module, ptr uint32) error {
		results, err := instance.ExportedFunction("anydoc_detect").Call(ctx, uint64(ptr), uint64(len(data)))
		if err != nil {
			return err
		}

		code = uint32(results[0])

		return free(ctx, instance, ptr, uint32(len(data)))
	})
	if err != nil {
		return 0, err
	}

	return code, nil
}

// markdown converts data and returns the Markdown, or a *ConvertError.
func (m *module) markdown(ctx context.Context, data []byte, format, fallback uint32) (string, error) {
	var markdown string

	err := m.convert(ctx, data, "anydoc_markdown", format, fallback, func(body []byte) {
		markdown = string(body)
	})
	if err != nil {
		return "", err
	}

	return markdown, nil
}

// document converts data and returns the document model, or a
// *ConvertError.
func (m *module) document(ctx context.Context, data []byte, format, fallback uint32) (*Document, error) {
	var doc *Document

	err := m.convert(ctx, data, "anydoc_document", format, fallback, func(body []byte) {
		doc = decodeDocument(body)
	})
	if err != nil {
		return nil, err
	}

	return doc, nil
}

// convert calls the conversion function export and passes a successful
// result's payload to read, which must copy what it keeps.
func (m *module) convert(ctx context.Context, data []byte, export string, format, fallback uint32, read func([]byte)) error {
	var convertErr error

	err := m.run(ctx, data, func(ctx context.Context, instance api.Module, ptr uint32) error {
		results, err := instance.ExportedFunction(export).Call(ctx, uint64(ptr), uint64(len(data)), uint64(format), uint64(fallback))
		if err != nil {
			return err
		}

		if err := free(ctx, instance, ptr, uint32(len(data))); err != nil {
			return err
		}

		return readResult(ctx, instance, uint32(results[0]), func(status uint32, body []byte) {
			if status == statusOK {
				read(body)
			} else {
				convertErr = decodeConvertError(body)
			}
		})
	})
	if err != nil {
		return err
	}

	return convertErr
}

// run copies data into an instance, calls fn with its address, and keeps
// the instance idle afterwards. An error from fn is a trap or a broken
// result, so it comes back as ErrAborted and the instance is closed.
//
// wazero can only interrupt a running call if every call checks for it,
// which makes conversions several times slower. Instead, run converts in a
// goroutine and returns ctx's error as soon as ctx is done. A conversion
// already running finishes in the background and its instance is closed.
// Once run returns an error, fn's results must not be read.
func (m *module) run(ctx context.Context, data []byte, fn func(context.Context, api.Module, uint32) error) error {
	compiled, err := m.compile(ctx)
	if err != nil {
		return err
	}

	// copying keeps run from returning while data is being copied into the
	// instance, so the caller may reuse data once run returns.
	var copying sync.Mutex

	done := make(chan error, 1)

	go func() {
		done <- m.call(ctx, compiled, &copying, data, fn)
	}()

	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		copying.Lock()
		defer copying.Unlock()

		return ctx.Err()
	}
}

func (m *module) call(caller context.Context, compiled *compiled, copying *sync.Mutex, data []byte, fn func(context.Context, api.Module, uint32) error) error {
	ctx := context.WithoutCancel(caller)

	instance, err := m.instance(ctx, compiled)
	if err != nil {
		return err
	}

	ptr, err := write(ctx, caller, copying, instance, data)
	if err == nil {
		err = fn(ctx, instance, ptr)
	}

	switch {
	case caller.Err() != nil:
		_ = instance.Close(ctx)

		return caller.Err()
	case err != nil:
		_ = instance.Close(ctx)

		return fmt.Errorf("%w: %w", ErrAborted, err)
	default:
		m.release(ctx, instance)

		return nil
	}
}

// write copies data into memory the instance allocates, unless the caller
// has gone.
func write(ctx, caller context.Context, copying *sync.Mutex, instance api.Module, data []byte) (uint32, error) {
	results, err := instance.ExportedFunction("anydoc_alloc").Call(ctx, uint64(len(data)))
	if err != nil {
		return 0, err
	}

	copying.Lock()
	defer copying.Unlock()

	if err := caller.Err(); err != nil {
		return 0, err
	}

	ptr := uint32(results[0])

	if !instance.Memory().Write(ptr, data) {
		return 0, errors.New("input out of memory range")
	}

	return ptr, nil
}

func free(ctx context.Context, instance api.Module, ptr, length uint32) error {
	_, err := instance.ExportedFunction("anydoc_free").Call(ctx, uint64(ptr), uint64(length))

	return err
}

// readResult passes a result buffer's status and payload to read, which must
// copy what it keeps because the payload is a view of the instance's memory,
// then frees the buffer.
func readResult(ctx context.Context, instance api.Module, ptr uint32, read func(status uint32, body []byte)) error {
	header, ok := instance.Memory().Read(ptr, 8)
	if !ok {
		return errors.New("result out of memory range")
	}

	status := binary.LittleEndian.Uint32(header)
	length := binary.LittleEndian.Uint32(header[4:])

	body, ok := instance.Memory().Read(ptr+8, length)
	if !ok {
		return errors.New("result out of memory range")
	}

	read(status, body)

	return free(ctx, instance, ptr, 8+length)
}
