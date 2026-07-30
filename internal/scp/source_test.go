package scp

import "testing"

func TestNormalizeSCPNumber(t *testing.T) {
	for _, input := range []string{"173", "SCP-173", "scp-173"} {
		got, err := Parse(input)
		if err != nil {
			t.Fatalf("Parse(%q): %v", input, err)
		}
		if got.Slug != "scp-173" || got.URL.String() != "https://scp-wiki.wikidot.com/scp-173" {
			t.Fatalf("Parse(%q) = %#v", input, got)
		}
	}
}

func TestInvalidURL(t *testing.T) {
	for _, input := range []string{"not-a-page", "http://scp-wiki.wikidot.com/scp-173", "https://scp-wiki.wikidot.com/tale"} {
		if _, err := Parse(input); err == nil {
			t.Errorf("Parse(%q) unexpectedly succeeded", input)
		}
	}
}

func TestRejectOtherDomain(t *testing.T) {
	if _, err := Parse("https://example.com/scp-173"); err == nil {
		t.Fatal("another domain was accepted")
	}
}
