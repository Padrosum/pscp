package translator

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"pscp/internal/chunker"
)

const maxAPIResponse = 4 << 20

const systemPrompt = `You are a professional English-to-Turkish translator specializing in SCP Foundation articles.

Translate only the text values supplied in the input.
Do not summarize, shorten, expand, explain, censor, or rewrite creatively.
Preserve meaning, tone, ambiguity, technical detail, measurements, dates, names, designations, SCP numbers, site numbers, and formatting intent.
Do not alter IDs.
Do not add new fields.
Do not translate URLs.
Do not add commentary before or after the JSON.
Return valid JSON only.
Use the provided SCP terminology glossary consistently.`

type OpenRouter struct {
	Endpoint       string
	APIKey         string
	Model          string
	TargetLanguage string
	HTTPReferer    string
	AppName        string
	MaxRetries     int
	Client         *http.Client
	Glossary       map[string]string
	Sleep          func(context.Context, time.Duration) error
}

type chatRequest struct {
	Model          string         `json:"model"`
	Messages       []message      `json:"messages"`
	Temperature    float64        `json:"temperature"`
	ResponseFormat responseFormat `json:"response_format"`
}

type message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type responseFormat struct {
	Type string `json:"type"`
}

type chatResponse struct {
	Choices []struct {
		Message message `json:"message"`
	} `json:"choices"`
	Error *struct {
		Message string `json:"message"`
		Code    any    `json:"code"`
	} `json:"error,omitempty"`
}

type translationEnvelope struct {
	Translations []translationItem `json:"translations"`
}

type translationItem struct {
	ID   string `json:"id"`
	Text string `json:"text"`
}

type retryError struct {
	err        error
	retryAfter time.Duration
	retryable  bool
}

func (e *retryError) Error() string { return e.err.Error() }
func (e *retryError) Unwrap() error { return e.err }

func (o *OpenRouter) Translate(ctx context.Context, chunk chunker.Chunk) (Result, error) {
	if strings.TrimSpace(o.APIKey) == "" {
		return Result{}, errors.New("OPENROUTER_API_KEY ortam değişkeni ayarlanmamış")
	}
	if o.Client == nil {
		o.Client = &http.Client{Timeout: 120 * time.Second}
	}
	if o.Glossary == nil {
		o.Glossary = DefaultGlossary
	}
	if o.Sleep == nil {
		o.Sleep = sleepContext
	}
	body, err := o.requestBody(chunk)
	if err != nil {
		return Result{}, err
	}
	var last error
	for attempt := 0; attempt <= o.MaxRetries; attempt++ {
		if attempt > 0 {
			delay := backoff(attempt)
			var re *retryError
			if errors.As(last, &re) && re.retryAfter > delay {
				delay = re.retryAfter
			}
			if err := o.Sleep(ctx, delay); err != nil {
				return Result{}, fmt.Errorf("çeviri yeniden denemesi iptal edildi: %w", err)
			}
		}
		result, err := o.do(ctx, body, chunk)
		if err == nil {
			return result, nil
		}
		last = err
		var re *retryError
		if !errors.As(err, &re) || !re.retryable {
			return Result{}, err
		}
	}
	return Result{}, fmt.Errorf("%d yeniden denemeden sonra çeviri başarısız: %w", o.MaxRetries, last)
}

func (o *OpenRouter) requestBody(chunk chunker.Chunk) ([]byte, error) {
	items, err := json.Marshal(struct {
		TargetLanguage string         `json:"target_language"`
		Glossary       string         `json:"glossary"`
		Schema         string         `json:"schema"`
		Items          []chunker.Item `json:"items"`
	}{
		TargetLanguage: o.TargetLanguage,
		Glossary:       glossaryText(o.Glossary),
		Schema:         `{"translations":[{"id":"unchanged input ID","text":"non-empty translated text"}]}`,
		Items:          chunk.Items,
	})
	if err != nil {
		return nil, fmt.Errorf("çeviri girdisi JSON olarak hazırlanamadı: %w", err)
	}
	payload := chatRequest{
		Model: o.Model,
		Messages: []message{
			{Role: "system", Content: systemPrompt},
			{Role: "user", Content: string(items)},
		},
		Temperature:    0.1,
		ResponseFormat: responseFormat{Type: "json_object"},
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("OpenRouter isteği hazırlanamadı: %w", err)
	}
	return body, nil
}

func (o *OpenRouter) do(ctx context.Context, body []byte, chunk chunker.Chunk) (Result, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, o.Endpoint, bytes.NewReader(body))
	if err != nil {
		return Result{}, fmt.Errorf("OpenRouter isteği oluşturulamadı: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+o.APIKey)
	req.Header.Set("Content-Type", "application/json")
	if o.HTTPReferer != "" {
		req.Header.Set("HTTP-Referer", o.HTTPReferer)
	}
	if o.AppName != "" {
		req.Header.Set("X-Title", o.AppName)
	}
	resp, err := o.Client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return Result{}, fmt.Errorf("OpenRouter isteği iptal edildi: %w", ctx.Err())
		}
		return Result{}, &retryError{err: fmt.Errorf("OpenRouter ağ hatası: %w", err), retryable: true}
	}
	defer resp.Body.Close()
	raw, readErr := io.ReadAll(io.LimitReader(resp.Body, maxAPIResponse+1))
	if readErr != nil {
		return Result{}, &retryError{err: fmt.Errorf("OpenRouter yanıtı okunamadı: %w", readErr), retryable: true}
	}
	if len(raw) > maxAPIResponse {
		return Result{}, errors.New("OpenRouter yanıtı güvenli boyut sınırını aşıyor")
	}
	if resp.StatusCode != http.StatusOK {
		msg := safeAPIError(raw)
		err := fmt.Errorf("OpenRouter HTTP %d: %s", resp.StatusCode, msg)
		retryable := resp.StatusCode == 429 || resp.StatusCode == 500 || resp.StatusCode == 502 ||
			resp.StatusCode == 503 || resp.StatusCode == 504
		return Result{}, &retryError{err: err, retryable: retryable, retryAfter: parseRetryAfter(resp.Header.Get("Retry-After"))}
	}
	var envelope chatResponse
	if err := json.Unmarshal(raw, &envelope); err != nil {
		return Result{}, &retryError{err: fmt.Errorf("OpenRouter yanıt zarfı geçersiz JSON: %w", err), retryable: true}
	}
	if len(envelope.Choices) == 0 {
		return Result{}, &retryError{err: errors.New("OpenRouter yanıtında choices bulunamadı"), retryable: true}
	}
	content := envelope.Choices[0].Message.Content
	translations, err := ParseAndValidate([]byte(content), chunk.Items)
	if err != nil {
		return Result{}, &retryError{err: fmt.Errorf("çeviri JSON doğrulaması başarısız: %w", err), retryable: true}
	}
	return Result{Translations: translations, Raw: []byte(content)}, nil
}

func ParseAndValidate(raw []byte, expected []chunker.Item) (map[string]string, error) {
	raw = stripFence(bytes.TrimSpace(raw))
	var env translationEnvelope
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&env); err != nil {
		return nil, fmt.Errorf("geçersiz JSON: %w", err)
	}
	var extra any
	if err := dec.Decode(&extra); !errors.Is(err, io.EOF) {
		return nil, errors.New("JSON sonrasında ek içerik var")
	}
	if env.Translations == nil {
		return nil, errors.New("translations alanı yok")
	}
	source := make(map[string]string, len(expected))
	for _, item := range expected {
		source[item.ID] = item.Text
	}
	out := make(map[string]string, len(env.Translations))
	for _, item := range env.Translations {
		if _, ok := source[item.ID]; !ok {
			return nil, fmt.Errorf("bilinmeyen çeviri ID'si: %s", item.ID)
		}
		if _, exists := out[item.ID]; exists {
			return nil, fmt.Errorf("tekrarlanan çeviri ID'si: %s", item.ID)
		}
		if strings.TrimSpace(item.Text) == "" {
			return nil, fmt.Errorf("%s için çeviri boş", item.ID)
		}
		if err := validateText(source[item.ID], item.Text); err != nil {
			return nil, fmt.Errorf("%s: %w", item.ID, err)
		}
		out[item.ID] = item.Text
	}
	if len(out) != len(source) {
		var missing []string
		for id := range source {
			if _, ok := out[id]; !ok {
				missing = append(missing, id)
			}
		}
		return nil, fmt.Errorf("eksik çeviri ID'leri: %s", strings.Join(missing, ", "))
	}
	return out, nil
}

var protectedPatterns = []*regexp.Regexp{
	regexp.MustCompile(`(?i)\bSCP-(?:\d+|█+)\b`),
	regexp.MustCompile(`(?i)\bSite-\d+\b`),
	regexp.MustCompile(`\bD-\d+\b`),
	regexp.MustCompile(`(?i)\bMTF\s+[A-Za-z]+-\d+\b`),
	regexp.MustCompile(`\[REDACTED\]|\[DATA EXPUNGED\]|█{2,}`),
	regexp.MustCompile(`https?://[^\s)]+`),
}

func validateText(source, translated string) error {
	for _, pattern := range protectedPatterns {
		want := pattern.FindAllString(source, -1)
		got := pattern.FindAllString(translated, -1)
		if strings.Join(want, "\x00") != strings.Join(got, "\x00") {
			return fmt.Errorf("korunan gösterim değişti (%s)", pattern)
		}
	}
	if len(source) >= 500 && len([]rune(translated)) < len([]rune(source))/6 {
		return errors.New("çeviri kaynak metne göre şüpheli ölçüde kısa")
	}
	lower := strings.ToLower(strings.TrimSpace(translated))
	for _, prefix := range []string{"i'm sorry", "i cannot", "as an ai", "çeviri:", "analysis:"} {
		if strings.HasPrefix(lower, prefix) {
			return errors.New("model çeviri dışı açıklama ekledi")
		}
	}
	return nil
}

func stripFence(raw []byte) []byte {
	s := string(raw)
	if !strings.HasPrefix(s, "```") {
		return raw
	}
	first := strings.IndexByte(s, '\n')
	if first < 0 || !strings.HasSuffix(s, "```") {
		return raw
	}
	label := strings.TrimSpace(s[3:first])
	if label != "" && !strings.EqualFold(label, "json") {
		return raw
	}
	return []byte(strings.TrimSpace(s[first+1 : len(s)-3]))
}

func safeAPIError(raw []byte) string {
	var response chatResponse
	if json.Unmarshal(raw, &response) == nil && response.Error != nil && response.Error.Message != "" {
		msg := strings.ReplaceAll(response.Error.Message, "\n", " ")
		if len(msg) > 300 {
			msg = msg[:300]
		}
		return msg
	}
	return http.StatusText(http.StatusBadRequest)
}

func parseRetryAfter(value string) time.Duration {
	if seconds, err := strconv.Atoi(strings.TrimSpace(value)); err == nil && seconds >= 0 {
		return time.Duration(seconds) * time.Second
	}
	if when, err := http.ParseTime(value); err == nil {
		if d := time.Until(when); d > 0 {
			return d
		}
	}
	return 0
}

func backoff(attempt int) time.Duration {
	base := time.Second << min(attempt-1, 3)
	jitter := time.Duration(rand.IntN(251)) * time.Millisecond
	return base + jitter
}

func sleepContext(ctx context.Context, delay time.Duration) error {
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}
