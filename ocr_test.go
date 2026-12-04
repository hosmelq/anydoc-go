package anydoc_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/hosmelq/anydoc-go"
)

const scanned = "pdf-handmade-scanned.pdf"

// ocrCacheDir is a compilation cache the OCR tests share, so each converter
// they create compiles the module from it instead of from scratch.
var ocrCacheDir = sync.OnceValues(func() (string, error) {
	return os.MkdirTemp("", "anydoc-go-ocr-test-")
})

func TestMain(m *testing.M) {
	code := m.Run()

	if dir, err := ocrCacheDir(); err == nil {
		_ = os.RemoveAll(dir)
	}

	os.Exit(code)
}

// ocrConverter returns a converter for config that compiles from the shared
// cache and closes when the test ends.
func ocrConverter(t *testing.T, config anydoc.Config) *anydoc.Converter {
	t.Helper()

	dir, err := ocrCacheDir()
	if err != nil {
		t.Fatal(err)
	}

	config.CacheDir = dir
	converter := anydoc.New(config)
	t.Cleanup(func() { _ = converter.Close(context.Background()) })

	return converter
}

// parseRequest is what the fake Firecrawl saw.
type parseRequest struct {
	accept        string
	authorization string
	contentType   string
	file          []byte
	fileName      string
	method        string
	options       string
	path          string
}

// firecrawl is a fake Firecrawl Parse that records each request and replies
// with status and body.
type firecrawl struct {
	mu       sync.Mutex
	requests []parseRequest
	server   *httptest.Server
}

func fakeFirecrawl(t *testing.T, status int, body string) *firecrawl {
	t.Helper()

	f := &firecrawl{}
	f.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		request := parseRequest{
			accept:        r.Header.Get("Accept"),
			authorization: r.Header.Get("Authorization"),
			method:        r.Method,
			path:          r.URL.Path,
		}

		_, params, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if err != nil {
			t.Errorf("request content type: %v", err)
		}

		reader := multipart.NewReader(r.Body, params["boundary"])

		for {
			part, err := reader.NextPart()
			if errors.Is(err, io.EOF) {
				break
			}

			if err != nil {
				t.Errorf("multipart: %v", err)

				break
			}

			contents, _ := io.ReadAll(part)

			switch part.FormName() {
			case "file":
				request.contentType = part.Header.Get("Content-Type")
				request.file = contents
				request.fileName = part.FileName()
			case "options":
				request.options = string(contents)
			}
		}

		f.mu.Lock()
		f.requests = append(f.requests, request)
		f.mu.Unlock()

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = io.WriteString(w, body)
	}))
	t.Cleanup(f.server.Close)

	return f
}

func (f *firecrawl) sent() []parseRequest {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.requests
}

func parsed(markdown string) string {
	body, _ := json.Marshal(map[string]any{"data": map[string]any{"markdown": markdown}, "success": true})

	return string(body)
}

func TestSendsAPDFThatNeedsOCRToFirecrawl(t *testing.T) {
	f := fakeFirecrawl(t, http.StatusOK, parsed("# Scanned"))
	converter := ocrConverter(t, anydoc.Config{FirecrawlAPIKey: "fc-secret", FirecrawlAPIURL: f.server.URL + "/"})

	markdown, err := converter.MarkdownFile(t.Context(), filepath.Join("testdata", scanned), anydoc.WithOCR())
	if err != nil {
		t.Fatal(err)
	}

	if markdown != "# Scanned\n" {
		t.Errorf("got %q, want %q", markdown, "# Scanned\n")
	}

	requests := f.sent()
	if len(requests) != 1 {
		t.Fatalf("sent %d requests, want 1", len(requests))
	}

	request := requests[0]

	if request.method != http.MethodPost || request.path != "/v2/parse" {
		t.Errorf("sent %s %s, want POST /v2/parse", request.method, request.path)
	}

	if request.accept != "application/json" {
		t.Errorf("Accept is %q", request.accept)
	}

	if request.authorization != "Bearer fc-secret" {
		t.Errorf("Authorization is %q", request.authorization)
	}

	if request.fileName != scanned || request.contentType != "application/pdf" || string(request.file) != string(fixture(t, scanned)) {
		t.Errorf("sent file %q (%s, %d bytes), want the PDF as %q", request.fileName, request.contentType, len(request.file), scanned)
	}

	var options struct {
		Origin  string `json:"origin"`
		Parsers []struct {
			Mode string `json:"mode"`
			Type string `json:"type"`
		} `json:"parsers"`
	}

	if err := json.Unmarshal([]byte(request.options), &options); err != nil {
		t.Fatalf("options %q: %v", request.options, err)
	}

	if len(options.Parsers) != 1 || options.Parsers[0].Type != "pdf" || options.Parsers[0].Mode != "auto" {
		t.Errorf("options parsers are %+v", options.Parsers)
	}

	if version, ok := strings.CutPrefix(options.Origin, "anydoc-go@"); !ok || version == "" {
		t.Errorf("options origin is %q", options.Origin)
	}
}

func TestSendsBytesAsDocumentPDFWithoutATokenWhenNoKeyIsSet(t *testing.T) {
	f := fakeFirecrawl(t, http.StatusOK, parsed("# Scanned\n"))
	converter := ocrConverter(t, anydoc.Config{FirecrawlAPIURL: f.server.URL})

	markdown, err := converter.Markdown(t.Context(), fixture(t, scanned), anydoc.WithOCR())
	if err != nil || markdown != "# Scanned\n" {
		t.Fatalf("got (%q, %v), want %q", markdown, err, "# Scanned\n")
	}

	request := f.sent()[0]

	if request.authorization != "" {
		t.Errorf("Authorization is %q, want none", request.authorization)
	}

	if request.fileName != "document.pdf" {
		t.Errorf("sent the file as %q, want document.pdf", request.fileName)
	}
}

func TestSendsTheFileNameGiven(t *testing.T) {
	f := fakeFirecrawl(t, http.StatusOK, parsed("# Scanned"))
	converter := ocrConverter(t, anydoc.Config{FirecrawlAPIURL: f.server.URL})

	if _, err := converter.Markdown(t.Context(), fixture(t, scanned), anydoc.WithFileName("contract.pdf"), anydoc.WithOCR()); err != nil {
		t.Fatal(err)
	}

	if name := f.sent()[0].fileName; name != "contract.pdf" {
		t.Errorf("sent the file as %q, want contract.pdf", name)
	}
}

func TestSendsTheRequestThroughTheConfiguredClient(t *testing.T) {
	f := fakeFirecrawl(t, http.StatusOK, parsed("# Scanned"))

	var routed bool

	client := &http.Client{Transport: roundTripper(func(r *http.Request) (*http.Response, error) {
		routed = true

		return http.DefaultTransport.RoundTrip(r)
	})}
	converter := ocrConverter(t, anydoc.Config{FirecrawlAPIURL: f.server.URL, HTTPClient: client})

	if _, err := converter.Markdown(t.Context(), fixture(t, scanned), anydoc.WithOCR()); err != nil {
		t.Fatal(err)
	}

	if !routed {
		t.Error("the request skipped the configured client")
	}
}

type roundTripper func(*http.Request) (*http.Response, error)

func (f roundTripper) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func TestAPDFThatNeedsOCRSendsNothingWithoutWithOCR(t *testing.T) {
	f := fakeFirecrawl(t, http.StatusOK, parsed("# Scanned"))
	converter := ocrConverter(t, anydoc.Config{FirecrawlAPIURL: f.server.URL})

	_, err := converter.MarkdownFile(t.Context(), filepath.Join("testdata", scanned))
	if !errors.Is(err, anydoc.ErrNeedsOCR) {
		t.Fatalf("got %v, want ErrNeedsOCR", err)
	}

	if n := len(f.sent()); n != 0 {
		t.Errorf("sent %d requests, want none", n)
	}
}

func TestADocumentThatConvertsLocallySendsNothing(t *testing.T) {
	f := fakeFirecrawl(t, http.StatusOK, parsed("# Scanned"))
	converter := ocrConverter(t, anydoc.Config{FirecrawlAPIURL: f.server.URL})

	markdown, err := converter.MarkdownFile(t.Context(), filepath.Join("testdata", "pdf-text.pdf"), anydoc.WithOCR())
	assertMarkdown(t, "pdf-text.pdf", markdown, err)

	if n := len(f.sent()); n != 0 {
		t.Errorf("sent %d requests, want none", n)
	}
}

func TestReportsWhyOCRFailed(t *testing.T) {
	cases := []struct {
		body    string
		keyless bool
		kind    anydoc.OCRKind
		message string
		name    string
		status  int
		text    string
	}{
		{`{"error":"Unauthorized: Invalid token","success":false}`, false, anydoc.OCRInvalidAPIKey, "Unauthorized: Invalid token", "invalid key", 401, "rejected the API key"},
		{`{"error":"Insufficient credits","success":false}`, false, anydoc.OCROutOfCredits, "Insufficient credits", "out of credits", 402, "out of credits"},
		{`{"error":"Rate limit exceeded","success":false}`, false, anydoc.OCRRateLimited, "Rate limit exceeded", "rate limited", 429, "rate-limited"},
		{`{"error":"Rate limit exceeded","success":false}`, true, anydoc.OCRRateLimited, "Rate limit exceeded", "rate limited without a key", 429, "set Config.FirecrawlAPIKey, or FIRECRAWL_API_KEY for the package-level functions,"},
		{`{"error":"Internal error","success":false}`, false, anydoc.OCRRequestFailed, "Internal error", "another status", 500, "status 500"},
		{`<html>Bad gateway</html>`, false, anydoc.OCRRequestFailed, "HTTP 503", "another status without an error", 503, "HTTP 503"},
		{`{"error":"Parse failed","success":false}`, false, anydoc.OCRRejected, "Parse failed", "rejected", 200, "Parse failed"},
		{`{"data":{"markdown":"# Scanned"}}`, false, anydoc.OCRRejected, "HTTP 200", "rejected without an error", 200, "HTTP 200"},
		{parsed(""), false, anydoc.OCRMissingMarkdown, "HTTP 200", "empty Markdown", 200, "no Markdown: HTTP 200"},
		{`{"success":true,"data":{}}`, false, anydoc.OCRMissingMarkdown, "HTTP 200", "no Markdown", 200, "no Markdown: HTTP 200"},
		{`{"error":"Partial parse","success":true,"data":{}}`, false, anydoc.OCRMissingMarkdown, "Partial parse", "no Markdown with an error", 200, "no Markdown: Partial parse"},
		{`<html>OK</html>`, false, anydoc.OCRMissingMarkdown, "HTTP 200", "not JSON", 200, "no Markdown: HTTP 200"},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := fakeFirecrawl(t, c.status, c.body)

			config := anydoc.Config{FirecrawlAPIKey: "fc-secret", FirecrawlAPIURL: f.server.URL}
			if c.keyless {
				config.FirecrawlAPIKey = ""
			}

			_, err := ocrConverter(t, config).Markdown(t.Context(), fixture(t, scanned), anydoc.WithOCR())

			var ocrErr *anydoc.OCRError
			if !errors.As(err, &ocrErr) {
				t.Fatalf("got %v, want an *OCRError", err)
			}

			if ocrErr.Kind != c.kind || ocrErr.Status != c.status || ocrErr.Message != c.message || ocrErr.Err != nil {
				t.Errorf("got %+v, want kind %s, status %d, message %q", ocrErr, c.kind, c.status, c.message)
			}

			if !strings.Contains(err.Error(), c.text) {
				t.Errorf("error %q lacks %q", err, c.text)
			}

			if !c.keyless && strings.Contains(err.Error(), "FirecrawlAPIKey") {
				t.Errorf("error %q suggests a key that is set", err)
			}
		})
	}
}

func TestReportsAFailedConnection(t *testing.T) {
	f := fakeFirecrawl(t, http.StatusOK, parsed("# Scanned"))
	f.server.Close()

	_, err := ocrConverter(t, anydoc.Config{FirecrawlAPIURL: f.server.URL}).Markdown(t.Context(), fixture(t, scanned), anydoc.WithOCR())

	var ocrErr *anydoc.OCRError
	if !errors.As(err, &ocrErr) || ocrErr.Kind != anydoc.OCRConnectionFailed || ocrErr.Status != 0 || ocrErr.Err == nil {
		t.Fatalf("got %#v, want a connection failure wrapping the client's error", err)
	}
}

func TestReportsAResponseCutShortAsAConnectionFailure(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Length", "100")
		w.WriteHeader(http.StatusBadGateway)
		_, _ = io.WriteString(w, `{"error":`)
		w.(http.Flusher).Flush()

		panic(http.ErrAbortHandler)
	}))
	t.Cleanup(server.Close)

	_, err := ocrConverter(t, anydoc.Config{FirecrawlAPIURL: server.URL}).Markdown(t.Context(), fixture(t, scanned), anydoc.WithOCR())

	var ocrErr *anydoc.OCRError
	if !errors.As(err, &ocrErr) || ocrErr.Kind != anydoc.OCRConnectionFailed || ocrErr.Status != http.StatusBadGateway || ocrErr.Err == nil {
		t.Fatalf("got %#v, want a connection failure with status 502 wrapping the read error", err)
	}
}

func TestTimesOutAsAConnectionFailure(t *testing.T) {
	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		<-release
	}))
	t.Cleanup(server.Close)
	t.Cleanup(func() { close(release) })

	client := &http.Client{Timeout: time.Minute}
	converter := ocrConverter(t, anydoc.Config{FirecrawlAPIURL: server.URL, FirecrawlTimeout: 50 * time.Millisecond, HTTPClient: client})

	_, err := converter.Markdown(t.Context(), fixture(t, scanned), anydoc.WithOCR())

	var ocrErr *anydoc.OCRError
	if !errors.As(err, &ocrErr) || ocrErr.Kind != anydoc.OCRConnectionFailed || !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("got %v, want a connection failure from the deadline", err)
	}

	if client.Timeout != time.Minute {
		t.Errorf("the client's timeout changed to %s", client.Timeout)
	}
}

func TestReturnsAsSoonAsTheContextIsDoneDuringTheRequest(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())

	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		cancel()
		<-release
	}))
	t.Cleanup(server.Close)
	t.Cleanup(func() { close(release) })

	converter := ocrConverter(t, anydoc.Config{FirecrawlAPIURL: server.URL})

	if _, err := converter.Markdown(ctx, fixture(t, scanned), anydoc.WithOCR()); !errors.Is(err, context.Canceled) {
		t.Fatalf("got %v, want context.Canceled", err)
	}
}
