// Package routes reads a Laravel Go application's route table.
//
// The framework gives packages no access to the router, so the table comes
// from the application's own `route:list --json` command.
package routes

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os/exec"
	"strings"
)

// Route is one entry of `route:list --json`.
type Route struct {
	Domain     string   `json:"domain"`
	Methods    []string `json:"methods"`
	URI        string   `json:"uri"`
	Name       string   `json:"name"`
	Handler    string   `json:"handler"`
	Middleware []string `json:"middleware"`
}

// Parse decodes the JSON printed by `route:list --json`.
func Parse(r io.Reader) ([]Route, error) {
	var list []Route
	if err := json.NewDecoder(r).Decode(&list); err != nil {
		return nil, fmt.Errorf("routes: decode route:list output: %w", err)
	}

	return list, nil
}

// Load runs `go run . route:list --json` in appDir and parses the result.
func Load(ctx context.Context, appDir string) ([]Route, error) {
	cmd := exec.CommandContext(ctx, "go", "run", ".", "route:list", "--json")
	cmd.Dir = appDir
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("routes: route:list in %s: %w\n%s", appDir, err, strings.TrimSpace(stderr.String()))
	}

	return Parse(&stdout)
}
