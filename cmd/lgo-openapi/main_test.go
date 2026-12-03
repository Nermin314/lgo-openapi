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
	err := run(context.Background(), []string{
		"-app", "../../testdata/fixtureapp",
		"-routes", "../../testdata/routes.fixture.json",
		"-title", "Fixture API", "-server", "http://localhost:8000",
		"-out", out,
	}, &stdout, &stderr)
	if err != nil {
		t.Fatalf("run: %v\n%s", err, stderr.String())
	}
	if !strings.Contains(stderr.String(), "5 paths, 8 operations") {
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
