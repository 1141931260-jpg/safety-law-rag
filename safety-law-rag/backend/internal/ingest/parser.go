package ingest

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/ledongthuc/pdf"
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
		return "", errors.New("unsupported file type: only txt/md/pdf are supported")
	}
}

func ParsePDF(path string) (string, error) {
	file, reader, err := pdf.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()

	textReader, err := reader.GetPlainText()
	if err != nil {
		return "", err
	}
	b, err := io.ReadAll(textReader)
	if err != nil {
		return "", err
	}
	text := strings.TrimSpace(string(b))
	if text == "" {
		return "", errors.New("PDF 未提取到文本，可能是扫描版图片 PDF，当前暂不支持 OCR")
	}
	return text, nil
}
