package translator

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"pscp/internal/chunker"
)

func TestParseAndValidate(t *testing.T) {
	items := []chunker.Item{{ID: "block-0001", Text: "SCP-173 is at Site-19."}}
	raw := []byte("```json\n{\"translations\":[{\"id\":\"block-0001\",\"text\":\"SCP-173, Site-19 tesisindedir.\"}]}\n```")
	got, err := ParseAndValidate(raw, items)
	if err != nil {
		t.Fatal(err)
	}
	if got["block-0001"] == "" {
		t.Fatal("translation missing")
	}
}

func TestRequestUsesConfiguredModel(t *testing.T) {
	client := &OpenRouter{
		Model:          "deepseek/deepseek-v4-flash",
		TargetLanguage: "Turkish",
	}
	raw, err := client.requestBody(oneChunk())
	if err != nil {
		t.Fatal(err)
	}
	var request chatRequest
	if err := json.Unmarshal(raw, &request); err != nil {
		t.Fatal(err)
	}
	if request.Model != "deepseek/deepseek-v4-flash" {
		t.Fatalf("model = %q", request.Model)
	}
}

func TestResponseIDValidation(t *testing.T) {
	items := []chunker.Item{{ID: "a", Text: "hello"}, {ID: "b", Text: "world"}}
	cases := map[string]string{
		"missing":   `{"translations":[{"id":"a","text":"merhaba"}]}`,
		"extra":     `{"translations":[{"id":"a","text":"merhaba"},{"id":"b","text":"dünya"},{"id":"c","text":"x"}]}`,
		"duplicate": `{"translations":[{"id":"a","text":"merhaba"},{"id":"a","text":"yeniden"},{"id":"b","text":"dünya"}]}`,
	}
	for name, raw := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := ParseAndValidate([]byte(raw), items); err == nil {
				t.Fatal("invalid response accepted")
			}
		})
	}
}

func TestProtectedSCPNumber(t *testing.T) {
	items := []chunker.Item{{ID: "a", Text: "SCP-173 at Site-19 [REDACTED]"}}
	raw := []byte(`{"translations":[{"id":"a","text":"SCP-174 Tesis-19 [SANSÜRLENDİ]"}]}`)
	if _, err := ParseAndValidate(raw, items); err == nil {
		t.Fatal("changed protected token accepted")
	}
}

func TestOpenRouterRetriesAndHeaders(t *testing.T) {
	var calls atomic.Int32
	var slept time.Duration
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer secret" {
			t.Error("authorization header missing")
		}
		n := calls.Add(1)
		if n == 1 {
			w.Header().Set("Retry-After", "2")
			http.Error(w, `{"error":{"message":"slow down"}}`, http.StatusTooManyRequests)
			return
		}
		writeChatResponse(t, w, `{"translations":[{"id":"a","text":"Merhaba"}]}`)
	}))
	defer server.Close()
	client := &OpenRouter{
		Endpoint: server.URL, APIKey: "secret", Model: "test", TargetLanguage: "Turkish",
		MaxRetries: 2, Client: server.Client(),
		Sleep: func(_ context.Context, d time.Duration) error {
			slept = d
			return nil
		},
	}
	result, err := client.Translate(context.Background(), chunker.Chunk{Number: 1, Items: []chunker.Item{{ID: "a", Text: "Hello"}}})
	if err != nil {
		t.Fatal(err)
	}
	if result.Translations["a"] != "Merhaba" || calls.Load() != 2 {
		t.Fatalf("unexpected result/calls: %#v %d", result, calls.Load())
	}
	if slept < 2*time.Second {
		t.Fatalf("Retry-After ignored: %v", slept)
	}
}

func TestOpenRouter500ThenSuccess(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) == 1 {
			http.Error(w, "temporary", http.StatusInternalServerError)
			return
		}
		writeChatResponse(t, w, `{"translations":[{"id":"a","text":"Tamam"}]}`)
	}))
	defer server.Close()
	client := testClient(server)
	if _, err := client.Translate(context.Background(), oneChunk()); err != nil {
		t.Fatal(err)
	}
	if calls.Load() != 2 {
		t.Fatalf("got %d calls", calls.Load())
	}
}

func TestOpenRouterInvalidJSONAndMissingTranslation(t *testing.T) {
	for name, content := range map[string]string{
		"invalid": `{`,
		"missing": `{"translations":[]}`,
	} {
		t.Run(name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				writeChatResponse(t, w, content)
			}))
			defer server.Close()
			client := testClient(server)
			client.MaxRetries = 0
			if _, err := client.Translate(context.Background(), oneChunk()); err == nil {
				t.Fatal("invalid response accepted")
			}
		})
	}
}

func TestOpenRouterPermanent401DoesNotRetry(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		http.Error(w, `{"error":{"message":"invalid key"}}`, http.StatusUnauthorized)
	}))
	defer server.Close()
	client := testClient(server)
	if _, err := client.Translate(context.Background(), oneChunk()); err == nil {
		t.Fatal("401 accepted")
	}
	if calls.Load() != 1 {
		t.Fatalf("401 retried %d times", calls.Load())
	}
}

func TestOpenRouterContextCancellation(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(100 * time.Millisecond)
		writeChatResponse(t, w, `{"translations":[{"id":"a","text":"Geç"}]}`)
	}))
	defer server.Close()
	client := testClient(server)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if _, err := client.Translate(ctx, oneChunk()); err == nil {
		t.Fatal("cancelled request succeeded")
	}
}

func testClient(server *httptest.Server) *OpenRouter {
	return &OpenRouter{
		Endpoint: server.URL, APIKey: "secret", Model: "test", TargetLanguage: "Turkish",
		MaxRetries: 1, Client: server.Client(),
		Sleep: func(context.Context, time.Duration) error { return nil },
	}
}

func oneChunk() chunker.Chunk {
	return chunker.Chunk{Number: 1, Items: []chunker.Item{{ID: "a", Text: "Hello"}}}
}

func writeChatResponse(t *testing.T, w http.ResponseWriter, content string) {
	t.Helper()
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(map[string]any{
		"choices": []any{map[string]any{"message": map[string]string{"role": "assistant", "content": content}}},
	}); err != nil {
		t.Error(err)
	}
}
