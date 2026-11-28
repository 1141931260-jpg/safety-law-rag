package audit

import (
	"archive/zip"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/ledongthuc/pdf"
)

var (
	reHeadingLine = regexp.MustCompile(`^(?:#{1,4}\s+|第[一二三四五六七八九十百千万零〇\d]+[章节条]|[一二三四五六七八九十]+[、.．]\s*|\d+(?:\.\d+){0,2}\s+\S)`)
	reMultiSpace  = regexp.MustCompile(`[ \t]{2,}`)
)

// ParseSOPFile parses a .docx, .pdf, .md, or .txt SOP document into ordered, anchored blocks
// ([P0001], [T01R01], etc.) suitable for clickable cross-highlighting and quote verification.
func ParseSOPFile(path string) ([]AnchoredBlock, error) {
	ext := strings.ToLower(strings.TrimPrefix(filepath.Ext(path), "."))
	switch ext {
	case "docx":
		return ParseDOCX(path)
	case "pdf":
		return ParseAnchoredPDF(path)
	case "txt", "md":
		b, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		return parsePlainTextToBlocks(string(b), 0), nil
	default:
		return nil, errors.New("unsupported SOP file type: only docx/pdf/txt/md are supported")
	}
}

// ParseDOCX extracts paragraphs (<w:p>) and table rows (<w:tbl>/<w:tr>/<w:tc>) in document order
// using Go's standard archive/zip and encoding/xml packages, skipping tracked deletions (<w:del>).
func ParseDOCX(path string) ([]AnchoredBlock, error) {
	zr, err := zip.OpenReader(path)
	if err != nil {
		return nil, fmt.Errorf("open docx failed: %w", err)
	}
	defer zr.Close()

	var docFile *zip.File
	for _, f := range zr.File {
		if f.Name == "word/document.xml" {
			docFile = f
			break
		}
	}
	if docFile == nil {
		return nil, errors.New("invalid docx: missing word/document.xml")
	}

	rc, err := docFile.Open()
	if err != nil {
		return nil, err
	}
	defer rc.Close()

	dec := xml.NewDecoder(rc)
	var blocks []AnchoredBlock
	paraSeq := 0
	tableSeq := 0

	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("parse docx xml failed: %w", err)
		}
		start, ok := tok.(xml.StartElement)
		if !ok {
			continue
		}
		switch start.Name.Local {
		case "p":
			text, isHeading, err := readWordParagraph(dec)
			if err != nil {
				return nil, err
			}
			if text == "" {
				continue
			}
			paraSeq++
			kind := "paragraph"
			if isHeading || reHeadingLine.MatchString(text) {
				kind = "heading"
			}
			blocks = append(blocks, AnchoredBlock{
				Anchor: fmt.Sprintf("P%04d", paraSeq),
				Kind:   kind,
				Text:   text,
			})
		case "tbl":
			tableSeq++
			rows, err := readWordTable(dec)
			if err != nil {
				return nil, err
			}
			rowSeq := 0
			for _, rowText := range rows {
				if rowText == "" {
					continue
				}
				rowSeq++
				blocks = append(blocks, AnchoredBlock{
					Anchor: fmt.Sprintf("T%02dR%02d", tableSeq, rowSeq),
					Kind:   "table_row",
					Text:   rowText,
				})
			}
		}
	}

	if len(blocks) == 0 {
		return nil, errors.New("DOCX 未提取到有效文本内容")
	}
	return blocks, nil
}

func readWordParagraph(dec *xml.Decoder) (string, bool, error) {
	var buf strings.Builder
	isHeading := false
	depth := 1
	skipDelDepth := 0

	for depth > 0 {
		tok, err := dec.Token()
		if err != nil {
			return "", false, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			depth++
			if skipDelDepth > 0 {
				skipDelDepth++
				continue
			}
			switch t.Name.Local {
			case "del", "moveFrom":
				// Skip Word tracked deletions so removed clauses are never audited as active text.
				skipDelDepth = 1
			case "pStyle":
				for _, attr := range t.Attr {
					if attr.Name.Local == "val" && strings.Contains(strings.ToLower(attr.Value), "heading") {
						isHeading = true
					}
				}
			case "tab":
				buf.WriteString(" ")
			case "br", "cr":
				buf.WriteString("\n")
			case "t":
				var val string
				if err := dec.DecodeElement(&val, &t); err != nil {
					return "", false, err
				}
				depth-- // DecodeElement consumed the matching EndElement
				buf.WriteString(val)
			}
		case xml.EndElement:
			depth--
			if skipDelDepth > 0 {
				skipDelDepth--
			}
		}
	}

	return cleanBlockText(buf.String()), isHeading, nil
}

func readWordTable(dec *xml.Decoder) ([]string, error) {
	var rows []string
	depth := 1
	inRow := false
	inCell := false
	var currentCells []string
	var currentCellLines []string

	for depth > 0 {
		tok, err := dec.Token()
		if err != nil {
			return nil, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			depth++
			switch t.Name.Local {
			case "tr":
				inRow = true
				currentCells = nil
			case "tc":
				if inRow {
					inCell = true
					currentCellLines = nil
				}
			case "p":
				if inCell {
					text, _, err := readWordParagraph(dec)
					if err != nil {
						return nil, err
					}
					depth-- // readWordParagraph consumed </w:p>
					if text != "" {
						currentCellLines = append(currentCellLines, text)
					}
				}
			}
		case xml.EndElement:
			depth--
			switch t.Name.Local {
			case "tc":
				if inCell {
					cellText := strings.TrimSpace(strings.Join(currentCellLines, " "))
					currentCells = append(currentCells, cellText)
					inCell = false
				}
			case "tr":
				if inRow {
					nonEmpty := make([]string, 0, len(currentCells))
					for _, c := range currentCells {
						if c != "" {
							nonEmpty = append(nonEmpty, c)
						}
					}
					if len(nonEmpty) > 0 {
						rows = append(rows, strings.Join(nonEmpty, " | "))
					}
					inRow = false
				}
			}
		}
	}
	return rows, nil
}

func ParseAnchoredPDF(path string) ([]AnchoredBlock, error) {
	file, reader, err := pdf.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	var blocks []AnchoredBlock
	seq := 0
	numPages := reader.NumPage()
	for p := 1; p <= numPages; p++ {
		page := reader.Page(p)
		if page.V.IsNull() {
			continue
		}
		pageText, err := page.GetPlainText(nil)
		if err != nil {
			continue
		}
		pageBlocks := parsePlainTextToBlocks(pageText, p)
		for _, b := range pageBlocks {
			seq++
			b.Anchor = fmt.Sprintf("P%04d", seq)
			blocks = append(blocks, b)
		}
	}

	if len(blocks) == 0 {
		// Fallback to whole-document plain text extraction
		textReader, err := reader.GetPlainText()
		if err == nil {
			b, _ := io.ReadAll(textReader)
			blocks = parsePlainTextToBlocks(string(b), 1)
		}
	}
	if len(blocks) == 0 {
		return nil, errors.New("PDF 未提取到文本，可能是扫描版图片 PDF，当前暂不支持 OCR")
	}
	return blocks, nil
}

func parsePlainTextToBlocks(text string, page int) []AnchoredBlock {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	lines := strings.Split(text, "\n")

	var blocks []AnchoredBlock
	seq := 0
	for _, raw := range lines {
		line := cleanBlockText(raw)
		if line == "" {
			continue
		}
		seq++
		kind := "paragraph"
		if reHeadingLine.MatchString(line) {
			kind = "heading"
		}
		blocks = append(blocks, AnchoredBlock{
			Anchor: fmt.Sprintf("P%04d", seq),
			Kind:   kind,
			Page:   page,
			Text:   line,
		})
	}
	return blocks
}

func cleanBlockText(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	lines := strings.Split(s, "\n")
	clean := make([]string, 0, len(lines))
	for _, l := range lines {
		l = reMultiSpace.ReplaceAllString(strings.TrimSpace(l), " ")
		if l != "" {
			clean = append(clean, l)
		}
	}
	return strings.Join(clean, "\n")
}

// RenderAnchoredSOP builds the canonical anchored SOP document sent as a shared prefix to LLM batches.
func RenderAnchoredSOP(blocks []AnchoredBlock, maxRunes int) (string, bool) {
	var b strings.Builder
	truncated := false
	usedRunes := 0
	for _, blk := range blocks {
		line := fmt.Sprintf("[%s] %s\n", blk.Anchor, blk.Text)
		rLen := len([]rune(line))
		if maxRunes > 0 && usedRunes+rLen > maxRunes {
			truncated = true
			break
		}
		b.WriteString(line)
		usedRunes += rLen
	}
	return b.String(), truncated
}
