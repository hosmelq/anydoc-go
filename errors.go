package anydoc

import (
	"encoding/binary"
	"errors"
)

// Sentinels for each [ConvertError] code, for use with errors.Is.
var (
	ErrEncrypted     = errors.New("anydoc: document is encrypted")
	ErrIO            = errors.New("anydoc: io error")
	ErrMalformed     = errors.New("anydoc: malformed document")
	ErrMissingPart   = errors.New("anydoc: missing required part")
	ErrNeedsOCR      = errors.New("anydoc: pages need OCR")
	ErrResourceLimit = errors.New("anydoc: resource limit exceeded")
	ErrUnsupported   = errors.New("anydoc: unsupported input")
)

var sentinels = map[string]error{
	"encrypted":     ErrEncrypted,
	"io":            ErrIO,
	"malformed":     ErrMalformed,
	"missingPart":   ErrMissingPart,
	"needsOcr":      ErrNeedsOCR,
	"resourceLimit": ErrResourceLimit,
	"unsupported":   ErrUnsupported,
}

// ConvertError reports that anydoc couldn't convert a document. errors.Is
// matches it against the sentinel for its code, such as [ErrNeedsOCR].
type ConvertError struct {
	// Code is anydoc's stable name for the failure: encrypted, io, malformed,
	// missingPart, needsOcr, resourceLimit, or unsupported. A later anydoc
	// may add codes.
	Code string
	// Detail says what was wrong, for malformed, resourceLimit, and
	// unsupported.
	Detail string
	// Limit names the limit hit, for resourceLimit.
	Limit string
	// Message is anydoc's description of the failure.
	Message string
	// PageCount is the document's page count, for needsOcr.
	PageCount int
	// Pages lists the 1-indexed pages that need OCR, for needsOcr.
	Pages []int
	// Part names the package part or stream, for missingPart and, when
	// known, malformed.
	Part string
}

func (e *ConvertError) Error() string {
	return "anydoc: " + e.Message
}

// Is reports whether target is the sentinel for e's code.
func (e *ConvertError) Is(target error) bool {
	sentinel, ok := sentinels[e.Code]

	return ok && sentinel == target
}

// decodeConvertError reads the module's encoding: length-prefixed code,
// message, detail, part, and limit, then the page count and the pages.
func decodeConvertError(body []byte) error {
	var fields [5]string

	for i := range fields {
		length := int(binary.LittleEndian.Uint32(body))
		fields[i] = string(body[4 : 4+length])
		body = body[4+length:]
	}

	pageCount := binary.LittleEndian.Uint32(body)
	count := int(binary.LittleEndian.Uint32(body[4:]))

	var pages []int

	for i := range count {
		pages = append(pages, int(binary.LittleEndian.Uint32(body[8+4*i:])))
	}

	return &ConvertError{
		Code:      fields[0],
		Detail:    fields[2],
		Limit:     fields[4],
		Message:   fields[1],
		PageCount: int(pageCount),
		Pages:     pages,
		Part:      fields[3],
	}
}
