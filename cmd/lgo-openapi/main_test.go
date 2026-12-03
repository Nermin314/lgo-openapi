package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGenerateWritesDocument(t *testing.T) {
	out := filepath.Join(t.TempDir(), "openapi.json")
	var stdout, stderr bytes.Buffer
	err := run(context.Background(), "generate", []string{
		"-app", "../../testdata/fixtureapp",
		"-routes", "../../testdata/routes.fixture.json",
		"-title", "Fixture API", "-server", "http://localhost:8000",
		"-out", out,
	}, &stdout, &stderr)
	if err != nil {
		t.Fatalf("run: %v\n%s", err, stderr.String())
	}
	if !strings.Contains(stderr.String(), "7 paths, 11 operations") {
		t.Errorf("summary line = %q", stderr.String())
	}
	raw, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("output is not JSON: %v", err)
	}
	if doc["openapi"] != "3.1.0" {
		t.Errorf("openapi = %v", doc["openapi"])
	}
}

func TestCheck(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "openapi.json")
	args := []string{"-app", "../../testdata/fixtureapp", "-routes", "../../testdata/routes.fixture.json", "-out", out}
	var stderr bytes.Buffer
	if err := run(context.Background(), "generate", args, &stderr, &stderr); err != nil {
		t.Fatal(err)
	}
	if err := run(context.Background(), "check", args, &stderr, &stderr); err != nil {
		t.Fatalf("fresh document reported stale: %v", err)
	}
	if err := os.WriteFile(out, []byte("{}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := run(context.Background(), "check", args, &stderr, &stderr); err != errStale {
		t.Fatalf("stale document: err = %v, want errStale", err)
	}
}

func TestOverrides(t *testing.T) {
	dir := t.TempDir()
	ov := filepath.Join(dir, "overrides.json")
	if err := os.WriteFile(ov, []byte(`{"app/models.Comment": {"type": "string", "description": "overridden"}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	err := run(context.Background(), "generate", []string{
		"-app", "../../testdata/fixtureapp", "-routes", "../../testdata/routes.fixture.json",
		"-overrides", ov, "-out", "-",
	}, &stdout, &stderr)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stdout.String(), `"description": "overridden"`) {
		t.Error("override not applied")
	}
}
