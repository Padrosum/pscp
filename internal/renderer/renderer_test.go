package renderer

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"pscp/internal/document"
)

func TestRenderGoldenAndYAMLEscape(t *testing.T) {
	doc := document.Parse("# Heading\n\nParagraph.\n")
	parts := doc.TranslationParts()
	translations := map[string]string{
		parts[0].ID: "Başlık",
		parts[1].ID: "Paragraf.",
	}
	when := time.Date(2026, 7, 27, 21, 0, 0, 0, time.FixedZone("TRT", 3*60*60))
	got, err := Render(doc, translations, Metadata{
		Title: `A "Quoted" Title`, Slug: "scp-173",
		SourceURL:  "https://scp-wiki.wikidot.com/scp-173",
		SourceHash: "sha256:test", RetrievedAt: when, Model: "test/model",
	})
	if err != nil {
		t.Fatal(err)
	}
	want, err := os.ReadFile(filepath.Join("..", "..", "testdata", "scp-173.expected.md"))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(want) {
		t.Fatalf("golden mismatch\n--- got ---\n%s\n--- want ---\n%s", got, want)
	}
	if !strings.Contains(string(got), `title: "A \"Quoted\" Title"`) {
		t.Fatal("YAML quote was not escaped")
	}
}
