package api

import (
	"bufio"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/url"

	"github.com/gofiber/fiber/v2"

	"safety-law-rag/backend/internal/rag"
)

type ChatHandler struct {
	Rag *rag.Service
	DB  *sql.DB
}

func NewChatHandler(ragService *rag.Service, database *sql.DB) *ChatHandler {
	return &ChatHandler{Rag: ragService, DB: database}
}

func (h *ChatHandler) Chat(c *fiber.Ctx) error {
	var req struct {
		ConversationID string `json:"conversation_id"`
		Question       string `json:"question"`
	}
	if err := c.BodyParser(&req); err != nil {
		return err
	}
	if req.Question == "" {
		return fiber.NewError(400, "question is required")
	}
	answer, citations, cid, err := h.Rag.Ask(c.UserContext(), req.ConversationID, req.Question)
	if err != nil {
		return err
	}
	return c.JSON(fiber.Map{"conversation_id": cid, "answer": answer, "citations": citations})
}

func (h *ChatHandler) Stream(c *fiber.Ctx) error {
	question, _ := url.QueryUnescape(c.Query("question"))
	cid := c.Query("conversation_id")
	if question == "" {
		return fiber.NewError(400, "question is required")
	}

	c.Set("Content-Type", "text/event-stream; charset=utf-8")
	c.Set("Cache-Control", "no-cache")
	c.Set("Connection", "keep-alive")
	ctx := c.UserContext()
	c.Context().SetBodyStreamWriter(func(w *bufio.Writer) {
		write := func(event string, data interface{}) {
			var payload string
			if s, ok := data.(string); ok {
				payload = s
			} else {
				b, _ := json.Marshal(data)
				payload = string(b)
			}
			fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event, payload)
			w.Flush()
		}
		citations, conversationID, err := h.Rag.AskStream(ctx, cid, question, func(token string) error {
			write("token", token)
			return nil
		})
		if err != nil {
			write("app_error", err.Error())
			return
		}
		write("conversation", map[string]string{"conversation_id": conversationID})
		write("citations", citations)
		write("done", "[DONE]")
	})
	return nil
}

func (h *ChatHandler) ListConversations(c *fiber.Ctx) error {
	rows, err := h.DB.Query(`SELECT c.id,c.title,c.created_at,COALESCE(MAX(m.created_at),c.created_at) AS last_message_at,COUNT(m.id) AS message_count
		FROM conversations c
		LEFT JOIN messages m ON m.conversation_id=c.id
		GROUP BY c.id,c.title,c.created_at
		ORDER BY last_message_at DESC
		LIMIT 30`)
	if err != nil {
		return err
	}
	defer rows.Close()

	var items []fiber.Map
	for rows.Next() {
		var id, title, createdAt, lastMessageAt string
		var messageCount int
		if err := rows.Scan(&id, &title, &createdAt, &lastMessageAt, &messageCount); err != nil {
			return err
		}
		items = append(items, fiber.Map{
			"id":              id,
			"title":           title,
			"created_at":      createdAt,
			"last_message_at": lastMessageAt,
			"message_count":   messageCount,
		})
	}
	return c.JSON(items)
}

func (h *ChatHandler) GetConversation(c *fiber.Ctx) error {
	id := c.Params("id")
	var title, createdAt string
	if err := h.DB.QueryRow(`SELECT title,created_at FROM conversations WHERE id=?`, id).Scan(&title, &createdAt); err != nil {
		return fiber.NewError(404, "conversation not found")
	}

	rows, err := h.DB.Query(`SELECT id,role,content,citations,created_at FROM messages WHERE conversation_id=? ORDER BY created_at,id`, id)
	if err != nil {
		return err
	}
	defer rows.Close()

	var messages []fiber.Map
	for rows.Next() {
		var msgID, role, content, created string
		var citationsRaw sql.NullString
		if err := rows.Scan(&msgID, &role, &content, &citationsRaw, &created); err != nil {
			return err
		}
		citations := []rag.Citation{}
		if citationsRaw.Valid && citationsRaw.String != "" {
			_ = json.Unmarshal([]byte(citationsRaw.String), &citations)
		}
		messages = append(messages, fiber.Map{
			"id":         msgID,
			"role":       role,
			"content":    content,
			"citations":  citations,
			"created_at": created,
		})
	}

	return c.JSON(fiber.Map{
		"id":         id,
		"title":      title,
		"created_at": createdAt,
		"messages":   messages,
	})
}
