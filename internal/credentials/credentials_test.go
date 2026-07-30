package credentials

import (
	"os"
	"path/filepath"
	"testing"
)

func TestResolvePromptsAndPersists(t *testing.T) {
	path := filepath.Join(t.TempDir(), "pscp", "credentials.json")
	prompts := 0
	key, saved, err := ResolveWith(Options{
		Path:      path,
		LookupEnv: func(string) (string, bool) { return "", false },
		Prompt: func() (string, error) {
			prompts++
			return "sk-or-v1-test-secret", nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if key != "sk-or-v1-test-secret" || !saved || prompts != 1 {
		t.Fatalf("unexpected first resolve: key=%q saved=%v prompts=%d", key, saved, prompts)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("credential permissions = %o", info.Mode().Perm())
	}
	key, saved, err = ResolveWith(Options{
		Path:      path,
		LookupEnv: func(string) (string, bool) { return "", false },
		Prompt: func() (string, error) {
			prompts++
			return "must-not-be-used", nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if key != "sk-or-v1-test-secret" || saved || prompts != 1 {
		t.Fatalf("saved key not reused: key=%q saved=%v prompts=%d", key, saved, prompts)
	}
}

func TestEnvironmentTakesPrecedence(t *testing.T) {
	key, saved, err := ResolveWith(Options{
		Path: filepath.Join(t.TempDir(), "missing.json"),
		LookupEnv: func(name string) (string, bool) {
			if name != envName {
				t.Fatalf("unexpected environment name %q", name)
			}
			return "sk-or-v1-from-environment", true
		},
		Prompt: func() (string, error) {
			t.Fatal("prompt should not be called")
			return "", nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if key != "sk-or-v1-from-environment" || saved {
		t.Fatalf("unexpected result: key=%q saved=%v", key, saved)
	}
}

func TestRejectsInsecureCredentialPermissions(t *testing.T) {
	path := filepath.Join(t.TempDir(), "credentials.json")
	if err := os.WriteFile(path, []byte(`{"openrouter_api_key":"sk-or-v1-test-secret"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, err := ResolveWith(Options{
		Path:      path,
		LookupEnv: func(string) (string, bool) { return "", false },
	}); err == nil {
		t.Fatal("insecure credential file accepted")
	}
}
