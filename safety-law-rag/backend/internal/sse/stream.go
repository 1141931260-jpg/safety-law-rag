package sse

import (
	"bufio"
	"encoding/json"
	"fmt"
	"strings"
)

// WriteEvent serializes data as single-line JSON so newlines inside payloads
// (such as LLM tokens) can never break SSE frame boundaries.
func WriteEvent(w *bufio.Writer, event string, data any) error {
	cleanEvent := strings.NewReplacer("\r", "", "\n", "").Replace(strings.TrimSpace(event))
	if cleanEvent == "" {
		cleanEvent = "message"
	}
	payload, err := json.Marshal(data)
	if err != nil {
		return err
	}
	if _, err := fmt.Fprintf(w, "event: %s\ndata: %s\n\n", cleanEvent, payload); err != nil {
		return err
	}
	return w.Flush()
}
