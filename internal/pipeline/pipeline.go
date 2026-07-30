package pipeline

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"pscp/internal/cache"
	"pscp/internal/chunker"
	"pscp/internal/config"
	"pscp/internal/document"
	"pscp/internal/markdown"
	"pscp/internal/renderer"
	"pscp/internal/scp"
	"pscp/internal/translator"
)

type SourceFetcher interface {
	Fetch(context.Context, scp.Source) ([]byte, time.Time, error)
}

type Options struct {
	Force    bool
	NoCache  bool
	Progress func(current, total int, message string)
}

type Pipeline struct {
	Config     config.Config
	Fetcher    SourceFetcher
	Translator translator.Translator
}

type Outcome struct {
	OutputPath string
	UpToDate   bool
	Resumed    bool
}

func (p *Pipeline) Run(ctx context.Context, source scp.Source, opts Options) (Outcome, error) {
	html, retrievedAt, err := p.Fetcher.Fetch(ctx, source)
	if err != nil {
		return Outcome{}, fmt.Errorf("indirme aşaması başarısız: %w", err)
	}
	converted, err := markdown.Convert(html, source.URL)
	if err != nil {
		return Outcome{}, fmt.Errorf("DOM/Markdown aşaması başarısız: %w", err)
	}
	doc := document.Parse(converted.Markdown)
	if len(doc.TranslationParts()) == 0 {
		return Outcome{}, errors.New("belge modelinde çevrilebilir metin bulunamadı")
	}
	hash := contentHash(converted.Markdown)
	glossaryHash := glossarySignature()
	chunks, err := chunker.Build(doc, p.Config.ChunkMaxChars)
	if err != nil {
		return Outcome{}, fmt.Errorf("chunk oluşturma başarısız: %w", err)
	}
	outputPath := filepath.Join(p.Config.OutputDir, source.Slug+".md")
	store := cache.New(p.Config.CacheDir, source.Slug)
	state, found, err := store.LoadState()
	if err != nil && !opts.NoCache {
		return Outcome{}, err
	}
	compatible := found && state.SourceHash == hash && state.Model == p.Config.Model &&
		state.TargetLanguage == p.Config.TargetLanguage && state.GlossaryHash == glossaryHash &&
		state.TotalChunks == len(chunks)
	if compatible && state.Status == "complete" && !opts.Force {
		if _, err := os.Stat(outputPath); err == nil {
			return Outcome{OutputPath: outputPath, UpToDate: true}, nil
		}
	}
	if opts.Force || !compatible {
		state = cache.State{
			Slug: source.Slug, SourceURL: source.URL.String(), SourceHash: hash,
			Model: p.Config.Model, TargetLanguage: p.Config.TargetLanguage,
			GlossaryHash: glossaryHash, Status: "in_progress", TotalChunks: len(chunks),
		}
	}
	if !opts.NoCache {
		if err := store.Prepare(state, html, converted.Markdown, doc); err != nil {
			return Outcome{}, fmt.Errorf("cache hazırlama aşaması başarısız: %w", err)
		}
	}
	completed := intSet(state.CompletedChunks)
	translations := make(map[string]string)
	resumed := false
	for _, chunk := range chunks {
		if ctx.Err() != nil {
			return Outcome{}, fmt.Errorf("işlem iptal edildi; tamamlanan chunk'lar cache'de, daha sonra devam edilebilir: %w", ctx.Err())
		}
		if _, ok := completed[chunk.Number]; ok && !opts.Force && !opts.NoCache {
			result, err := store.LoadChunkResponse(chunk.Number)
			if err != nil {
				return Outcome{}, err
			}
			mergeTranslations(translations, result.Translations)
			resumed = true
			progress(opts, chunk.Number, len(chunks), "Cache'den yüklendi.")
			continue
		}
		progress(opts, chunk.Number, len(chunks), "Çevriliyor...")
		if !opts.NoCache {
			if err := store.SaveChunkRequest(chunk); err != nil {
				return Outcome{}, err
			}
		}
		result, err := p.Translator.Translate(ctx, chunk)
		if err != nil {
			return Outcome{}, fmt.Errorf("çeviri aşaması: chunk %d/%d başarısız; cache ile devam edilebilir: %w", chunk.Number, len(chunks), err)
		}
		mergeTranslations(translations, result.Translations)
		if !opts.NoCache {
			if err := store.SaveChunkResponse(chunk.Number, result); err != nil {
				return Outcome{}, err
			}
			state.CompletedChunks = append(state.CompletedChunks, chunk.Number)
			if err := store.SaveState(state); err != nil {
				return Outcome{}, err
			}
		}
	}
	joined := joinSplitTranslations(translations)
	title := strings.TrimSpace(converted.Title)
	if title == "" {
		title = strings.ToUpper(source.Slug[:3]) + source.Slug[3:]
	}
	rendered, err := renderer.Render(doc, joined, renderer.Metadata{
		Title: title, Slug: source.Slug, SourceURL: source.URL.String(),
		SourceHash: hash, RetrievedAt: retrievedAt, Model: p.Config.Model,
	})
	if err != nil {
		return Outcome{}, fmt.Errorf("Markdown render aşaması başarısız: %w", err)
	}
	if err := cache.WriteOutput(outputPath, rendered); err != nil {
		return Outcome{}, fmt.Errorf("çıktı yazma aşaması başarısız: %w", err)
	}
	if !opts.NoCache {
		state.Status = "complete"
		if err := store.SaveState(state); err != nil {
			return Outcome{}, err
		}
	}
	return Outcome{OutputPath: outputPath, Resumed: resumed}, nil
}

func contentHash(markdown string) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(markdown)))
	return "sha256:" + hex.EncodeToString(sum[:])
}

func glossarySignature() string {
	data, _ := json.Marshal(translator.DefaultGlossary)
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func intSet(values []int) map[int]struct{} {
	out := make(map[int]struct{}, len(values))
	for _, value := range values {
		out[value] = struct{}{}
	}
	return out
}

func mergeTranslations(dst, src map[string]string) {
	for id, text := range src {
		dst[id] = text
	}
}

func joinSplitTranslations(all map[string]string) map[string]string {
	out := make(map[string]string)
	for id, text := range all {
		if pos := strings.LastIndex(id, "-s"); pos > 0 {
			out[id[:pos]] += text
		} else {
			out[id] = text
		}
	}
	return out
}

func progress(opts Options, current, total int, message string) {
	if opts.Progress != nil {
		opts.Progress(current, total, message)
	}
}
