package anydoc

import (
	"path/filepath"
	"strings"
)

// Format is a document format anydoc converts.
type Format string

// The formats anydoc converts. XLSX stands for every Excel workbook: .xlsx,
// .xlsm, .xlsb, and .xls.
const (
	CSV  Format = "csv"
	DOC  Format = "doc"
	DOCX Format = "docx"
	EPUB Format = "epub"
	ODP  Format = "odp"
	ODS  Format = "ods"
	ODT  Format = "odt"
	PDF  Format = "pdf"
	PPT  Format = "ppt"
	PPTX Format = "pptx"
	RTF  Format = "rtf"
	XLSX Format = "xlsx"
)

// formats lists the formats by the code the WebAssembly module uses, from 1.
var formats = [...]Format{CSV, DOC, DOCX, EPUB, XLSX, ODP, ODS, ODT, PDF, PPT, PPTX, RTF}

// FormatFromExtension returns the format an extension names, matched
// case-insensitively, with or without a leading dot.
func FormatFromExtension(extension string) (Format, bool) {
	switch strings.ToLower(strings.TrimPrefix(extension, ".")) {
	case "csv":
		return CSV, true
	case "doc":
		return DOC, true
	case "docm", "docx":
		return DOCX, true
	case "epub":
		return EPUB, true
	case "odp":
		return ODP, true
	case "ods":
		return ODS, true
	case "odt":
		return ODT, true
	case "pdf":
		return PDF, true
	case "pot", "pps", "ppt":
		return PPT, true
	case "ppsm", "ppsx", "pptm", "pptx":
		return PPTX, true
	case "rtf":
		return RTF, true
	case "xls", "xlsb", "xlsm", "xlsx":
		return XLSX, true
	default:
		return "", false
	}
}

// FormatFromPath returns the format a path's extension names.
func FormatFromPath(path string) (Format, bool) {
	return FormatFromExtension(filepath.Ext(path))
}

func (f Format) code() uint32 {
	for i, format := range formats {
		if format == f {
			return uint32(i + 1)
		}
	}

	return 0
}

func formatOf(code uint32) (Format, bool) {
	if code == 0 || int(code) > len(formats) {
		return "", false
	}

	return formats[code-1], true
}
