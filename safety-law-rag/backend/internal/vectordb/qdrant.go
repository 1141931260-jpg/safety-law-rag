package vectordb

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

type Point struct {
	ID      string
	Vector  []float32
	Payload map[string]interface{}
}

type SearchResult struct {
	ChunkID    string  `json:"chunk_id"`
	DocumentID string  `json:"document_id"`
	Title      string  `json:"title"`
	Page       int     `json:"page"`
	ChunkIndex int     `json:"chunk_index"`
	Score      float64 `json:"score"`
}

type Qdrant struct {
	BaseURL    string
	Collection string
	Dimension  int
	Client     *http.Client
}

func NewQdrant(baseURL, collection string, dimension int) *Qdrant {
	return &Qdrant{
		BaseURL: strings.TrimRight(baseURL, "/"), Collection: collection, Dimension: dimension,
		Client: &http.Client{Timeout: 120 * time.Second},
	}
}

func (q *Qdrant) EnsureCollection(ctx context.Context) error {
	if ctx == nil {
		ctx = context.Background()
	}
	body, _ := json.Marshal(map[string]interface{}{
		"vectors": map[string]interface{}{"size": q.Dimension, "distance": "Cosine"},
	})
	req, _ := http.NewRequestWithContext(ctx, http.MethodPut, q.BaseURL+"/collections/"+q.Collection, bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	resp, err := q.Client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusConflict {
		return nil
	}
	if resp.StatusCode >= 300 {
		b, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("qdrant ensure collection failed: status=%d body=%s", resp.StatusCode, string(b))
	}
	return nil
}

func (q *Qdrant) Upsert(ctx context.Context, points []Point) error {
	if len(points) == 0 {
		return nil
	}
	items := make([]map[string]interface{}, 0, len(points))
	for _, p := range points {
		items = append(items, map[string]interface{}{"id": p.ID, "vector": p.Vector, "payload": p.Payload})
	}
	body, _ := json.Marshal(map[string]interface{}{"points": items})
	req, _ := http.NewRequestWithContext(ctx, http.MethodPut, q.BaseURL+"/collections/"+q.Collection+"/points?wait=true", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	resp, err := q.Client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		b, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("qdrant upsert failed: status=%d body=%s", resp.StatusCode, string(b))
	}
	return nil
}

func (q *Qdrant) DeleteByDocumentID(ctx context.Context, documentID string) error {
	body, _ := json.Marshal(map[string]interface{}{
		"filter": map[string]interface{}{
			"must": []map[string]interface{}{
				{
					"key": "document_id",
					"match": map[string]interface{}{
						"value": documentID,
					},
				},
			},
		},
	})
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, q.BaseURL+"/collections/"+q.Collection+"/points/delete?wait=true", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	resp, err := q.Client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		b, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("qdrant delete failed: status=%d body=%s", resp.StatusCode, string(b))
	}
	return nil
}

func (q *Qdrant) DeleteByPointIDs(ctx context.Context, pointIDs []string) error {
	if len(pointIDs) == 0 {
		return nil
	}
	body, _ := json.Marshal(map[string]interface{}{
		"points": pointIDs,
	})
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, q.BaseURL+"/collections/"+q.Collection+"/points/delete?wait=true", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	resp, err := q.Client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		b, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("qdrant delete by point ids failed: status=%d body=%s", resp.StatusCode, string(b))
	}
	return nil
}

func (q *Qdrant) SetPayloadByDocumentID(ctx context.Context, documentID string, payload map[string]interface{}) error {
	body, _ := json.Marshal(map[string]interface{}{
		"payload": payload,
		"filter": map[string]interface{}{
			"must": []map[string]interface{}{
				{
					"key": "document_id",
					"match": map[string]interface{}{
						"value": documentID,
					},
				},
			},
		},
	})
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, q.BaseURL+"/collections/"+q.Collection+"/points/payload?wait=true", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	resp, err := q.Client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		b, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("qdrant set payload failed: status=%d body=%s", resp.StatusCode, string(b))
	}
	return nil
}

func (q *Qdrant) Search(ctx context.Context, vector []float32, topK int) ([]SearchResult, error) {
	return q.SearchWithFilter(ctx, vector, topK, false)
}

func (q *Qdrant) SearchWithFilter(ctx context.Context, vector []float32, topK int, includeAbolished bool) ([]SearchResult, error) {
	reqPayload := map[string]interface{}{
		"vector":       vector,
		"limit":        topK,
		"with_payload": true,
	}
	if !includeAbolished {
		// must_not abolished stays compatible with legacy points that lack law_status.
		reqPayload["filter"] = map[string]interface{}{
			"must_not": []map[string]interface{}{
				{
					"key": "law_status",
					"match": map[string]interface{}{
						"value": "abolished",
					},
				},
			},
		}
	}
	body, _ := json.Marshal(reqPayload)
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, q.BaseURL+"/collections/"+q.Collection+"/points/search", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	resp, err := q.Client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		b, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("qdrant search failed: status=%d body=%s", resp.StatusCode, string(b))
	}
	var out struct {
		Result []struct {
			Score   float64                `json:"score"`
			Payload map[string]interface{} `json:"payload"`
		} `json:"result"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, err
	}
	var results []SearchResult
	for _, r := range out.Result {
		results = append(results, SearchResult{
			ChunkID: fmt.Sprint(r.Payload["chunk_id"]), DocumentID: fmt.Sprint(r.Payload["document_id"]),
			Title: fmt.Sprint(r.Payload["title"]), Page: toInt(r.Payload["page"]),
			ChunkIndex: toInt(r.Payload["chunk_index"]), Score: r.Score,
		})
	}
	return results, nil
}

func toInt(v interface{}) int {
	switch n := v.(type) {
	case float64:
		return int(n)
	case int:
		return n
	default:
		return 0
	}
}
