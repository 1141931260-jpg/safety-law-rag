package config

import (
	"os"
	"path/filepath"
	"strconv"

	"github.com/joho/godotenv"
)

type Config struct {
	AppPort            string
	SQLitePath         string
	UploadDir          string
	QdrantURL          string
	QdrantCollection   string
	LLMBaseURL         string
	LLMAPIKey          string
	LLMModel           string
	EmbeddingBaseURL   string
	EmbeddingAPIKey    string
	EmbeddingModel     string
	EmbeddingDimension int
	RagTopK            int
	ChunkSize          int
	ChunkOverlap       int
}

func Load() Config {
	_ = godotenv.Load(".env")
	cfg := Config{
		AppPort:            get("APP_PORT", "8080"),
		SQLitePath:         get("SQLITE_PATH", "./data/app.db"),
		UploadDir:          get("UPLOAD_DIR", "./storage/uploads"),
		QdrantURL:          get("QDRANT_URL", "http://localhost:6333"),
		QdrantCollection:   get("QDRANT_COLLECTION", "safety_law_chunks"),
		LLMBaseURL:         get("LLM_BASE_URL", ""),
		LLMAPIKey:          get("LLM_API_KEY", ""),
		LLMModel:           get("LLM_MODEL", ""),
		EmbeddingBaseURL:   get("EMBEDDING_BASE_URL", ""),
		EmbeddingAPIKey:    get("EMBEDDING_API_KEY", ""),
		EmbeddingModel:     get("EMBEDDING_MODEL", ""),
		EmbeddingDimension: getInt("EMBEDDING_DIMENSION", 1024),
		RagTopK:            getInt("RAG_TOP_K", 5),
		ChunkSize:          getInt("CHUNK_SIZE", 1000),
		ChunkOverlap:       getInt("CHUNK_OVERLAP", 150),
	}
	_ = os.MkdirAll(filepath.Dir(cfg.SQLitePath), 0755)
	_ = os.MkdirAll(cfg.UploadDir, 0755)
	return cfg
}

func get(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func getInt(key string, fallback int) int {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return fallback
	}
	return n
}
