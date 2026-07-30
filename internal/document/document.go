package document

type BlockType string

const (
	BlockHeading   BlockType = "heading"
	BlockParagraph BlockType = "paragraph"
	BlockListItem  BlockType = "list_item"
	BlockQuote     BlockType = "blockquote"
	BlockTableCell BlockType = "table_cell"
	BlockCode      BlockType = "code"
	BlockImage     BlockType = "image"
	BlockSeparator BlockType = "separator"
)

type Part struct {
	ID           string `json:"id,omitempty"`
	Text         string `json:"text"`
	Translatable bool   `json:"translatable"`
}

type Block struct {
	ID           string    `json:"id"`
	Type         BlockType `json:"type"`
	SourceText   string    `json:"source_text"`
	Markdown     string    `json:"markdown"`
	Translatable bool      `json:"translatable"`
	Order        int       `json:"order"`
	Parts        []Part    `json:"parts,omitempty"`
}

type Document struct {
	Blocks []Block `json:"blocks"`
}

func (d Document) TranslationParts() []Part {
	var out []Part
	for _, block := range d.Blocks {
		for _, part := range block.Parts {
			if part.Translatable {
				out = append(out, part)
			}
		}
	}
	return out
}
