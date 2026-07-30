package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"pscp/internal/config"
	"pscp/internal/credentials"
	"pscp/internal/fetcher"
	"pscp/internal/pipeline"
	"pscp/internal/scp"
	"pscp/internal/translator"
)

var version = "dev"

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "Hata:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	configPath := findConfigPath(args)
	cfg, err := config.Load(configPath)
	if err != nil {
		return err
	}
	fs := flag.NewFlagSet("pscp", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	var (
		model         = fs.String("model", cfg.Model, "OpenRouter model adı")
		outputDir     = fs.String("output-dir", cfg.OutputDir, "çıktı dizini")
		cacheDir      = fs.String("cache-dir", cfg.CacheDir, "cache dizini")
		chunkMaxChars = fs.Int("chunk-max-chars", cfg.ChunkMaxChars, "chunk karakter sınırı")
		_             = fs.String("config", configPath, "TOML yapılandırma dosyası")
		force         = fs.Bool("force", false, "cache'i yok sayarak yeniden çevir")
		noCache       = fs.Bool("no-cache", false, "cache okuma ve yazmayı kapat")
		verbose       = fs.Bool("verbose", false, "ayrıntılı teknik ilerleme")
		showVersion   = fs.Bool("version", false, "sürümü göster")
	)
	fs.Usage = func() {
		fmt.Fprintln(fs.Output(), "Kullanım: pscp [seçenekler] [translate] SCP-NUMARASI|URL")
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *showVersion {
		fmt.Println("pscp", version)
		return nil
	}
	positional := fs.Args()
	if len(positional) > 0 && positional[0] == "translate" {
		positional = positional[1:]
	}
	if len(positional) != 1 {
		fs.Usage()
		return errors.New("tam olarak bir SCP girdisi gerekli")
	}
	cfg.Model = *model
	cfg.OutputDir = *outputDir
	cfg.CacheDir = *cacheDir
	cfg.ChunkMaxChars = *chunkMaxChars
	if err := cfg.Validate(); err != nil {
		return err
	}
	source, err := scp.Parse(positional[0])
	if err != nil {
		return err
	}
	apiKey, savedPath, err := credentials.Resolve()
	if err != nil {
		return err
	}
	if savedPath != "" {
		fmt.Fprintf(os.Stderr, "OpenRouter API anahtarı kaydedildi: %s\n", savedPath)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	timeout := time.Duration(cfg.RequestTimeoutSeconds) * time.Second
	openRouter := &translator.OpenRouter{
		Endpoint:       cfg.Endpoint,
		APIKey:         apiKey,
		Model:          cfg.Model,
		TargetLanguage: cfg.TargetLanguage,
		HTTPReferer:    os.Getenv("OPENROUTER_HTTP_REFERER"),
		AppName:        os.Getenv("OPENROUTER_APP_NAME"),
		MaxRetries:     cfg.MaxRetries,
		Client:         &http.Client{Timeout: timeout},
	}
	app := pipeline.Pipeline{
		Config: cfg, Fetcher: fetcher.New(timeout), Translator: openRouter,
	}
	if *verbose {
		fmt.Fprintf(os.Stderr, "Kaynak: %s\nModel: %s\n", source.URL, cfg.Model)
	}
	outcome, err := app.Run(ctx, source, pipeline.Options{
		Force: *force, NoCache: *noCache,
		Progress: func(current, total int, message string) {
			fmt.Fprintf(os.Stderr, "[%d/%d] %s\n", current, total, message)
		},
	})
	if err != nil {
		if ctx.Err() != nil {
			return errors.New("işlem sinyal ile iptal edildi; cache'deki tamamlanmış chunk'larla daha sonra devam edebilirsiniz")
		}
		return err
	}
	if outcome.UpToDate {
		fmt.Printf("Çeviri güncel: %s\n", outcome.OutputPath)
	} else {
		if outcome.Resumed {
			fmt.Fprintln(os.Stderr, "İşlem cache'den devam ettirildi.")
		}
		fmt.Printf("Çeviri kaydedildi: %s\n", outcome.OutputPath)
	}
	return nil
}

func findConfigPath(args []string) string {
	for i, arg := range args {
		if arg == "--config" && i+1 < len(args) {
			return args[i+1]
		}
		if strings.HasPrefix(arg, "--config=") {
			return strings.TrimPrefix(arg, "--config=")
		}
	}
	return ""
}
