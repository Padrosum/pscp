package chunker

import (
	"fmt"
	"strings"

	"pscp/internal/document"
)

type Item struct {
	ID   string `json:"id"`
	Text string `json:"text"`
}

type Chunk struct {
	Number int    `json:"number"`
	Items  []Item `json:"items"`
}

func Build(doc document.Document, maxChars int) ([]Chunk, error) {
	if maxChars < 1 {
		return nil, fmt.Errorf("chunk sınırı pozitif olmalıdır")
	}
	var chunks []Chunk
	current := Chunk{Number: 1}
	size := 0
	flush := func() {
		if len(current.Items) == 0 {
			return
		}
		chunks = append(chunks, current)
		current = Chunk{Number: len(chunks) + 1}
		size = 0
	}
	for _, part := range doc.TranslationParts() {
		pieces := splitSafely(part.Text, maxChars)
		for i, piece := range pieces {
			id := part.ID
			if len(pieces) > 1 {
				id = fmt.Sprintf("%s-s%03d", part.ID, i+1)
			}
			if size > 0 && size+len(piece) > maxChars {
				flush()
			}
			current.Items = append(current.Items, Item{ID: id, Text: piece})
			size += len(piece)
		}
	}
	flush()
	return chunks, nil
}

func splitSafely(s string, limit int) []string {
	if len(s) <= limit {
		return []string{s}
	}
	var out []string
	for len(s) > limit {
		cut := strings.LastIndexAny(s[:limit+1], ".!?\n; ")
		if cut < limit/2 {
			cut = limit
		} else {
			cut++
		}
		out = append(out, s[:cut])
		s = s[cut:]
	}
	if s != "" {
		out = append(out, s)
	}
	return out
}
