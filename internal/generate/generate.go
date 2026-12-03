// Package generate builds an OpenAPI document from a Laravel Go
// application's routes and source.
package generate

import (
	"fmt"
	"path"
	"regexp"
	"sort"
	"strings"

	"github.com/Nermin314/lgo-openapi/internal/analyze"
	"github.com/Nermin314/lgo-openapi/internal/routes"
	"github.com/Nermin314/lgo-openapi/internal/schema"
	"github.com/Nermin314/lgo-openapi/internal/source"
	"github.com/Nermin314/lgo-openapi/internal/spec"
)

// Options control what the document covers and how it is labelled.
type Options struct {
	Title       string
	Version     string
	Description string
	Servers     []string
	// Include lists path globs to document; "*" matches any characters,
	// slashes included. Empty means DefaultInclude.
	Include []string
	// Exclude lists path globs to leave out, applied after Include.
	Exclude []string
	// SessionCookie names the session cookie for routes behind
	// auth.Authenticate. Empty means "laravel_session".
	SessionCookie string
}

// DefaultInclude documents the API route group.
var DefaultInclude = []string{"/api/*"}

// Result is a generated document plus notes on what couldn't be resolved.
type Result struct {
	Doc   *spec.Document
	Notes []string
}

// Build turns the route table into an OpenAPI document. prog may be nil, in
// which case only paths, ids and parameters names are produced.
func Build(list []routes.Route, prog *source.Program, opts Options) Result {
	if opts.Title == "" {
		opts.Title = "API"
	}
	if opts.Version == "" {
		opts.Version = "0.1.0"
	}
	if opts.SessionCookie == "" {
		opts.SessionCookie = "laravel_session"
	}
	include := opts.Include
	if len(include) == 0 {
		include = DefaultInclude
	}

	b := &builder{
		prog: prog, opts: opts, reg: schema.NewRegistry(prog),
		ids: map[string]int{}, tagIndex: map[string]int{},
		responses: map[string]*spec.Response{}, schemes: map[string]*spec.SecurityScheme{},
	}
	if prog != nil {
		b.guards = analyze.Guards(prog)
		b.constraints = analyze.Constraints(prog)
	}
	doc := &spec.Document{
		OpenAPI: spec.Version,
		Info:    spec.Info{Title: opts.Title, Version: opts.Version, Description: opts.Description},
		Paths:   map[string]*spec.PathItem{},
	}
	for _, url := range opts.Servers {
		doc.Servers = append(doc.Servers, spec.Server{URL: url})
	}

	for _, r := range list {
		if !matchAny(include, r.URI) || matchAny(opts.Exclude, r.URI) {
			continue
		}
		if isCatchAll(r.URI) {
			continue // fallbacks such as /api/{fallback...}
		}
		methods := documentedMethods(r.Methods)
		if len(methods) == 0 {
			b.note("%s: answers every method; skipped", r.URI)
			continue
		}

		p, params := convertURI(r.URI)
		for _, m := range methods {
			op := b.operation(r, m, len(methods) > 1, params)
			if op == nil {
				continue
			}
			item := doc.Paths[p]
			if item == nil {
				item = &spec.PathItem{}
				doc.Paths[p] = item
			}
			item.Set(m, op)
		}
	}
	doc.Tags = b.tags
	doc.Components = b.components()

	return Result{Doc: doc, Notes: b.notes}
}

type builder struct {
	prog        *source.Program
	opts        Options
	reg         *schema.Registry
	guards      []analyze.Guard
	constraints map[string]map[string]analyze.Constraint
	ids         map[string]int
	tags        []spec.Tag
	tagIndex    map[string]int
	responses   map[string]*spec.Response
	schemes     map[string]*spec.SecurityScheme
	notes       []string
}

func (b *builder) note(format string, args ...any) {
	b.notes = append(b.notes, fmt.Sprintf(format, args...))
}

func (b *builder) operation(r routes.Route, method string, multi bool, pathParams []spec.Parameter) *spec.Operation {
	sym := source.ParseSymbol(r.Handler)
	if b.prog != nil {
		sym = b.prog.Symbol(r.Handler)
	}
	op := &spec.Operation{Handler: r.Handler}
	where := method + " " + r.URI

	pkgName := path.Base(sym.Package)
	var h *analyze.Handler
	if b.prog != nil {
		if name := b.prog.PackageName(sym.Package); name != "" {
			pkgName = name
		}
		if fd, pkg := b.prog.FuncIn(sym); fd != nil && sym.Kind != source.Closure {
			op.Summary, op.Description = docSummary(sym.Name, fd.Doc.Text())
			if op.Summary == "" {
				b.note("%s: %s has no doc comment", where, r.Handler)
			}
			h = analyze.Analyze(b.prog, fd, pkg)
			for _, n := range h.Notes {
				b.note("%s: %s", where, n)
			}
			if h.Inertia {
				b.note("%s: renders an Inertia page; left out of the API document", where)
				return nil
			}
		} else {
			b.note("%s: handler %s not found in the application source", where, r.Handler)
		}
	}
	if sym.Kind != source.Unknown {
		op.Tags = []string{b.tag(sym.Package, pkgName)}
	}

	id := r.Name
	if id == "" {
		id = derivedID(sym, pkgName)
	}
	if multi {
		id += "." + strings.ToLower(method)
	}
	op.OperationID = b.unique(id)

	op.Parameters = b.pathParams(pathParams, r.URI, sym.Package+"."+sym.Name, h)
	if h != nil {
		op.Parameters = append(op.Parameters, b.queryParams(h)...)
		if h.Body != nil {
			op.RequestBody = &spec.RequestBody{Required: true, Content: map[string]spec.MediaType{
				"application/json": {Schema: b.reg.For(deref(h.Body), schema.Input)},
			}}
		}
	}
	op.Security = b.security(r, where)
	op.Responses = b.operationResponses(h, op.Security != nil, where)

	return op
}

// tag returns the tag for a handler package, registering it on first use so
// tags keep the order their routes were declared in.
func (b *builder) tag(pkgPath, pkgName string) string {
	name := tagName(pkgName)
	if _, ok := b.tagIndex[name]; ok {
		return name
	}
	t := spec.Tag{Name: name}
	if b.prog != nil {
		t.Description = packageBlurb(pkgPath, pkgName, b.prog.PackageDoc(pkgPath))
	}
	b.tagIndex[name] = len(b.tags)
	b.tags = append(b.tags, t)

	return name
}

func (b *builder) unique(id string) string {
	b.ids[id]++
	if n := b.ids[id]; n > 1 {
		return fmt.Sprintf("%s_%d", id, n)
	}

	return id
}

func (b *builder) components() *spec.Components {
	c := &spec.Components{}
	if len(b.reg.Components) > 0 {
		c.Schemas = b.reg.Components
	}
	if len(b.responses) > 0 {
		c.Responses = b.responses
	}
	if len(b.schemes) > 0 {
		c.SecuritySchemes = b.schemes
	}
	if c.Schemas == nil && c.Responses == nil && c.SecuritySchemes == nil {
		return nil
	}

	return c
}

var paramPattern = regexp.MustCompile(`\{([A-Za-z_][A-Za-z0-9_]*)(?::([A-Za-z_][A-Za-z0-9_]*))?(\.\.\.)?\}`)

// convertURI turns a Laravel Go route pattern into an OpenAPI path and its
// path parameters: "/posts/{post:slug}" becomes "/posts/{post}" with a
// "post" parameter that notes the binding column.
func convertURI(uri string) (string, []spec.Parameter) {
	var params []spec.Parameter
	p := paramPattern.ReplaceAllStringFunc(uri, func(m string) string {
		g := paramPattern.FindStringSubmatch(m)
		name, field, rest := g[1], g[2], g[3] != ""
		param := spec.Parameter{Name: name, In: "path", Required: true, Schema: &spec.Schema{Type: spec.Types{"string"}}}
		switch {
		case field != "":
			param.Description = fmt.Sprintf("%s `%s` (route `{%s:%s}`).", upperFirst(name), field, name, field)
		case rest:
			param.Description = "The rest of the path; may contain slashes."
		}
		params = append(params, param)

		return "{" + name + "}"
	})

	return p, params
}

// bindingField returns the column a URI binds a parameter by ("slug" for
// {post:slug}), or "".
func bindingField(uri, param string) string {
	for _, g := range paramPattern.FindAllStringSubmatch(uri, -1) {
		if g[1] == param {
			return g[2]
		}
	}

	return ""
}

func isCatchAll(uri string) bool {
	return strings.HasSuffix(uri, "...}") && strings.Contains(uri, "{fallback")
}

// documentedMethods drops HEAD, which OpenAPI implies for GET routes.
func documentedMethods(methods []string) []string {
	var out []string
	for _, m := range methods {
		if m != "HEAD" {
			out = append(out, m)
		}
	}

	return out
}

func derivedID(sym source.Symbol, pkgName string) string {
	if sym.Kind == source.Unknown {
		return strings.ReplaceAll(strings.TrimSpace(sym.Raw), " ", "_")
	}
	name := lowerFirst(sym.Name)
	if sym.Recv != "" {
		name = lowerFirst(sym.Recv) + "." + name
	}
	if pkgName == "routes" {
		return name
	}

	return pkgName + "." + name
}

// tagName names the tag for a handler package. Handlers written straight in
// the routes package go under "General".
func tagName(pkgName string) string {
	if pkgName == "routes" || pkgName == "" {
		return "General"
	}

	return upperFirst(pkgName)
}

func matchAny(globs []string, s string) bool {
	for _, g := range globs {
		if globMatch(g, s) {
			return true
		}
	}

	return false
}

func globMatch(glob, s string) bool {
	re := "^" + strings.ReplaceAll(regexp.QuoteMeta(glob), `\*`, ".*") + "$"
	ok, _ := regexp.MatchString(re, s)

	return ok
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	return keys
}
