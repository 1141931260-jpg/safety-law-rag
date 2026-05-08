package main

import (
	"log"

	"github.com/gofiber/fiber/v2"

	"safety-law-rag/backend/internal/api"
	"safety-law-rag/backend/internal/config"
	"safety-law-rag/backend/internal/db"
	"safety-law-rag/backend/internal/embedding"
	"safety-law-rag/backend/internal/llm"
	"safety-law-rag/backend/internal/rag"
	"safety-law-rag/backend/internal/vectordb"
)

func main() {
	cfg := config.Load()

	database, err := db.Open(cfg.SQLitePath)
	if err != nil {
		log.Fatal(err)
	}
	defer database.Close()

	if err := db.Migrate(database); err != nil {
		log.Fatal(err)
	}

	vectorDB := vectordb.NewQdrant(cfg.QdrantURL, cfg.QdrantCollection, cfg.EmbeddingDimension)
	if err := vectorDB.EnsureCollection(nil); err != nil {
		log.Printf("qdrant collection warning: %v", err)
	}

	embedder := embedding.NewOpenAIEmbedding(cfg.EmbeddingBaseURL, cfg.EmbeddingAPIKey, cfg.EmbeddingModel)
	llmClient := llm.NewOpenAICompatible(cfg.LLMBaseURL, cfg.LLMAPIKey, cfg.LLMModel)
	ragService := rag.NewService(database, cfg, embedder, llmClient, vectorDB)

	app := fiber.New(fiber.Config{BodyLimit: 50 * 1024 * 1024})
	api.RegisterRoutes(app, cfg, database, ragService)

	log.Printf("server listening on :%s", cfg.AppPort)
	log.Fatal(app.Listen(":" + cfg.AppPort))
}
