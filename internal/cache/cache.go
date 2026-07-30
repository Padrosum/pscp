package cache

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"pscp/internal/chunker"
	"pscp/internal/document"
	"pscp/internal/translator"
)

type State struct {
	Slug            string `json:"slug"`
	SourceURL       string `json:"source_url"`
	SourceHash      string `json:"source_hash"`
	Model           string `json:"model"`
	TargetLanguage  string `json:"target_language"`
	GlossaryHash    string `json:"glossary_hash"`
	Status          string `json:"status"`
	CompletedChunks []int  `json:"completed_chunks"`
	TotalChunks     int    `json:"total_chunks"`
}

type Store struct {
	Root string
	Slug string
}

func New(root, slug string) *Store {
	return &Store{Root: root, Slug: slug}
}

func (s *Store) Dir() string {
	return filepath.Join(s.Root, s.Slug)
}

func (s *Store) LoadState() (State, bool, error) {
	path := filepath.Join(s.Dir(), "state.json")
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return State{}, false, nil
	}
	if err != nil {
		return State{}, false, fmt.Errorf("cache durumu okunamadı: %w", err)
	}
	var state State
	if err := json.Unmarshal(data, &state); err != nil {
		return State{}, false, fmt.Errorf("bozuk cache state.json: %w", err)
	}
	if state.Slug != s.Slug || state.SourceHash == "" {
		return State{}, false, errors.New("bozuk cache state.json: zorunlu alanlar eksik")
	}
	return state, true, nil
}

func (s *Store) Prepare(state State, html []byte, markdown string, doc document.Document) error {
	if err := os.MkdirAll(filepath.Join(s.Dir(), "chunks"), 0o755); err != nil {
		return fmt.Errorf("cache dizini oluşturulamadı: %w", err)
	}
	if err := atomicWrite(filepath.Join(s.Dir(), "source.html"), html, 0o600); err != nil {
		return err
	}
	if err := atomicWrite(filepath.Join(s.Dir(), "source.md"), []byte(markdown), 0o600); err != nil {
		return err
	}
	if err := s.WriteJSON("document.json", doc); err != nil {
		return err
	}
	return s.SaveState(state)
}

func (s *Store) SaveState(state State) error {
	slices.Sort(state.CompletedChunks)
	return s.WriteJSON("state.json", state)
}

func (s *Store) SaveChunkRequest(chunk chunker.Chunk) error {
	name := filepath.Join("chunks", fmt.Sprintf("chunk-%04d.request.json", chunk.Number))
	return s.WriteJSON(name, chunk)
}

func (s *Store) SaveChunkResponse(number int, result translator.Result) error {
	name := filepath.Join("chunks", fmt.Sprintf("chunk-%04d.response.json", number))
	return s.WriteJSON(name, result.Translations)
}

func (s *Store) LoadChunkResponse(number int) (translator.Result, error) {
	name := filepath.Join(s.Dir(), "chunks", fmt.Sprintf("chunk-%04d.response.json", number))
	data, err := os.ReadFile(name)
	if err != nil {
		return translator.Result{}, fmt.Errorf("chunk %d cache yanıtı okunamadı: %w", number, err)
	}
	var translations map[string]string
	if err := json.Unmarshal(data, &translations); err != nil {
		return translator.Result{}, fmt.Errorf("chunk %d cache yanıtı bozuk: %w", number, err)
	}
	if len(translations) == 0 {
		return translator.Result{}, fmt.Errorf("chunk %d cache yanıtı boş", number)
	}
	return translator.Result{Translations: translations, Raw: data}, nil
}

func (s *Store) WriteJSON(name string, value any) error {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return fmt.Errorf("cache JSON hazırlanamadı: %w", err)
	}
	data = append(data, '\n')
	return atomicWrite(filepath.Join(s.Dir(), name), data, 0o600)
}

func atomicWrite(path string, data []byte, mode os.FileMode) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("dizin oluşturulamadı (%s): %w", dir, err)
	}
	if info, err := os.Lstat(path); err == nil && info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("sembolik bağlantı üzerine yazma reddedildi: %s", path)
	} else if err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("hedef kontrol edilemedi: %w", err)
	}
	tmp, err := os.CreateTemp(dir, ".pscp-*")
	if err != nil {
		return fmt.Errorf("geçici dosya oluşturulamadı: %w", err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if err := tmp.Chmod(mode); err != nil {
		tmp.Close()
		return fmt.Errorf("geçici dosya izni ayarlanamadı: %w", err)
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return fmt.Errorf("geçici dosya yazılamadı: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return fmt.Errorf("geçici dosya diske yazılamadı: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("geçici dosya kapatılamadı: %w", err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		return fmt.Errorf("atomik dosya yazımı tamamlanamadı: %w", err)
	}
	return nil
}

func WriteOutput(path string, data []byte) error {
	return atomicWrite(path, data, 0o644)
}
