package rerank

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

type Result struct {
	Index int     `json:"index"`
	Score float64 `json:"relevance_score"`
}

type Client interface {
	Enabled() bool
	ModelName() string
	Rerank(ctx context.Context, query string, documents []string, topN int) ([]Result, error)
}

type HTTPClient struct {
	BaseURL string
	APIKey  string
	Model   string
	Client  *http.Client
}

func NewHTTPClient(baseURL, apiKey, model string) *HTTPClient {
	return &HTTPClient{
		BaseURL: strings.TrimRight(strings.TrimSpace(baseURL), "/"),
		APIKey:  strings.TrimSpace(apiKey),
		Model:   strings.TrimSpace(model),
		Client:  &http.Client{Timeout: 60 * time.Second},
	}
}

func (c *HTTPClient) Enabled() bool {
	return c != nil && c.BaseURL != "" && c.Model != ""
}

func (c *HTTPClient) ModelName() string {
	if c == nil {
		return ""
	}
	return c.Model
}

func (c *HTTPClient) Rerank(ctx context.Context, query string, documents []string, topN int) ([]Result, error) {
	if !c.Enabled() || len(documents) == 0 {
		return nil, nil
	}
	if topN <= 0 || topN > len(documents) {
		topN = len(documents)
	}

	endpoint := c.BaseURL
	if !strings.HasSuffix(endpoint, "/rerank") {
		if strings.HasSuffix(endpoint, "/v1") {
			endpoint += "/rerank"
		} else {
			endpoint += "/v1/rerank"
		}
	}

	body, err := json.Marshal(map[string]any{
		"model":            c.Model,
		"query":            query,
		"documents":        documents,
		"top_n":            topN,
		"return_documents": false,
	})
	if err != nil {
		return nil, err
	}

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
		return nil, err
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 300 {
		return nil, fmt.Errorf("rerank api error: status=%d body=%s", resp.StatusCode, strings.TrimSpace(string(respBody)))
	}

	var out struct {
		Results []struct {
			Index          int     `json:"index"`
			RelevanceScore float64 `json:"relevance_score"`
			Score          float64 `json:"score"`
		} `json:"results"`
	}
	if err := json.Unmarshal(respBody, &out); err != nil {
		return nil, err
	}

	results := make([]Result, 0, len(out.Results))
	for _, item := range out.Results {
		if item.Index < 0 || item.Index >= len(documents) {
			continue
		}
		score := item.RelevanceScore
		if score == 0 && item.Score != 0 {
			score = item.Score
		}
		results = append(results, Result{Index: item.Index, Score: score})
	}
	return results, nil
}
