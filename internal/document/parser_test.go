package document

import (
	"reflect"
	"strings"
	"testing"
)

func TestParseMarkdownBlocksAndStableIDs(t *testing.T) {
	source := "# Heading\n\nParagraph with [a link](https://example.com).\n\n- First\n\n```\ncode\n```\n"
	a := Parse(source)
	b := Parse(source)
	if !reflect.DeepEqual(a, b) {
		t.Fatal("block IDs are not deterministic")
	}
	if len(a.Blocks) != 4 {
		t.Fatalf("got %d blocks", len(a.Blocks))
	}
	if a.Blocks[0].Type != BlockHeading || a.Blocks[1].Type != BlockParagraph || a.Blocks[2].Type != BlockListItem {
		t.Fatalf("unexpected block types: %#v", a.Blocks)
	}
	if a.Blocks[3].Type != BlockCode || a.Blocks[3].Translatable {
		t.Fatal("code block must not be translatable")
	}
	var literals string
	for _, part := range a.Blocks[1].Parts {
		if !part.Translatable {
			literals += part.Text
		}
	}
	if !strings.Contains(literals, "https://example.com") {
		t.Fatal("link URL was not protected as literal")
	}
}

func TestTableAndImageBlocks(t *testing.T) {
	doc := Parse("| Name | Value |\n\n![alt](https://example.com/a.png)\n")
	if doc.Blocks[0].Type != BlockTableCell || doc.Blocks[1].Type != BlockImage {
		t.Fatalf("unexpected types: %#v", doc.Blocks)
	}
}
