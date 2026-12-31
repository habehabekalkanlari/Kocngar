package llm

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func transportConfig(provider, base string) Config {
	return Config{Provider: provider, BaseURL: base, Model: "test-model", MaxTokensPerCall: 80, TimeoutSeconds: 3}
}

func TestTransportProviders(t *testing.T) {
	for _, provider := range []string{"openai", "anthropic", "local", "compatible", "ollama", "openai-compatible"} {
		t.Run(provider, func(t *testing.T) {
			key := "test-key"
			if provider == "ollama" || provider == "local" {
				key = ""
			}
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var payload struct {
					Model     string
					MaxTokens int `json:"max_tokens"`
					Messages  []struct{ Role, Content string }
				}
				if r.Method != "POST" || r.Header.Get("Content-Type") != "application/json" ||
					json.NewDecoder(r.Body).Decode(&payload) != nil || payload.Model != "test-model" ||
					payload.MaxTokens != 80 || len(payload.Messages) != 1 ||
					payload.Messages[0].Role != "user" || payload.Messages[0].Content != "hello" {
					t.Error("incorrect request")
				}
				if provider == "anthropic" {
					if r.URL.Path != "/v1/messages" || r.Header.Get("x-api-key") != key ||
						r.Header.Get("anthropic-version") != "2023-06-01" || r.Header.Get("Authorization") != "" {
						t.Error("incorrect Anthropic endpoint or headers")
					}
					io.WriteString(w, `{"content":[{"type":"text","text":"a"},{"type":"thinking","text":"skip"},{"type":"text","text":"b"}],"usage":{"input_tokens":11,"output_tokens":7}}`)
					return
				}
				auth := ""
				if key != "" {
					auth = "Bearer " + key
				}
				if r.URL.Path != "/v1/chat/completions" || r.Header.Get("Authorization") != auth {
					t.Error("incorrect chat endpoint or headers")
				}
				io.WriteString(w, `{"choices":[{"message":{"content":"ab"}}],"usage":{"prompt_tokens":11,"completion_tokens":7}}`)
			}))
			defer server.Close()
			base := server.URL
			if provider == "ollama" || provider == "compatible" {
				base += "/v1/"
			}
			client, err := newTransport(transportConfig(provider, base), key)
			if err != nil {
				t.Fatal(err)
			}
			text, usage, err := client.call(t.Context(), "hello")
			if err != nil || text != "ab" || usage != (Usage{Input: 11, Output: 7}) {
				t.Fatalf("got %q, %+v, %v", text, usage, err)
			}
		})
	}
}

func TestTransportEndpoints(t *testing.T) {
	for _, tc := range []struct{ provider, base, want string }{
		{"openai", "", "https://api.openai.com/v1/chat/completions"},
		{"anthropic", "", "https://api.anthropic.com/v1/messages"},
		{"ollama", "", "http://127.0.0.1:11434/v1/chat/completions"},
		{"compatible", "http://[::1]:8080/v1", "http://[::1]:8080/v1/chat/completions"},
		{"compatible", "https://example.org/api/v1", "https://example.org/api/v1/chat/completions"},
		{"unknown", "https://example.org", ""},
		{"compatible", "", ""},
		{"local", "http://192.168.0.1", ""},
		{"local", "http://localhost.example.org", ""},
		{"local", "http://localhost@example.org", ""},
		{"local", "file:///example", ""},
		{"openai", "https://example.org?key=secret", ""},
	} {
		client, err := newTransport(transportConfig(tc.provider, tc.base), "secret")
		if tc.want == "" {
			if err == nil || strings.Contains(err.Error(), "secret") {
				t.Errorf("expected generic failure for %s", tc.provider)
			}
		} else if err != nil || client.endpoint != tc.want || client.client.Transport.(*http.Transport).Proxy != nil {
			t.Errorf("incorrect endpoint or proxy for %s", tc.provider)
		}
	}
}

func TestTransportRejectsResponses(t *testing.T) {
	for _, tc := range []struct {
		status int
		body   string
	}{
		{307, "private"},
		{429, "private"},
		{500, "private"},
		{200, "private"},
		{200, `{"choices":[]}`},
		{200, `{"choices":[{"message":{"content":"private"}}]}` + strings.Repeat(" ", maxResponseBytes)},
	} {
		var calls atomic.Int32
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if calls.Add(1) == 1 {
				w.Header().Set("Location", "/redirect")
			}
			w.WriteHeader(tc.status)
			io.WriteString(w, tc.body)
		}))
		client, err := newTransport(transportConfig("openai", server.URL), "secret")
		if err != nil {
			t.Fatal(err)
		}
		text, _, err := client.call(t.Context(), "hello")
		server.Close()
		if calls.Load() != 1 || text != "" || err == nil || strings.Contains(err.Error(), "private") || strings.Contains(err.Error(), "secret") {
			t.Errorf("unsafe response handling for status %d", tc.status)
		}
	}
}

func TestTransportCancellation(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	}))
	defer server.Close()
	client, err := newTransport(transportConfig("local", server.URL), "")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, _, err := client.call(ctx, "hello"); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancellation: %v", err)
	}
	if client.client.Timeout != 3*time.Second {
		t.Fatal("incorrect timeout")
	}
	client.client.Timeout = 100 * time.Millisecond
	if _, _, err := client.call(t.Context(), "hello"); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("timeout: %v", err)
	}
}
