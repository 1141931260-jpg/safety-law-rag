package config

import (
	"bytes"
	"os"
	"path/filepath"
	"strconv"

	"github.com/joho/godotenv"
)

type Config struct {
	AppHost            string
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
	RerankBaseURL      string
	RerankAPIKey       string
	RerankModel        string
	RagTopK            int
	RagCandidateK      int
	RagMinRerankScore  float64
	RagMinVectorScore  float64
	RagMinBM25Score    float64
	ChunkSize          int
	ChunkOverlap       int
}

func Load() Config {
	envFile := get("ENV_FILE", ".env")
	loadEnvFile(envFile)
	cfg := Config{
		AppHost:            get("APP_HOST", ""),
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
		RerankBaseURL:      get("RERANK_BASE_URL", ""),
		RerankAPIKey:       get("RERANK_API_KEY", ""),
		RerankModel:        get("RERANK_MODEL", ""),
		RagTopK:            getInt("RAG_TOP_K", 5),
		RagCandidateK:      getInt("RAG_CANDIDATE_K", 20),
		RagMinRerankScore:  getFloat("RAG_MIN_RERANK_SCORE", 0.30),
		RagMinVectorScore:  getFloat("RAG_MIN_VECTOR_SCORE", 0.42),
		RagMinBM25Score:    getFloat("RAG_MIN_BM25_SCORE", 12.0),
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

func getFloat(key string, fallback float64) float64 {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}
	f, err := strconv.ParseFloat(v, 64)
	if err != nil {
		return fallback
	}
	return f
}

// loadEnvFile parses a .env file while stripping any leading UTF-8 BOM (common when
// edited via Windows PowerShell/Notepad) and preserving already-set process env vars.
func loadEnvFile(path string) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return
	}
	raw = bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF})
	envMap, err := godotenv.Parse(bytes.NewReader(raw))
	if err != nil {
		return
	}
	for k, v := range envMap {
		if _, exists := os.LookupEnv(k); !exists {
			_ = os.Setenv(k, v)
		}
	}
}
