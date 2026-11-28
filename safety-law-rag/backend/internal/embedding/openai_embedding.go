package embedding

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
)

type OpenAIEmbedding struct {
	BaseURL string
	APIKey  string
	Model   string
	Client  *http.Client
}

func NewOpenAIEmbedding(baseURL, apiKey, model string) *OpenAIEmbedding {
	return &OpenAIEmbedding{
		BaseURL: strings.TrimRight(baseURL, "/"),
		APIKey:  apiKey,
		Model:   model,
		Client:  &http.Client{Timeout: 120 * time.Second},
	}
}

func (c *OpenAIEmbedding) Embed(ctx context.Context, text string) ([]float32, error) {
	if c.BaseURL == "" || c.Model == "" {
		return nil, errors.New("Embedding 服务未配置，请在 backend/.env 中填写 EMBEDDING_BASE_URL 和 EMBEDDING_MODEL")
	}
	body, _ := json.Marshal(map[string]interface{}{"model": c.Model, "input": text})
	var lastErr error
	endpoint := c.BaseURL
	if strings.HasSuffix(endpoint, "/v1") {
		endpoint += "/embeddings"
	} else {
		endpoint += "/v1/embeddings"
	}
	for attempt := 1; attempt <= 3; attempt++ {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
		if err != nil {
			return nil, err
		}
		req.Header.Set("Content-Type", "application/json")
		if c.APIKey != "" {
			req.Header.Set("Authorization", "Bearer "+c.APIKey)
		}
		resp, err := c.Client.Do(req)
		if err != nil {
			lastErr = err
			if attempt < 3 && isRetryable(err) {
				time.Sleep(time.Duration(attempt) * 500 * time.Millisecond)
				continue
			}
			return nil, err
		}

		var out struct {
			Data []struct {
				Embedding []float32 `json:"embedding"`
			} `json:"data"`
			Error any `json:"error"`
		}
		decodeErr := json.NewDecoder(resp.Body).Decode(&out)
		resp.Body.Close()
		if decodeErr != nil {
			lastErr = decodeErr
			if attempt < 3 && isRetryable(decodeErr) {
				time.Sleep(time.Duration(attempt) * 500 * time.Millisecond)
				continue
			}
			return nil, decodeErr
		}
		if resp.StatusCode >= 300 {
			return nil, fmt.Errorf("embedding api error: status=%d error=%v", resp.StatusCode, out.Error)
		}
		if len(out.Data) == 0 {
			return nil, errors.New("embedding api returned empty data")
		}
		return out.Data[0].Embedding, nil
	}
	return nil, lastErr
}

func isRetryable(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "eof") ||
		strings.Contains(msg, "connection reset") ||
		strings.Contains(msg, "connection refused") ||
		strings.Contains(msg, "timeout")
}
