package chunker

import (
	"strings"
	"testing"

	"pscp/internal/document"
)

func TestChunkBoundaryAndOversizedBlock(t *testing.T) {
	doc := document.Parse("# Heading\n\n" + strings.Repeat("Sentence. ", 100))
	chunks, err := Build(doc, 256)
	if err != nil {
		t.Fatal(err)
	}
	if len(chunks) < 2 {
		t.Fatalf("expected multiple chunks, got %d", len(chunks))
	}
	seen := map[string]bool{}
	for _, chunk := range chunks {
		for _, item := range chunk.Items {
			if seen[item.ID] {
				t.Fatalf("duplicate ID %s", item.ID)
			}
			seen[item.ID] = true
			if len(item.Text) > 256 {
				t.Fatalf("oversized item: %d", len(item.Text))
			}
		}
	}
}
