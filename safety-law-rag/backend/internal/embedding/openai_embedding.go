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
		APIKey: apiKey,
		Model: model,
		Client: &http.Client{Timeout: 120 * time.Second},
	}
}

func (c *OpenAIEmbedding) Embed(ctx context.Context, text string) ([]float32, error) {
	if c.BaseURL == "" || c.Model == "" {
		return nil, errors.New("Embedding 服务未配置，请在 backend/.env 中填写 EMBEDDING_BASE_URL 和 EMBEDDING_MODEL")
	}
	body, _ := json.Marshal(map[string]interface{}{"model": c.Model, "input": text})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.BaseURL+"/v1/embeddings", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	if c.APIKey != "" {
		req.Header.Set("Authorization", "Bearer "+c.APIKey)
	}
	resp, err := c.Client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	var out struct {
		Data []struct {
			Embedding []float32 `json:"embedding"`
		} `json:"data"`
		Error any `json:"error"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, err
	}
	if resp.StatusCode >= 300 {
		return nil, fmt.Errorf("embedding api error: status=%d error=%v", resp.StatusCode, out.Error)
	}
	if len(out.Data) == 0 {
		return nil, errors.New("embedding api returned empty data")
	}
	return out.Data[0].Embedding, nil
}
