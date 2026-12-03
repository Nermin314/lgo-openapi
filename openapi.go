// Package openapi serves a Laravel Go application's OpenAPI document and an
// interactive reference for it at /docs.
//
// Generate the document with the lgo-openapi command, embed it, and list the
// package in bootstrap/app.go:
//
//	//go:embed openapi.json
//	var spec []byte
//
//	Packages: []laravel.Package{openapi.New(openapi.Options{Spec: spec})},
package openapi

import (
	"embed"
	"encoding/json"
	"fmt"
	"html/template"
	"io/fs"
	"net/http"
	"os"
	"strings"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/routing"
	"go.laravel.com/view"
	"go.laravel.com/web"
)

// namespace is where the package's assets are served: /vendor/lgo-openapi/.
const namespace = "lgo-openapi"

//go:embed assets
var assets embed.FS

// Options configure the docs.
type Options struct {
	// Spec is the generated document, usually embedded with //go:embed.
	Spec []byte
	// File is read on every request when Spec is nil, so a regenerated
	// document shows up without a restart. Default "openapi.json", relative to
	// the application's working directory.
	File string
	// Path is where the reference is served. Default "/docs"; the document is
	// served at Path + "/openapi.json".
	Path string
	// Title is the page title. Default: the document's info.title.
	Title string
	// Public serves the docs in production too. By default they are left out
	// when APP_ENV is production.
	Public bool
	// Middleware runs before the docs routes, for example to require a login.
	Middleware []web.Middleware
	// Scalar is extra Scalar configuration merged over the defaults; see
	// https://github.com/scalar/scalar for the options.
	Scalar map[string]any
}

// Docs is the package value applications install.
type Docs struct {
	opts Options
}

// New returns the docs package.
func New(opts Options) *Docs {
	if opts.Path == "" {
		opts.Path = "/docs"
	}
	opts.Path = "/" + strings.Trim(opts.Path, "/")
	if opts.File == "" {
		opts.File = "openapi.json"
	}

	return &Docs{opts: opts}
}

// Register installs the docs routes and assets.
func (d *Docs) Register(app *laravel.Registrar) error {
	if d.opts.Spec != nil && !json.Valid(d.opts.Spec) {
		return fmt.Errorf("lgo-openapi: Options.Spec is not valid JSON")
	}
	files, err := fs.Sub(assets, "assets")
	if err != nil {
		return err
	}
	app.Assets(namespace, files)
	app.Bare(func(route *routing.Router, cfg *config.Config) {
		if cfg.App.Env == config.Production && !d.opts.Public {
			return
		}
		route.Middleware(d.opts.Middleware...).Group(func(route *routing.Router) {
			route.Get(d.opts.Path, d.page).Name("lgo-openapi.docs")
			route.Get(d.opts.Path+"/openapi.json", d.document).Name("lgo-openapi.document")
		})
	})

	return nil
}

// document answers with the OpenAPI document.
func (d *Docs) document(r *web.Request) *web.Response {
	spec, err := d.spec()
	if err != nil {
		return web.Abortf(http.StatusNotFound, "%s", err.Error())
	}

	return web.Text(string(spec)).
		WithHeader("Content-Type", "application/json").
		WithHeader("Cache-Control", "no-cache")
}

// page answers with the Scalar reference.
func (d *Docs) page(r *web.Request) *web.Response {
	spec, err := d.spec()
	if err != nil {
		return web.HTML(missingPage(err))
	}
	title := d.opts.Title
	if title == "" {
		var doc struct {
			Info struct{ Title string } `json:"info"`
		}
		_ = json.Unmarshal(spec, &doc)
		title = doc.Info.Title
	}
	cfg := map[string]any{
		"url":                d.opts.Path + "/openapi.json",
		"showDeveloperTools": "never",
		"agent":              map[string]any{"disabled": true},
		"metaData":           map[string]any{"title": title},
		"withDefaultFonts":   false,
	}
	for k, v := range d.opts.Scalar {
		cfg[k] = v
	}
	cfgJSON, err := json.Marshal(cfg)
	if err != nil {
		return web.Fail(err)
	}
	var b strings.Builder
	err = pageTemplate.Execute(&b, map[string]any{
		"Title":  title,
		"Config": string(cfgJSON),
		"Script": view.VendorAsset(r, namespace, "scalar/standalone.js"),
	})
	if err != nil {
		return web.Fail(err)
	}

	return web.HTML(b.String())
}

func (d *Docs) spec() ([]byte, error) {
	if d.opts.Spec != nil {
		return d.opts.Spec, nil
	}
	b, err := os.ReadFile(d.opts.File)
	if err != nil {
		return nil, fmt.Errorf("no OpenAPI document at %s: run `go tool lgo-openapi generate`", d.opts.File)
	}

	return b, nil
}

var pageTemplate = template.Must(template.New("docs").Parse(`<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>{{.Title}}</title>
</head>
<body>
<script id="api-reference" data-configuration="{{.Config}}"></script>
<script src="{{.Script}}"></script>
</body>
</html>
`))

func missingPage(err error) string {
	return `<!doctype html><meta charset="utf-8"><title>API docs</title>
<body style="font:16px/1.5 system-ui,sans-serif;max-width:40rem;margin:4rem auto;padding:0 1rem">
<h1>No API document yet</h1><p>` + template.HTMLEscapeString(err.Error()) + `</p></body>`
}
