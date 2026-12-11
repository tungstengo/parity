package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tungstengo/parity/scenario"
)

func TestInitWritesLoadableFiles(t *testing.T) {
	dir := t.TempDir()
	var out, errOut bytes.Buffer

	if code := execute([]string{"init", dir}, &out, &errOut); code != exitOK {
		t.Fatalf("init exited %d: %s", code, errOut.String())
	}

	cfg, err := scenario.LoadConfig(filepath.Join(dir, "parity.yaml"))
	if err != nil {
		t.Fatalf("sample parity.yaml does not load: %v", err)
	}
	if cfg.Old.URL == "" || cfg.New.URL == "" || len(cfg.IgnoreJSON) == 0 {
		t.Errorf("sample config is missing URLs or ignore paths: %+v", cfg)
	}
	if _, err := scenario.Load(filepath.Join(dir, "scenarios", "home.yaml")); err != nil {
		t.Fatalf("sample scenario does not load: %v", err)
	}
}

func TestInitKeepsExistingFiles(t *testing.T) {
	dir := t.TempDir()
	config := filepath.Join(dir, "parity.yaml")
	if err := os.WriteFile(config, []byte("mine"), 0o644); err != nil {
		t.Fatal(err)
	}
	var out, errOut bytes.Buffer

	if code := execute([]string{"init", dir}, &out, &errOut); code != exitError {
		t.Fatalf("init over an existing file exited %d, want %d", code, exitError)
	}
	if !strings.Contains(errOut.String(), "already exists") {
		t.Errorf("stderr = %q", errOut.String())
	}
	if data, _ := os.ReadFile(config); string(data) != "mine" {
		t.Errorf("parity.yaml was overwritten: %q", data)
	}
	if _, err := os.Stat(filepath.Join(dir, "scenarios")); err == nil {
		t.Error("a refused init still wrote scenarios/")
	}

	if code := execute([]string{"init", "--force", dir}, &out, &errOut); code != exitOK {
		t.Fatalf("init --force exited %d", code)
	}
	if data, _ := os.ReadFile(config); string(data) == "mine" {
		t.Error("--force did not overwrite parity.yaml")
	}
}
