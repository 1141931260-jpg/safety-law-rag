package llm

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

type OpenAICompatible struct {
	BaseURL string
	APIKey  string
	Model   string
	Client  *http.Client
}

func NewOpenAICompatible(baseURL, apiKey, model string) *OpenAICompatible {
	return &OpenAICompatible{
		BaseURL: strings.TrimRight(baseURL, "/"),
		APIKey:  apiKey,
		Model:   model,
		Client:  &http.Client{Timeout: 180 * time.Second},
	}
}

func (c *OpenAICompatible) Chat(ctx context.Context, messages []Message) (string, error) {
	if c.BaseURL == "" || c.Model == "" {
		return "", errors.New("大模型服务未配置，请在 backend/.env 中填写 LLM_BASE_URL 和 LLM_MODEL")
	}
	body, _ := json.Marshal(map[string]interface{}{
		"model": c.Model, "messages": messages, "temperature": 0.2, "stream": false,
	})
	req, err := c.request(ctx, body)
	if err != nil {
		return "", err
	}
	resp, err := c.Client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}
	if resp.StatusCode >= 300 {
		return "", formatAPIError("llm api error", resp.StatusCode, b)
	}
	var out struct {
		Choices []struct {
			Message Message `json:"message"`
		} `json:"choices"`
		Error any `json:"error"`
	}
	if err := json.Unmarshal(b, &out); err != nil {
		return "", err
	}
	if len(out.Choices) == 0 {
		return "", errors.New("llm api returned empty choices")
	}
	return out.Choices[0].Message.Content, nil
}

func (c *OpenAICompatible) ChatStream(ctx context.Context, messages []Message, onToken func(token string) error) error {
	if c.BaseURL == "" || c.Model == "" {
		return errors.New("大模型服务未配置，请在 backend/.env 中填写 LLM_BASE_URL 和 LLM_MODEL")
	}
	body, _ := json.Marshal(map[string]interface{}{
		"model": c.Model, "messages": messages, "temperature": 0.2, "stream": true,
	})
	req, err := c.request(ctx, body)
	if err != nil {
		return err
	}
	resp, err := c.Client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		b, _ := io.ReadAll(resp.Body)
		return formatAPIError("llm stream api error", resp.StatusCode, b)
	}
	scanner := bufio.NewScanner(resp.Body)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || !strings.HasPrefix(line, "data:") {
			continue
		}
		data := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if data == "[DONE]" {
			return nil
		}
		var event struct {
			Choices []struct {
				Delta struct {
					Content string `json:"content"`
				} `json:"delta"`
			} `json:"choices"`
		}
		if err := json.Unmarshal([]byte(data), &event); err != nil {
			continue
		}
		if len(event.Choices) > 0 && event.Choices[0].Delta.Content != "" {
			if err := onToken(event.Choices[0].Delta.Content); err != nil {
				return err
			}
		}
	}
	return scanner.Err()
}

func formatAPIError(prefix string, status int, body []byte) error {
	var out struct {
		Error struct {
			Code    string `json:"code"`
			Message string `json:"message"`
			Type    string `json:"type"`
		} `json:"error"`
	}
	if err := json.Unmarshal(body, &out); err == nil {
		msg := strings.TrimSpace(out.Error.Message)
		typ := strings.TrimSpace(out.Error.Type)
		if status == http.StatusPaymentRequired || strings.Contains(strings.ToLower(typ), "insufficient_balance") {
			return errors.New("大模型账号余额不足，请充值或更换 LLM_API_KEY")
		}
		if msg != "" {
			return fmt.Errorf("%s: status=%d message=%s", prefix, status, msg)
		}
	}
	text := strings.TrimSpace(string(body))
	if text == "" {
		return fmt.Errorf("%s: status=%d", prefix, status)
	}
	return fmt.Errorf("%s: status=%d body=%s", prefix, status, text)
}

func (c *OpenAICompatible) request(ctx context.Context, body []byte) (*http.Request, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.BaseURL+"/v1/chat/completions", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	if c.APIKey != "" {
		req.Header.Set("Authorization", "Bearer "+c.APIKey)
	}
	return req, nil
}
