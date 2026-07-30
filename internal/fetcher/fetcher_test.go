package fetcher

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"pscp/internal/scp"
)

func TestFetchStatusAndCancellation(t *testing.T) {
	t.Run("status", func(t *testing.T) {
		server := httptest.NewServer(http.NotFoundHandler())
		defer server.Close()
		u, _ := url.Parse(server.URL)
		f := &Fetcher{Client: server.Client()}
		_, _, err := f.Fetch(context.Background(), scp.Source{Slug: "scp-173", URL: u})
		if err == nil {
			t.Fatal("404 accepted")
		}
	})
	t.Run("cancel", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			time.Sleep(100 * time.Millisecond)
			w.WriteHeader(http.StatusOK)
		}))
		defer server.Close()
		u, _ := url.Parse(server.URL)
		f := &Fetcher{Client: server.Client()}
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
		defer cancel()
		if _, _, err := f.Fetch(ctx, scp.Source{Slug: "scp-173", URL: u}); err == nil {
			t.Fatal("cancelled fetch succeeded")
		}
	})
}
