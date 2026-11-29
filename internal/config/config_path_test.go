package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestConfigExistsViaEnvironmentCandidate(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	if err := os.WriteFile(path, []byte(`{"database":{"prefix":"mac_"}}`), 0600); err != nil {
		t.Fatalf("write config: %v", err)
	}
	t.Setenv("MACCMS_CONFIG", path)

	if !ConfigExists() {
		t.Fatal("ConfigExists() = false, want true for explicit config path")
	}
	if got := ResolveConfigPath(); got != path {
		t.Fatalf("ResolveConfigPath() = %q, want %q", got, path)
	}
}
