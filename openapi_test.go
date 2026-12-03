package openapi_test

import (
	"os"
	"path/filepath"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/laraveltest"

	openapi "github.com/Nermin314/lgo-openapi"
)

const doc = `{"openapi":"3.1.0","info":{"title":"Shop API","version":"1.0.0"},"paths":{}}`

func newApp(t testing.TB, opts openapi.Options, with ...laraveltest.Option) *laraveltest.Client {
	t.Helper()

	return laraveltest.New(t, laravel.Options{Packages: []laravel.Package{openapi.New(opts)}}, with...)
}

func TestServesReferenceAndDocument(t *testing.T) {
	client := newApp(t, openapi.Options{Spec: []byte(doc)})

	client.Get("/docs").AssertOK().
		AssertSee("<title>Shop API</title>").
		AssertSee("/vendor/lgo-openapi/scalar/standalone.js").
		AssertSee("showDeveloperTools")
	client.Get("/docs/openapi.json").AssertOK().
		AssertHeaderContains("Content-Type", "application/json").
		AssertJSONPath("info.title", "Shop API")
	client.Get("/vendor/lgo-openapi/scalar/standalone.js").AssertOK()
}

func TestCustomPathAndTitle(t *testing.T) {
	client := newApp(t, openapi.Options{Spec: []byte(doc), Path: "reference/", Title: "Internal"})

	client.Get("/reference").AssertOK().AssertSee("<title>Internal</title>").AssertSee("/reference/openapi.json")
	client.Get("/docs").AssertNotFound()
}

func TestHiddenInProductionUnlessPublic(t *testing.T) {
	prod := laraveltest.Env(map[string]string{"APP_ENV": "production", "APP_URL": "http://example.com"})

	newApp(t, openapi.Options{Spec: []byte(doc)}, prod).Get("/docs").AssertNotFound()
	newApp(t, openapi.Options{Spec: []byte(doc), Public: true}, prod).Get("/docs").AssertOK()
}

func TestReadsFileWhenNotEmbedded(t *testing.T) {
	file := filepath.Join(t.TempDir(), "openapi.json")
	client := newApp(t, openapi.Options{File: file})

	client.Get("/docs").AssertOK().AssertSee("No API document yet")
	client.Get("/docs/openapi.json").AssertNotFound()

	if err := os.WriteFile(file, []byte(doc), 0o644); err != nil {
		t.Fatal(err)
	}
	client.Get("/docs/openapi.json").AssertOK().AssertJSONPath("info.title", "Shop API")
}
