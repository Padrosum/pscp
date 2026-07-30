package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/BurntSushi/toml"
)

const DefaultEndpoint = "https://openrouter.ai/api/v1/chat/completions"

type Config struct {
	Model                 string `toml:"model"`
	OutputDir             string `toml:"output_dir"`
	CacheDir              string `toml:"cache_dir"`
	TargetLanguage        string `toml:"target_language"`
	ChunkMaxChars         int    `toml:"chunk_max_chars"`
	RequestTimeoutSeconds int    `toml:"request_timeout_seconds"`
	MaxRetries            int    `toml:"max_retries"`
	Concurrency           int    `toml:"concurrency"`
	Endpoint              string `toml:"endpoint"`
}

func Default() Config {
	return Config{
		Model:                 "deepseek/deepseek-v4-flash",
		OutputDir:             "translations",
		CacheDir:              ".cache",
		TargetLanguage:        "Turkish",
		ChunkMaxChars:         12000,
		RequestTimeoutSeconds: 120,
		MaxRetries:            4,
		Concurrency:           1,
		Endpoint:              DefaultEndpoint,
	}
}

func Load(path string) (Config, error) {
	cfg := Default()
	if path == "" {
		path = "config.toml"
		if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
			return cfg, nil
		} else if err != nil {
			return Config{}, fmt.Errorf("yapılandırma dosyası kontrol edilemedi: %w", err)
		}
	}
	if _, err := toml.DecodeFile(path, &cfg); err != nil {
		return Config{}, fmt.Errorf("yapılandırma okunamadı (%s): %w", path, err)
	}
	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

func (c Config) Validate() error {
	if c.Model == "" {
		return errors.New("model boş olamaz")
	}
	if c.OutputDir == "" || c.CacheDir == "" {
		return errors.New("output_dir ve cache_dir boş olamaz")
	}
	if filepath.Clean(c.OutputDir) == "." || filepath.Clean(c.CacheDir) == "." {
		return errors.New("output_dir ve cache_dir çalışma dizininin kendisi olamaz")
	}
	if c.ChunkMaxChars < 256 {
		return errors.New("chunk_max_chars en az 256 olmalıdır")
	}
	if c.RequestTimeoutSeconds < 1 {
		return errors.New("request_timeout_seconds en az 1 olmalıdır")
	}
	if c.MaxRetries < 0 || c.MaxRetries > 10 {
		return errors.New("max_retries 0 ile 10 arasında olmalıdır")
	}
	if c.Concurrency != 1 {
		return errors.New("ilk sürüm yalnızca concurrency = 1 destekler")
	}
	if c.TargetLanguage == "" {
		return errors.New("target_language boş olamaz")
	}
	return nil
}
