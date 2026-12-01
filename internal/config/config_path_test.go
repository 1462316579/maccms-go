package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

func TestConfigExistsViaEnvironmentCandidate(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(path, []byte("database:\n  prefix: mac_\n"), 0600); err != nil {
		t.Fatalf("write config: %v", err)
	}
	t.Setenv("MACCMS_CONFIG", path)
	ResetConfigPath()
	ResetInstance()
	t.Cleanup(func() { ResetConfigPath(); ResetInstance() })

	if !ConfigExists() {
		t.Fatal("ConfigExists() = false, want true for explicit config path")
	}
	if got := ResolveConfigPath(); got != path {
		t.Fatalf("ResolveConfigPath() = %q, want %q", got, path)
	}
}

func TestConfigExistsUsesResolvedConfigOnly(t *testing.T) {
	root := t.TempDir()
	workingDir := filepath.Join(root, "working")
	configDir := filepath.Join(root, "config")
	if err := os.MkdirAll(workingDir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(configDir, 0700); err != nil {
		t.Fatal(err)
	}
	configPath := filepath.Join(configDir, "config.yaml")
	if err := os.WriteFile(filepath.Join(workingDir, "config.yaml"), []byte("unrelated"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Chdir(workingDir)
	t.Setenv("MACCMS_CONFIG", configPath)
	ResetConfigPath()
	t.Cleanup(ResetConfigPath)

	if ConfigExists() {
		t.Fatal("ConfigExists() = true before the explicit config is created")
	}
	if got := ResolveConfigPath(); got != configPath {
		t.Fatalf("ResolveConfigPath() = %q, want explicit config path %q", got, configPath)
	}
	if err := os.WriteFile(configPath, []byte("database:\n  prefix: mac_\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if !ConfigExists() {
		t.Fatal("ConfigExists() = false after the explicit config was created")
	}
}

func TestUpdateAdminLoginVerifyPersistsConfig(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	t.Setenv("MACCMS_CONFIG", path)
	ResetConfigPath()
	ResetInstance()
	t.Cleanup(func() { ResetConfigPath(); ResetInstance() })

	cfg := &Config{}
	if err := cfg.UpdateAdminLoginVerify(false); err != nil {
		t.Fatalf("disable login captcha: %v", err)
	}
	if cfg.App.AdminLoginVerify != "0" {
		t.Fatalf("admin_login_verify = %q, want 0", cfg.App.AdminLoginVerify)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read config: %v", err)
	}
	var saved Config
	if err := yaml.Unmarshal(data, &saved); err != nil {
		t.Fatalf("decode config: %v", err)
	}
	if saved.App.AdminLoginVerify != "0" {
		t.Fatalf("persisted admin_login_verify = %q, want 0", saved.App.AdminLoginVerify)
	}
}

func TestAdminPathIsGeneratedAndValidated(t *testing.T) {
	for i := 0; i < 100; i++ {
		path := GenerateAdminPath()
		if len(path) < 6 || len(path) > 8 || strings.Trim(path, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789") != "" {
			t.Fatalf("GenerateAdminPath() = %q, expected 6-8 English letters or digits", path)
		}
		if _, err := ValidateAdminPath(path); err != nil {
			t.Fatalf("ValidateAdminPath(%q): %v", path, err)
		}
	}
	for _, invalid := range []string{"", "admin", "two/segments", "../admin", "admin?next=x", "admin%2fother", "abcdef123", "éabcdef"} {
		if _, err := ValidateAdminPath(invalid); err == nil {
			t.Errorf("ValidateAdminPath(%q) succeeded, want validation error", invalid)
		}
	}
	for _, valid := range []string{"abcdef", "AbCdEfG", "ABCDEFGH", "abc123", "A1b2C3d4"} {
		if _, err := ValidateAdminPath(valid); err != nil {
			t.Errorf("ValidateAdminPath(%q): %v", valid, err)
		}
	}
}

func TestUpdateAdminPathPersists(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	t.Setenv("MACCMS_CONFIG", path)
	ResetConfigPath()
	ResetInstance()
	t.Cleanup(func() { ResetConfigPath(); ResetInstance() })

	cfg := &Config{AdminPath: "before"}
	if err := os.WriteFile(path, []byte("admin_path: Before\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := cfg.UpdateAdminPath("privateX"); err != nil {
		t.Fatalf("UpdateAdminPath: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var saved Config
	if err := yaml.Unmarshal(data, &saved); err != nil {
		t.Fatal(err)
	}
	if saved.AdminPath != "privateX" {
		t.Fatalf("persisted admin_path = %q, want privateX", saved.AdminPath)
	}
	if cfg.AdminPath != "privateX" {
		t.Fatalf("in-memory AdminPath = %q, want privateX", cfg.AdminPath)
	}
}

func TestUpdateAdminPathDoesNotChangeActivePrefixOnWriteFailure(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "missing", "config.yaml")
	t.Setenv("MACCMS_CONFIG", path)
	ResetConfigPath()
	ResetInstance()
	t.Cleanup(func() { ResetConfigPath(); ResetInstance() })

	cfg := &Config{AdminPath: "before"}
	if err := cfg.UpdateAdminPath("after12"); err == nil {
		t.Fatal("UpdateAdminPath succeeded with a missing parent directory")
	}
	if cfg.AdminPath != "before" {
		t.Fatalf("AdminPath after failed update = %q, want before", cfg.AdminPath)
	}
}
