package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"github.com/saenel/ArtexFight/internal/outbound"
	"io"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"time"
)

const maxResponseBytes = 2 << 20

var (
	errConfig   = errors.New("invalid LLM transport configuration")
	errRequest  = errors.New("LLM request failed")
	errResponse = errors.New("invalid LLM response")
	errRejected = errors.New("provider rejected request")
)

type transport struct {
	client               *http.Client
	endpoint, model, key string
	maxTokens            int
	anthropic            bool
}

func newTransport(cfg Config, key string) (*transport, error) {
	provider := strings.ToLower(strings.TrimSpace(cfg.Provider))
	base := strings.TrimSpace(cfg.BaseURL)
	suffix := "/chat/completions"
	switch provider {
	case "openai":
		if base == "" {
			base = "https://api.openai.com"
		}
	case "anthropic":
		suffix = "/messages"
		if base == "" {
			base = "https://api.anthropic.com"
		}
	case "local", "ollama":
		if base == "" {
			base = "http://127.0.0.1:11434"
		}
	case "compatible", "openai-compatible":
		// Compatible services must specify their own endpoint.
	default:
		return nil, errConfig
	}
	u, err := url.Parse(base)
	if err != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
		return nil, errConfig
	}
	ip, _ := netip.ParseAddr(u.Hostname())
	loopback := ip.IsLoopback() || strings.EqualFold(u.Hostname(), "localhost")
	if u.Scheme != "https" && !(u.Scheme == "http" && loopback) {
		return nil, errConfig
	}
	path := strings.TrimRight(u.Path, "/")
	if path == "" {
		path = "/v1"
	}
	if !strings.HasSuffix(path, suffix) {
		path += suffix
	}
	u.Path, u.RawPath = path, ""
	timeout := time.Duration(cfg.TimeoutSeconds) * time.Second
	if timeout <= 0 || strings.TrimSpace(cfg.Model) == "" || cfg.MaxTokensPerCall <= 0 {
		return nil, errConfig
	}
	tr := outbound.Transport(provider != "local" && provider != "ollama")
	tr.MaxResponseHeaderBytes = 64 << 10
	tr.IdleConnTimeout = 30 * time.Second
	return &transport{
		client: &http.Client{
			Transport:     tr,
			Timeout:       timeout,
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
		endpoint: u.String(), model: cfg.Model, key: key,
		maxTokens: cfg.MaxTokensPerCall, anthropic: provider == "anthropic",
	}, nil
}

func (t *transport) call(ctx context.Context, prompt string) (string, Usage, error) {
	body, err := json.Marshal(map[string]any{
		"model": t.model, "max_tokens": t.maxTokens,
		"messages": []map[string]string{{"role": "user", "content": prompt}},
	})
	if err != nil {
		return "", Usage{}, errRequest
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, t.endpoint, bytes.NewReader(body))
	if err != nil {
		return "", Usage{}, errRequest
	}
	req.Header.Set("Content-Type", "application/json")
	if t.anthropic {
		req.Header.Set("anthropic-version", "2023-06-01")
		req.Header.Set("x-api-key", t.key)
	} else if t.key != "" {
		req.Header.Set("Authorization", "Bearer "+t.key)
	}
	resp, err := t.client.Do(req)
	if err != nil {
		return "", Usage{}, requestError(ctx, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		if resp.StatusCode == 401 || resp.StatusCode == 403 {
			return "", Usage{}, errRejected
		}
		return "", Usage{}, errRequest
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes+1))
	if err != nil {
		return "", Usage{}, requestError(ctx, err)
	}
	var result struct {
		Choices []struct {
			Message struct{ Content string }
		}
		Content []struct{ Type, Text string }
		Usage   struct {
			Prompt     int64 `json:"prompt_tokens"`
			Completion int64 `json:"completion_tokens"`
			Input      int64 `json:"input_tokens"`
			Output     int64 `json:"output_tokens"`
		}
	}
	if len(data) > maxResponseBytes || json.Unmarshal(data, &result) != nil {
		return "", Usage{}, errResponse
	}
	usage := Usage{Input: result.Usage.Prompt, Output: result.Usage.Completion}
	var text strings.Builder
	if t.anthropic {
		usage = Usage{Input: result.Usage.Input, Output: result.Usage.Output}
		for _, block := range result.Content {
			if block.Type == "text" {
				text.WriteString(block.Text)
			}
		}
	} else if len(result.Choices) > 0 {
		text.WriteString(result.Choices[0].Message.Content)
	}
	if usage.Input < 0 || usage.Output < 0 {
		return "", Usage{}, errResponse
	}
	if strings.TrimSpace(text.String()) == "" {
		return "", usage, errResponse
	}
	return text.String(), usage, nil
}

func requestError(ctx context.Context, err error) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return context.DeadlineExceeded
	}
	return errRequest
}
