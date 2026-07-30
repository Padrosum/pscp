package config

import "testing"

func TestDefaultModel(t *testing.T) {
	if got := Default().Model; got != "deepseek/deepseek-v4-flash" {
		t.Fatalf("default model = %q", got)
	}
}
