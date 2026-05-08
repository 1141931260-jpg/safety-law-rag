package api

import (
	"database/sql"

	"github.com/gofiber/fiber/v2"

	"safety-law-rag/backend/internal/config"
	"safety-law-rag/backend/internal/rag"
)

func RegisterRoutes(app *fiber.App, cfg config.Config, database *sql.DB, ragService *rag.Service) {
	app.Use(func(c *fiber.Ctx) error {
		c.Set("Access-Control-Allow-Origin", "*")
		c.Set("Access-Control-Allow-Headers", "Origin, Content-Type, Accept")
		c.Set("Access-Control-Allow-Methods", "GET,POST,PUT,DELETE,OPTIONS")
		if c.Method() == fiber.MethodOptions {
			return c.SendStatus(fiber.StatusNoContent)
		}
		return c.Next()
	})

	api := app.Group("/api")
	api.Get("/health", Health)
	dh := NewDocumentHandler(cfg, database, ragService)
	api.Post("/documents/upload", dh.Upload)
	api.Get("/documents", dh.List)
	api.Post("/documents/:id/ingest", dh.Ingest)

	ch := NewChatHandler(ragService, database)
	api.Post("/chat", ch.Chat)
	api.Get("/chat/stream", ch.Stream)
	api.Get("/conversations", ch.ListConversations)
	api.Get("/conversations/:id", ch.GetConversation)
}
