package fetcher

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"pscp/internal/scp"
)

const maxBodyBytes = 10 << 20

type Fetcher struct {
	Client *http.Client
}

func New(timeout time.Duration) *Fetcher {
	client := &http.Client{
		Timeout: timeout,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 5 {
				return errors.New("çok fazla HTTP yönlendirmesi")
			}
			if req.URL.Scheme != "https" || !strings.EqualFold(req.URL.Hostname(), scp.Host) || req.URL.Port() != "" {
				return errors.New("SCP Wiki dışına yönlendirme reddedildi")
			}
			return nil
		},
	}
	return &Fetcher{Client: client}
}

func (f *Fetcher) Fetch(ctx context.Context, source scp.Source) ([]byte, time.Time, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, source.URL.String(), nil)
	if err != nil {
		return nil, time.Time{}, fmt.Errorf("HTTP isteği oluşturulamadı: %w", err)
	}
	req.Header.Set("User-Agent", "pscp/0.1 (+https://github.com/pscp)")
	req.Header.Set("Accept", "text/html,application/xhtml+xml")
	resp, err := f.Client.Do(req)
	if err != nil {
		return nil, time.Time{}, fmt.Errorf("SCP sayfası indirilemedi: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, time.Time{}, statusError(resp.StatusCode)
	}
	if ct := resp.Header.Get("Content-Type"); ct != "" && !strings.Contains(strings.ToLower(ct), "text/html") {
		return nil, time.Time{}, fmt.Errorf("beklenmeyen içerik türü: %s", ct)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBodyBytes+1))
	if err != nil {
		return nil, time.Time{}, fmt.Errorf("SCP yanıtı okunamadı: %w", err)
	}
	if len(body) > maxBodyBytes {
		return nil, time.Time{}, fmt.Errorf("SCP sayfası %d bayt sınırını aşıyor", maxBodyBytes)
	}
	return body, time.Now(), nil
}

func statusError(code int) error {
	switch {
	case code == http.StatusNotFound:
		return errors.New("SCP sayfası bulunamadı (HTTP 404)")
	case code == http.StatusForbidden:
		return errors.New("SCP Wiki erişimi reddetti (HTTP 403)")
	case code == http.StatusTooManyRequests:
		return errors.New("SCP Wiki istek sınırına ulaşıldı (HTTP 429)")
	case code >= 500:
		return fmt.Errorf("SCP Wiki geçici sunucu hatası döndürdü (HTTP %d)", code)
	default:
		return fmt.Errorf("SCP Wiki beklenmeyen durum döndürdü (HTTP %d)", code)
	}
}
