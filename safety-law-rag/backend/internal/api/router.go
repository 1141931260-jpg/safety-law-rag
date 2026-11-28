package api

import (
	"database/sql"

	"github.com/gofiber/fiber/v2"

	"safety-law-rag/backend/internal/audit"
	"safety-law-rag/backend/internal/config"
	"safety-law-rag/backend/internal/graph"
	"safety-law-rag/backend/internal/rag"
)

func RegisterRoutes(app *fiber.App, cfg config.Config, database *sql.DB, ragService *rag.Service, auditService *audit.Service, graphService ...*graph.Service) {
	app.Use(func(c *fiber.Ctx) error {
		c.Set("Access-Control-Allow-Origin", "*")
		c.Set("Access-Control-Allow-Headers", "Origin, Content-Type, Accept")
		c.Set("Access-Control-Allow-Methods", "GET,POST,PUT,PATCH,DELETE,OPTIONS")
		if c.Method() == fiber.MethodOptions {
			return c.SendStatus(fiber.StatusNoContent)
		}
		return c.Next()
	})

	api := app.Group("/api")
	api.Get("/health", Health)
	dh := NewDocumentHandler(cfg, database, ragService)
	api.Post("/documents/upload", dh.Upload)
	api.Post("/documents/manual", dh.CreateManual)
	api.Get("/documents", dh.List)
	api.Get("/documents/:id", dh.Detail)
	api.Put("/documents/:id/content", dh.UpdateContent)
	api.Put("/documents/:id/metadata", dh.UpdateMetadata)
	api.Delete("/documents/:id", dh.Delete)
	api.Post("/documents/:id/ingest", dh.Ingest)

	ch := NewChatHandler(ragService, database)
	api.Post("/chat", ch.Chat)
	api.Get("/chat/stream", ch.Stream)
	api.Get("/conversations", ch.ListConversations)
	api.Get("/conversations/:id", ch.GetConversation)
	api.Delete("/conversations/:id", ch.DeleteConversation)

	if auditService != nil {
		ah := NewAuditHandler(auditService, cfg.UploadDir)
		api.Get("/audit/checklists", ah.ListChecklists)
		api.Post("/audit/jobs", ah.CreateJob)
		api.Get("/audit/jobs", ah.ListJobs)
		api.Get("/audit/jobs/:id", ah.GetJob)
		api.Get("/audit/jobs/:id/stream", ah.StreamJob)
		api.Delete("/audit/jobs/:id", ah.DeleteJob)
		api.Patch("/audit/findings/:id/review", ah.UpdateFindingReview)
		api.Get("/audit/jobs/:id/export", ah.ExportJob)
	}

	if len(graphService) > 0 && graphService[0] != nil {
		gh := NewGraphHandler(graphService[0])
		api.Get("/graph", gh.Get)
		api.Post("/graph/extract/:id", gh.Extract)
		api.Delete("/graph/documents/:id", gh.Reset)
	}
}
