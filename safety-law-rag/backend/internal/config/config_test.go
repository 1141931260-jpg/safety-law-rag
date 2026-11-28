package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadStripsUTF8BOMAndRespectsExistingEnv(t *testing.T) {
	tmp := t.TempDir()
	envPath := filepath.Join(tmp, ".env")
	// Prefix with UTF-8 BOM (\xef\xbb\xbf) like Windows PowerShell Set-Content -Encoding UTF8.
	content := append([]byte{0xEF, 0xBB, 0xBF}, []byte(
		"APP_PORT=19090\r\n"+
			"LLM_MODEL=qwen-plus\r\n"+
			"EMBEDDING_MODEL=bge-m3\r\n"+
			"RAG_MIN_VECTOR_SCORE=0.58\r\n",
	)...)
	if err := os.WriteFile(envPath, content, 0644); err != nil {
		t.Fatalf("WriteFile error = %v", err)
	}

	t.Setenv("ENV_FILE", envPath)
	t.Setenv("APP_PORT", "19999")
	t.Setenv("SQLITE_PATH", filepath.Join(tmp, "test.db"))
	t.Setenv("UPLOAD_DIR", filepath.Join(tmp, "uploads"))
	// Ensure target keys are unset before Load() so they come from the BOM-prefixed .env file.
	for _, k := range []string{"LLM_MODEL", "EMBEDDING_MODEL", "RAG_MIN_VECTOR_SCORE"} {
		orig, had := os.LookupEnv(k)
		_ = os.Unsetenv(k)
		t.Cleanup(func() {
			if had {
				_ = os.Setenv(k, orig)
			} else {
				_ = os.Unsetenv(k)
			}
		})
	}

	cfg := Load()
	if cfg.AppPort != "19999" {
		t.Fatalf("AppPort = %q, want process env override 19999", cfg.AppPort)
	}
	if cfg.LLMModel != "qwen-plus" {
		t.Fatalf("LLMModel = %q, want qwen-plus", cfg.LLMModel)
	}
	if cfg.EmbeddingModel != "bge-m3" {
		t.Fatalf("EmbeddingModel = %q, want bge-m3", cfg.EmbeddingModel)
	}
	if cfg.RagMinVectorScore != 0.58 {
		t.Fatalf("RagMinVectorScore = %v, want 0.58", cfg.RagMinVectorScore)
	}
}
