package pipeline

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"pscp/internal/chunker"
	"pscp/internal/config"
	"pscp/internal/scp"
	"pscp/internal/translator"
)

type httpFixtureFetcher struct {
	url    string
	client *http.Client
}

func (f httpFixtureFetcher) Fetch(ctx context.Context, _ scp.Source) ([]byte, time.Time, error) {
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, f.url, nil)
	resp, err := f.client.Do(req)
	if err != nil {
		return nil, time.Time{}, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	return body, time.Date(2026, 7, 27, 21, 0, 0, 0, time.FixedZone("TRT", 3*3600)), err
}

type fakeTranslator struct {
	mu       sync.Mutex
	calls    int
	failCall int
}

func (f *fakeTranslator) Translate(_ context.Context, chunk chunker.Chunk) (translator.Result, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	if f.failCall > 0 && f.calls == f.failCall {
		return translator.Result{}, fmt.Errorf("injected failure")
	}
	out := map[string]string{}
	for _, item := range chunk.Items {
		out[item.ID] = "[TR] " + item.Text
	}
	return translator.Result{Translations: out}, nil
}

func TestEndToEndWithLocalHTTPAndFakeTranslator(t *testing.T) {
	html := fixtureHTML("Special Containment Procedures", "SCP-173 is securely contained.")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		fmt.Fprint(w, html)
	}))
	defer server.Close()
	cfg := testConfig(t)
	fake := &fakeTranslator{}
	p := Pipeline{Config: cfg, Fetcher: httpFixtureFetcher{server.URL, server.Client()}, Translator: fake}
	source, _ := scp.Parse("173")
	outcome, err := p.Run(context.Background(), source, Options{})
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(outcome.OutputPath)
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	for _, want := range []string{"source_hash: \"sha256:", "[TR] Special Containment Procedures", "SCP-173"} {
		if !strings.Contains(text, want) {
			t.Fatalf("output missing %q:\n%s", want, text)
		}
	}
	if fake.calls == 0 {
		t.Fatal("fake translator was not called")
	}
	second, err := p.Run(context.Background(), source, Options{})
	if err != nil || !second.UpToDate {
		t.Fatalf("completed cache not recognized: %#v %v", second, err)
	}
}

func TestResumeAndSourceHashInvalidation(t *testing.T) {
	body := strings.Repeat("A long artificial sentence. ", 25)
	current := fixtureHTML("Heading", body+"<br>"+body)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, current)
	}))
	defer server.Close()
	cfg := testConfig(t)
	cfg.ChunkMaxChars = 256
	source, _ := scp.Parse("173")
	first := &fakeTranslator{failCall: 2}
	p := Pipeline{Config: cfg, Fetcher: httpFixtureFetcher{server.URL, server.Client()}, Translator: first}
	if _, err := p.Run(context.Background(), source, Options{}); err == nil {
		t.Fatal("injected failure did not stop pipeline")
	}
	resume := &fakeTranslator{}
	p.Translator = resume
	outcome, err := p.Run(context.Background(), source, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if !outcome.Resumed {
		t.Fatal("pipeline did not report resume")
	}
	if resume.calls == 0 {
		t.Fatal("remaining chunks were not translated")
	}

	current = fixtureHTML("Changed Heading", body)
	changed := &fakeTranslator{}
	p.Translator = changed
	outcome, err = p.Run(context.Background(), source, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if outcome.UpToDate || outcome.Resumed || changed.calls == 0 {
		t.Fatalf("source hash change did not invalidate cache: %#v calls=%d", outcome, changed.calls)
	}
}

func testConfig(t *testing.T) config.Config {
	t.Helper()
	root := t.TempDir()
	cfg := config.Default()
	cfg.OutputDir = root + "/translations"
	cfg.CacheDir = root + "/cache"
	cfg.Model = "fake/model"
	cfg.ChunkMaxChars = 512
	return cfg
}

func fixtureHTML(title, body string) string {
	return `<!doctype html><html><body><h1 id="page-title">SCP-173</h1><div id="page-content"><h2>` +
		title + `</h2><p>` + body + `</p></div></body></html>`
}
