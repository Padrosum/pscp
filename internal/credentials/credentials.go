package credentials

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/term"
)

const envName = "OPENROUTER_API_KEY"

type fileData struct {
	OpenRouterAPIKey string `json:"openrouter_api_key"`
}

type Options struct {
	Path      string
	LookupEnv func(string) (string, bool)
	Prompt    func() (string, error)
}

func Resolve() (string, string, error) {
	path, err := DefaultPath()
	if err != nil {
		return "", "", err
	}
	key, saved, err := ResolveWith(Options{
		Path:      path,
		LookupEnv: os.LookupEnv,
		Prompt:    promptSecret,
	})
	if err != nil {
		return "", "", err
	}
	if saved {
		return key, path, nil
	}
	return key, "", nil
}

func ResolveWith(opts Options) (key string, saved bool, err error) {
	if opts.LookupEnv == nil {
		opts.LookupEnv = os.LookupEnv
	}
	if value, ok := opts.LookupEnv(envName); ok && strings.TrimSpace(value) != "" {
		return strings.TrimSpace(value), false, nil
	}
	if opts.Path == "" {
		return "", false, errors.New("kimlik bilgisi dosyası yolu boş")
	}
	key, found, err := load(opts.Path)
	if err != nil {
		return "", false, err
	}
	if found {
		return key, false, nil
	}
	if opts.Prompt == nil {
		return "", false, fmt.Errorf("%s bulunamadı ve etkileşimli istem kullanılamıyor", envName)
	}
	key, err = opts.Prompt()
	if err != nil {
		return "", false, err
	}
	key = strings.TrimSpace(key)
	if len(key) < 10 {
		return "", false, errors.New("OpenRouter API anahtarı boş veya geçersiz görünüyor")
	}
	if err := save(opts.Path, key); err != nil {
		return "", false, err
	}
	return key, true, nil
}

func DefaultPath() (string, error) {
	root, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("kullanıcı yapılandırma dizini bulunamadı: %w", err)
	}
	return filepath.Join(root, "pscp", "credentials.json"), nil
}

func load(path string) (string, bool, error) {
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return "", false, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("kayıtlı API anahtarı kontrol edilemedi: %w", err)
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return "", false, errors.New("API anahtarı dosyası sembolik bağlantı olamaz")
	}
	if !info.Mode().IsRegular() {
		return "", false, errors.New("API anahtarı yolu normal bir dosya değil")
	}
	if info.Mode().Perm()&0o077 != 0 {
		return "", false, fmt.Errorf("API anahtarı dosyası izinleri güvenli değil (%o); 0600 olmalıdır", info.Mode().Perm())
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", false, fmt.Errorf("kayıtlı API anahtarı okunamadı: %w", err)
	}
	var data fileData
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&data); err != nil {
		return "", false, fmt.Errorf("API anahtarı dosyası bozuk: %w", err)
	}
	key := strings.TrimSpace(data.OpenRouterAPIKey)
	if len(key) < 10 {
		return "", false, errors.New("kayıtlı OpenRouter API anahtarı geçersiz")
	}
	return key, true, nil
}

func save(path, key string) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("API anahtarı dizini oluşturulamadı: %w", err)
	}
	if err := os.Chmod(dir, 0o700); err != nil {
		return fmt.Errorf("API anahtarı dizini izinleri ayarlanamadı: %w", err)
	}
	if info, err := os.Lstat(path); err == nil && info.Mode()&os.ModeSymlink != 0 {
		return errors.New("API anahtarı sembolik bağlantı üzerine yazılamaz")
	} else if err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("API anahtarı hedefi kontrol edilemedi: %w", err)
	}
	raw, err := json.MarshalIndent(fileData{OpenRouterAPIKey: key}, "", "  ")
	if err != nil {
		return fmt.Errorf("API anahtarı dosyası hazırlanamadı: %w", err)
	}
	raw = append(raw, '\n')
	tmp, err := os.CreateTemp(dir, ".credentials-*")
	if err != nil {
		return fmt.Errorf("geçici API anahtarı dosyası oluşturulamadı: %w", err)
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return fmt.Errorf("API anahtarı dosyası izni ayarlanamadı: %w", err)
	}
	if _, err := tmp.Write(raw); err != nil {
		tmp.Close()
		return fmt.Errorf("API anahtarı yazılamadı: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return fmt.Errorf("API anahtarı diske yazılamadı: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("API anahtarı dosyası kapatılamadı: %w", err)
	}
	if err := os.Rename(tmpPath, path); err != nil {
		return fmt.Errorf("API anahtarı atomik olarak kaydedilemedi: %w", err)
	}
	return nil
}

func promptSecret() (string, error) {
	fd := int(os.Stdin.Fd())
	if !term.IsTerminal(fd) {
		return "", fmt.Errorf("%s bulunamadı; etkileşimli terminal yok, ortam değişkenini ayarlayın", envName)
	}
	fmt.Fprint(os.Stderr, "OpenRouter API anahtarı (gizli girilir ve güvenli biçimde kaydedilir): ")
	raw, err := term.ReadPassword(fd)
	fmt.Fprintln(os.Stderr)
	if err != nil {
		return "", fmt.Errorf("API anahtarı terminalden okunamadı: %w", err)
	}
	return string(raw), nil
}
