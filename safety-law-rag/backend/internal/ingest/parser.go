package ingest

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
)

func ParseFile(path string) (string, error) {
	ext := strings.ToLower(strings.TrimPrefix(filepath.Ext(path), "."))
	switch ext {
	case "txt", "md":
		b, err := os.ReadFile(path)
		return string(b), err
	case "pdf":
		return ParsePDF(path)
	default:
		return "", errors.New("unsupported file type: only txt/md are supported")
	}
}

func ParsePDF(path string) (string, error) {
	return "", errors.New("PDF parsing is not implemented yet")
}
