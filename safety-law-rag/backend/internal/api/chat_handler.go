package api

import (
	"bufio"
	"context"
	"database/sql"
	"encoding/json"

	"github.com/gofiber/fiber/v2"

	"safety-law-rag/backend/internal/rag"
	"safety-law-rag/backend/internal/sse"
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
	res, err := h.Rag.Ask(c.UserContext(), req.ConversationID, req.Question)
	if err != nil {
		return err
	}
	return c.JSON(fiber.Map{
		"conversation_id": res.ConversationID,
		"answer":          res.Answer,
		"citations":       res.Citations,
		"analysis":        res.Trace,
		"verification":    res.Verification,
	})
}

func (h *ChatHandler) Stream(c *fiber.Ctx) error {
	question := c.Query("question")
	cid := c.Query("conversation_id")
	if question == "" {
		return fiber.NewError(400, "question is required")
	}

	c.Set("Content-Type", "text/event-stream; charset=utf-8")
	c.Set("Cache-Control", "no-cache")
	c.Set("Connection", "keep-alive")
	c.Set("X-Accel-Buffering", "no")
	parentCtx := c.UserContext()
	c.Context().SetBodyStreamWriter(func(w *bufio.Writer) {
		ctx, cancel := context.WithCancel(parentCtx)
		defer cancel()

		write := func(event string, data any) error {
			if err := sse.WriteEvent(w, event, data); err != nil {
				cancel()
				return err
			}
			return nil
		}

		res, err := h.Rag.AskStream(ctx, cid, question, func(token string) error {
			return write("token", map[string]string{"delta": token})
		})
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			_ = write("app_error", map[string]string{"error": err.Error()})
			return
		}
		if err := write("conversation", map[string]string{"conversation_id": res.ConversationID}); err != nil {
			return
		}
		if err := write("analysis", res.Trace); err != nil {
			return
		}
		if err := write("citations", res.Citations); err != nil {
			return
		}
		if err := write("verification", res.Verification); err != nil {
			return
		}
		_ = write("done", map[string]bool{"done": true})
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

	items := make([]fiber.Map, 0)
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

	rows, err := h.DB.Query(`SELECT id,role,content,citations,COALESCE(analysis_json,''),COALESCE(verification_json,''),created_at FROM messages WHERE conversation_id=? ORDER BY created_at,id`, id)
	if err != nil {
		return err
	}
	defer rows.Close()

	messages := make([]fiber.Map, 0)
	for rows.Next() {
		var msgID, role, content, analysisRaw, verificationRaw, created string
		var citationsRaw sql.NullString
		if err := rows.Scan(&msgID, &role, &content, &citationsRaw, &analysisRaw, &verificationRaw, &created); err != nil {
			return err
		}
		citations := []rag.Citation{}
		if citationsRaw.Valid && citationsRaw.String != "" {
			_ = json.Unmarshal([]byte(citationsRaw.String), &citations)
		}
		item := fiber.Map{
			"id":         msgID,
			"role":       role,
			"content":    content,
			"citations":  citations,
			"created_at": created,
		}
		if analysisRaw != "" {
			var trace rag.RetrievalTrace
			if json.Unmarshal([]byte(analysisRaw), &trace) == nil {
				item["analysis"] = trace
			}
		}
		if verificationRaw != "" {
			var ver rag.VerificationResult
			if json.Unmarshal([]byte(verificationRaw), &ver) == nil {
				item["verification"] = ver
			}
		}
		messages = append(messages, item)
	}

	return c.JSON(fiber.Map{
		"id":         id,
		"title":      title,
		"created_at": createdAt,
		"messages":   messages,
	})
}

func (h *ChatHandler) DeleteConversation(c *fiber.Ctx) error {
	id := c.Params("id")
	result, err := h.DB.Exec(`DELETE FROM messages WHERE conversation_id=?`, id)
	if err != nil {
		return err
	}
	_, _ = result.RowsAffected()
	result, err = h.DB.Exec(`DELETE FROM conversations WHERE id=?`, id)
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return fiber.NewError(404, "conversation not found")
	}
	return c.JSON(fiber.Map{"id": id, "deleted": true})
}
