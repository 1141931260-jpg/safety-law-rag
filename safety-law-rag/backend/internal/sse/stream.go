package sse

import (
	"encoding/json"
	"fmt"

	"github.com/gofiber/fiber/v2"
)

func Send(c *fiber.Ctx, event string, data interface{}) error {
	var payload string
	switch v := data.(type) {
	case string:
		payload = v
	default:
		b, _ := json.Marshal(v)
		payload = string(b)
	}
	_, err := fmt.Fprintf(c.Context(), "event: %s\ndata: %s\n\n", event, payload)
	return err
}
