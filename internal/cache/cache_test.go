package cache

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCorruptState(t *testing.T) {
	store := New(t.TempDir(), "scp-173")
	if err := os.MkdirAll(store.Dir(), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(store.Dir(), "state.json"), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := store.LoadState(); err == nil {
		t.Fatal("corrupt state accepted")
	}
}

func TestAtomicWriteRejectsSymlink(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "target")
	if err := os.WriteFile(target, []byte("safe"), 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "link")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	if err := WriteOutput(link, []byte("bad")); err == nil {
		t.Fatal("symlink target accepted")
	}
}
