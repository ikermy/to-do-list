package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadDotEnv(t *testing.T) {
	const (
		newKey      = "TODO_DOTENV_NEW"
		quotedKey   = "TODO_DOTENV_QUOTED"
		existingKey = "TODO_DOTENV_EXISTING"
	)

	for _, key := range []string{newKey, quotedKey} {
		_ = os.Unsetenv(key)
	}
	t.Cleanup(func() {
		_ = os.Unsetenv(newKey)
		_ = os.Unsetenv(quotedKey)
	})
	t.Setenv(existingKey, "from-env")

	path := filepath.Join(t.TempDir(), ".env")
	content := "# comment line\n" +
		newKey + "=value\n" +
		"export " + quotedKey + "=\"quoted value\"\n" +
		existingKey + "=from-file\n"
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("write .env: %v", err)
	}

	if err := loadDotEnv(path); err != nil {
		t.Fatalf("loadDotEnv: %v", err)
	}

	if got := os.Getenv(newKey); got != "value" {
		t.Fatalf("%s = %q, want %q", newKey, got, "value")
	}
	if got := os.Getenv(quotedKey); got != "quoted value" {
		t.Fatalf("%s = %q, want %q", quotedKey, got, "quoted value")
	}
	if got := os.Getenv(existingKey); got != "from-env" {
		t.Fatalf("%s = %q, want existing env to win", existingKey, got)
	}
}

func TestLoadDotEnv_MissingFile(t *testing.T) {
	if err := loadDotEnv(filepath.Join(t.TempDir(), "does-not-exist.env")); err != nil {
		t.Fatalf("missing file should not be an error: %v", err)
	}
}
