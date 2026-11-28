package sse

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) {
	return 0, errors.New("broken pipe")
}

func TestWriteEventEscapesNewlinesInJSON(t *testing.T) {
	var buf bytes.Buffer
	w := bufio.NewWriter(&buf)

	rawToken := "第一行\n\n第二行\r\nevent: fake\ndata: injected"
	if err := WriteEvent(w, "token", map[string]string{"delta": rawToken}); err != nil {
		t.Fatalf("WriteEvent() error = %v", err)
	}

	output := buf.String()
	lines := strings.Split(strings.TrimSuffix(output, "\n\n"), "\n")
	if len(lines) != 2 {
		t.Fatalf("expected exactly 2 SSE lines, got %d: %q", len(lines), output)
	}
	if lines[0] != "event: token" {
		t.Fatalf("line 0 = %q, want event: token", lines[0])
	}
	if !strings.HasPrefix(lines[1], "data: ") {
		t.Fatalf("line 1 = %q, want data: prefix", lines[1])
	}

	var decoded struct {
		Delta string `json:"delta"`
	}
	if err := json.Unmarshal([]byte(strings.TrimPrefix(lines[1], "data: ")), &decoded); err != nil {
		t.Fatalf("json.Unmarshal failed: %v", err)
	}
	if decoded.Delta != rawToken {
		t.Fatalf("decoded delta = %q, want %q", decoded.Delta, rawToken)
	}
}

func TestWriteEventPropagatesFlushError(t *testing.T) {
	w := bufio.NewWriter(failingWriter{})
	if err := WriteEvent(w, "token", map[string]string{"delta": "hi"}); err == nil {
		t.Fatal("expected error from failing writer, got nil")
	}
}
