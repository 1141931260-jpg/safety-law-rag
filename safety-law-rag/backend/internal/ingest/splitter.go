package ingest

import "strings"

type Chunk struct {
	Content    string
	Page       int
	ChunkIndex int
}

func SplitText(text string, size, overlap int) []Chunk {
	rs := []rune(strings.TrimSpace(text))
	if len(rs) == 0 {
		return nil
	}
	if size <= 0 {
		size = 1000
	}
	if overlap < 0 {
		overlap = 0
	}
	if size <= overlap {
		overlap = size / 5
	}
	var chunks []Chunk
	start := 0
	index := 0
	for start < len(rs) {
		end := start + size
		if end > len(rs) {
			end = len(rs)
		}
		content := strings.TrimSpace(string(rs[start:end]))
		if content != "" {
			chunks = append(chunks, Chunk{Content: content, Page: 0, ChunkIndex: index})
			index++
		}
		if end >= len(rs) {
			break
		}
		next := end - overlap
		if next <= start {
			next = end
		}
		start = next
	}
	return chunks
}
