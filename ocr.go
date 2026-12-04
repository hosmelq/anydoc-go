package anydoc

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"runtime/debug"
	"strings"
	"sync"
	"time"
)

const (
	firecrawlAPIURL  = "https://api.firecrawl.dev"
	firecrawlTimeout = 300 * time.Second
	modulePath       = "github.com/hosmelq/anydoc-go"
)

// OCRKind says why OCR with Firecrawl failed.
type OCRKind string

// The ways OCR with Firecrawl fails.
const (
	// OCRConnectionFailed means the request got no complete response, for
	// example because the connection failed or FirecrawlTimeout passed. Err
	// holds the HTTP client's error.
	OCRConnectionFailed OCRKind = "connectionFailed"
	// OCRInvalidAPIKey means Firecrawl rejected the API key, with 401.
	OCRInvalidAPIKey OCRKind = "invalidApiKey"
	// OCRMissingMarkdown means Firecrawl answered 2xx without Markdown, or
	// with a body that isn't the expected JSON.
	OCRMissingMarkdown OCRKind = "missingMarkdown"
	// OCROutOfCredits means the Firecrawl account is out of credits, with
	// 402.
	OCROutOfCredits OCRKind = "outOfCredits"
	// OCRRateLimited means Firecrawl limited the request rate, with 429.
	OCRRateLimited OCRKind = "rateLimited"
	// OCRRejected means Firecrawl answered 2xx without "success": true.
	OCRRejected OCRKind = "rejected"
	// OCRRequestFailed means Firecrawl answered with another non-2xx status.
	OCRRequestFailed OCRKind = "requestFailed"
)

// OCRError reports that OCR with Firecrawl failed.
type OCRError struct {
	// Err is the HTTP client's error, for OCRConnectionFailed.
	Err error
	// Kind says why OCR failed.
	Kind OCRKind
	// Message is Firecrawl's error, or "HTTP {status}" when its response
	// has none. It is the client's error for OCRConnectionFailed.
	Message string
	// Status is the response's status, or 0 when no response arrived.
	Status int

	keyless bool
}

func (e *OCRError) Error() string {
	switch e.Kind {
	case OCRConnectionFailed:
		return "anydoc: the OCR request to Firecrawl failed: " + e.Message
	case OCRInvalidAPIKey:
		return "anydoc: Firecrawl rejected the API key: " + e.Message
	case OCRMissingMarkdown:
		return "anydoc: Firecrawl returned no Markdown: " + e.Message
	case OCROutOfCredits:
		return "anydoc: Firecrawl is out of credits: " + e.Message
	case OCRRateLimited:
		if e.keyless {
			return "anydoc: Firecrawl rate-limited the OCR request, which had no API key; set Config.FirecrawlAPIKey, or FIRECRAWL_API_KEY for the package-level functions, for higher limits: " + e.Message
		}

		return "anydoc: Firecrawl rate-limited the OCR request: " + e.Message
	case OCRRejected:
		return "anydoc: Firecrawl rejected the document: " + e.Message
	default:
		return fmt.Sprintf("anydoc: Firecrawl responded with status %d: %s", e.Status, e.Message)
	}
}

func (e *OCRError) Unwrap() error {
	return e.Err
}

// firecrawl sends PDFs to Firecrawl Parse.
type firecrawl struct {
	apiKey  string
	client  *http.Client
	timeout time.Duration
	url     string
}

func newFirecrawl(config Config) *firecrawl {
	f := &firecrawl{
		apiKey:  config.FirecrawlAPIKey,
		client:  config.HTTPClient,
		timeout: config.FirecrawlTimeout,
		url:     config.FirecrawlAPIURL,
	}

	if f.client == nil {
		f.client = http.DefaultClient
	}

	if f.timeout == 0 {
		f.timeout = firecrawlTimeout
	}

	if f.url == "" {
		f.url = firecrawlAPIURL
	}

	f.url = strings.TrimRight(f.url, "/") + "/v2/parse"

	return f
}

// response is the part of Firecrawl's reply the library reads. Fields are
// untyped so that a field of the wrong type reads as missing.
type response struct {
	Data struct {
		Markdown any `json:"markdown"`
	} `json:"data"`
	Error   any `json:"error"`
	Success any `json:"success"`
}

// markdown sends the whole PDF to Firecrawl Parse and returns its Markdown,
// ending with a newline. It returns ctx's error when ctx is done.
func (f *firecrawl) markdown(ctx context.Context, pdf []byte, fileName string) (string, error) {
	body, contentType, err := multipartBody(pdf, fileName)
	if err != nil {
		return "", err
	}

	requestCtx, cancel := context.WithTimeout(ctx, f.timeout)
	defer cancel()

	request, err := http.NewRequestWithContext(requestCtx, http.MethodPost, f.url, body)
	if err != nil {
		return "", &OCRError{Err: err, Kind: OCRConnectionFailed, Message: err.Error()}
	}

	request.Header.Set("Accept", "application/json")
	request.Header.Set("Content-Type", contentType)

	if f.apiKey != "" {
		request.Header.Set("Authorization", "Bearer "+f.apiKey)
	}

	reply, err := f.client.Do(request)
	if err != nil {
		return "", f.failed(ctx, err, 0)
	}

	defer func() { _ = reply.Body.Close() }()

	raw, err := io.ReadAll(reply.Body)
	if err != nil {
		return "", f.failed(ctx, err, reply.StatusCode)
	}

	return f.read(reply.StatusCode, raw)
}

// failed reports a request that got no complete response, or ctx's error
// when ctx is done.
func (f *firecrawl) failed(ctx context.Context, err error, status int) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}

	return &OCRError{Err: err, Kind: OCRConnectionFailed, Message: err.Error(), Status: status}
}

// read turns Firecrawl's reply into Markdown or an *OCRError.
func (f *firecrawl) read(status int, raw []byte) (string, error) {
	var reply response

	decodeErr := json.Unmarshal(raw, &reply)

	message, ok := reply.Error.(string)
	if !ok {
		message = fmt.Sprintf("HTTP %d", status)
	}

	if status < 200 || status > 299 {
		kind := OCRRequestFailed

		switch status {
		case http.StatusUnauthorized:
			kind = OCRInvalidAPIKey
		case http.StatusPaymentRequired:
			kind = OCROutOfCredits
		case http.StatusTooManyRequests:
			kind = OCRRateLimited
		}

		return "", &OCRError{Kind: kind, Message: message, Status: status, keyless: f.apiKey == ""}
	}

	if decodeErr != nil {
		return "", &OCRError{Kind: OCRMissingMarkdown, Message: message, Status: status}
	}

	if reply.Success != true {
		return "", &OCRError{Kind: OCRRejected, Message: message, Status: status}
	}

	markdown, ok := reply.Data.Markdown.(string)
	if !ok || markdown == "" {
		return "", &OCRError{Kind: OCRMissingMarkdown, Message: message, Status: status}
	}

	if !strings.HasSuffix(markdown, "\n") {
		markdown += "\n"
	}

	return markdown, nil
}

// multipartBody encodes the parse options and the PDF as multipart form
// data, and returns it with its content type.
func multipartBody(pdf []byte, fileName string) (*bytes.Buffer, string, error) {
	body := &bytes.Buffer{}
	writer := multipart.NewWriter(body)

	if err := writer.WriteField("options", parseOptions()); err != nil {
		return nil, "", err
	}

	header := textproto.MIMEHeader{}
	header.Set("Content-Disposition", multipart.FileContentDisposition("file", fileName))
	header.Set("Content-Type", "application/pdf")

	part, err := writer.CreatePart(header)
	if err != nil {
		return nil, "", err
	}

	if _, err := part.Write(pdf); err != nil {
		return nil, "", err
	}

	if err := writer.Close(); err != nil {
		return nil, "", err
	}

	return body, writer.FormDataContentType(), nil
}

// parseOptions returns the options sent with every PDF, naming this
// library's version as the origin.
var parseOptions = sync.OnceValue(func() string {
	options, _ := json.Marshal(map[string]any{
		"origin":  "anydoc-go@" + version(),
		"parsers": []map[string]string{{"mode": "auto", "type": "pdf"}},
	})

	return string(options)
})

// version returns this module's version from the build info, or unknown.
func version() string {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return "unknown"
	}

	modules := append([]*debug.Module{&info.Main}, info.Deps...)

	for _, module := range modules {
		if module.Path != modulePath {
			continue
		}

		if module.Version != "" && module.Version != "(devel)" {
			return module.Version
		}
	}

	return "unknown"
}
