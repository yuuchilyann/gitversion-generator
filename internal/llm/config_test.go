package llm

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadOrPromptConfigAndSave(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	input := "http://localhost:11434/api/generate\nllama3\nabc123\n120\ny\n"
	cfg, err := LoadOrPromptConfig(path, strings.NewReader(input), io.Discard)
	if err != nil {
		t.Fatalf("LoadOrPromptConfig error: %v", err)
	}
	if cfg.PostURL == "" || cfg.Model == "" {
		t.Fatalf("unexpected cfg: %+v", cfg)
	}

	if _, err := os.Stat(path); err != nil {
		t.Fatalf("expected config saved, got stat error: %v", err)
	}
}

func TestLoadConfigExisting(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	if err := SaveConfig(path, Config{
		PostURL: "http://localhost",
		Model:   "m1",
		APIKey:  "k1",
	}); err != nil {
		t.Fatalf("SaveConfig error: %v", err)
	}

	cfg, err := LoadOrPromptConfig(path, strings.NewReader(""), io.Discard)
	if err != nil {
		t.Fatalf("LoadOrPromptConfig error: %v", err)
	}
	if cfg.Model != "m1" {
		t.Fatalf("unexpected cfg model: %s", cfg.Model)
	}
}
