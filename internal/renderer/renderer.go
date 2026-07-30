package renderer

import (
	"bytes"
	"fmt"
	"strings"
	"time"

	"pscp/internal/document"
)

type Metadata struct {
	Title       string
	Slug        string
	SourceURL   string
	SourceHash  string
	RetrievedAt time.Time
	Model       string
}

func Render(doc document.Document, translations map[string]string, meta Metadata) ([]byte, error) {
	var body []string
	for i, block := range doc.Blocks {
		var b strings.Builder
		for _, part := range block.Parts {
			text := part.Text
			if part.Translatable {
				var ok bool
				text, ok = translations[part.ID]
				if !ok {
					return nil, fmt.Errorf("renderer için çeviri eksik: %s", part.ID)
				}
			}
			b.WriteString(text)
		}
		if i > 0 && compactWithPrevious(doc.Blocks[i-1], block) {
			body[len(body)-1] += "\n" + b.String()
		} else {
			body = append(body, b.String())
		}
	}
	var out bytes.Buffer
	fmt.Fprintln(&out, "---")
	writeYAML(&out, "title", meta.Title)
	writeYAML(&out, "slug", meta.Slug)
	writeYAML(&out, "source_url", meta.SourceURL)
	writeYAML(&out, "source_hash", meta.SourceHash)
	writeYAML(&out, "source_retrieved_at", meta.RetrievedAt.Format(time.RFC3339))
	writeYAML(&out, "translation_engine", "OpenRouter")
	writeYAML(&out, "translation_model", meta.Model)
	writeYAML(&out, "translation_language", "tr")
	writeYAML(&out, "translation_status", "machine-translation-unreviewed")
	writeYAML(&out, "license", "CC BY-SA 3.0")
	fmt.Fprintln(&out, "---")
	fmt.Fprintln(&out)
	fmt.Fprintln(&out, "> Bu metin otomatik olarak çevrilmiştir. İnsan denetiminden geçmemiş olabilir.")
	fmt.Fprintln(&out)
	out.WriteString(strings.TrimSpace(strings.Join(body, "\n\n")))
	out.WriteByte('\n')
	return out.Bytes(), nil
}

func compactWithPrevious(a, b document.Block) bool {
	return (a.Type == document.BlockListItem && b.Type == document.BlockListItem) ||
		(a.Type == document.BlockTableCell && b.Type == document.BlockTableCell)
}

func writeYAML(out *bytes.Buffer, key, value string) {
	value = strings.ReplaceAll(value, `\`, `\\`)
	value = strings.ReplaceAll(value, `"`, `\"`)
	value = strings.ReplaceAll(value, "\n", `\n`)
	value = strings.ReplaceAll(value, "\r", `\r`)
	fmt.Fprintf(out, "%s: \"%s\"\n", key, value)
}
