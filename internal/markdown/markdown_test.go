package markdown

import (
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestConvertFixture(t *testing.T) {
	html, err := os.ReadFile(filepath.Join("..", "..", "testdata", "scp-173.html"))
	if err != nil {
		t.Fatal(err)
	}
	base, _ := url.Parse("https://scp-wiki.wikidot.com/scp-173")
	got, err := Convert(html, base)
	if err != nil {
		t.Fatal(err)
	}
	for _, forbidden := range []string{"rating:", "Beğendim", "javascript:", "alert("} {
		if strings.Contains(got.Markdown, forbidden) {
			t.Errorf("cleaned Markdown contains %q:\n%s", forbidden, got.Markdown)
		}
	}
	for _, required := range []string{
		"## Special Containment Procedures",
		"**Object Class:** Euclid",
		"- Keep the chamber locked.",
		"[Site-19 dossier](https://scp-wiki.wikidot.com/site-19)",
		"![SCP-173 image](https://scp-wiki.wdfiles.com/local--files/scp-173/example.jpg)",
		"echo SCP-173",
	} {
		if !strings.Contains(got.Markdown, required) {
			t.Errorf("cleaned Markdown missing %q:\n%s", required, got.Markdown)
		}
	}
	golden, err := os.ReadFile(filepath.Join("..", "..", "testdata", "scp-173.cleaned.md"))
	if err != nil {
		t.Fatal(err)
	}
	if got.Markdown != string(golden) {
		t.Fatalf("cleaned Markdown golden mismatch\n--- got ---\n%s\n--- want ---\n%s", got.Markdown, golden)
	}
}

func TestMissingPageContent(t *testing.T) {
	base, _ := url.Parse("https://scp-wiki.wikidot.com/scp-173")
	if _, err := Convert([]byte("<p>outside</p>"), base); err == nil {
		t.Fatal("missing #page-content accepted")
	}
}
