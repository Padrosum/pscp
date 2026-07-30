package translator

import (
	"context"

	"pscp/internal/chunker"
)

type Result struct {
	Translations map[string]string
	Raw          []byte
}

type Translator interface {
	Translate(context.Context, chunker.Chunk) (Result, error)
}
