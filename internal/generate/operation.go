package generate

import (
	"fmt"
	"go/types"
	"net/http"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/Nermin314/lgo-openapi/internal/analyze"
	"github.com/Nermin314/lgo-openapi/internal/routes"
	"github.com/Nermin314/lgo-openapi/internal/rules"
	"github.com/Nermin314/lgo-openapi/internal/schema"
	"github.com/Nermin314/lgo-openapi/internal/spec"
)

// pathParams types the URI's parameters from route model bindings, r.PathInt
// reads and .Where constraints.
func (b *builder) pathParams(params []spec.Parameter, uri, handler string, h *analyze.Handler) []spec.Parameter {
	out := make([]spec.Parameter, 0, len(params))
	for _, p := range params {
		p.Schema = &spec.Schema{Type: spec.Types{"string"}}
		if h != nil && slices.Contains(h.IntParams, p.Name) {
			p.Schema = &spec.Schema{Type: spec.Types{"integer"}, Format: "int64"}
		}
		if h != nil {
			for _, bnd := range h.Bindings {
				if bnd.Param != p.Name {
					continue
				}
				column := bindingField(uri, p.Name)
				explicit := column != ""
				if !explicit {
					column = "id"
				}
				if ft := fieldByColumn(bnd.Model, column); ft != nil {
					p.Schema = b.reg.For(deref(ft), schema.Output)
				}
				if !explicit {
					p.Description = fmt.Sprintf("%s ID (route model binding → `%s`).", upperFirst(p.Name), shortType(bnd.Model))
				}
			}
		}
		con, ok := b.constraints[handler][p.Name]
		if !ok {
			con, ok = b.constraints["*"][p.Name]
		}
		if ok {
			applyConstraint(p.Schema, con)
		}
		out = append(out, p)
	}

	return out
}

func applyConstraint(s *spec.Schema, c analyze.Constraint) {
	switch c.Kind {
	case "Number":
		if len(s.Type) == 1 && s.Type[0] == "string" {
			s.Type, s.Format = spec.Types{"integer"}, ""
		}
	case "UUID":
		s.Type, s.Format = spec.Types{"string"}, "uuid"
	case "ULID":
		s.Type, s.Pattern = spec.Types{"string"}, schema.ULIDPattern
	case "Alpha":
		s.Pattern = "^[A-Za-z]+$"
	case "AlphaNumeric":
		s.Pattern = "^[A-Za-z0-9]+$"
	case "Matches":
		s.Pattern = c.Pattern
	case "In":
		for _, v := range c.Values {
			s.Enum = append(s.Enum, v)
		}
	}
}

// queryParams lists the query string struct's fields, constrained by its
// Rules(), and the page parameter. It reports whether any field is required,
// which makes a failed check a 400.
func (b *builder) queryParams(h *analyze.Handler) ([]spec.Parameter, bool) {
	var out []spec.Parameter
	anyRequired := false
	seen := map[string]bool{}
	if st, ok := structOf(h.Query); ok {
		byGo := map[string][]rules.Rule{}
		if n, ok := deref(h.Query).(*types.Named); ok && b.prog != nil {
			fields, notes := rules.Parse(b.prog, n)
			for _, f := range fields {
				byGo[f.GoName] = f.Rules
			}
			for _, n := range notes {
				b.note("%s", n)
			}
		}
		for i := range st.NumFields() {
			f := st.Field(i)
			name, skip := jsonName(f, st.Tag(i))
			if skip {
				continue
			}
			seen[name] = true
			p := spec.Parameter{Name: name, In: "query", Schema: b.reg.For(f.Type(), schema.Input)}
			if rs := byGo[f.Name()]; len(rs) > 0 {
				c := *p.Schema
				res := rules.Apply(b.prog, &c, rs, name)
				p.Schema = &c
				if res.Required {
					p.Required, anyRequired = true, true
				} else {
					res.Notes = append(res.Notes, "An invalid value is ignored.")
				}
				p.Description = strings.Join(res.Notes, " ")
			}
			out = append(out, p)
		}
	}
	if h.PageParam != "" && !seen[h.PageParam] {
		one := 1.0
		out = append(out, spec.Parameter{Name: h.PageParam, In: "query", Schema: &spec.Schema{Type: spec.Types{"integer"}, Minimum: &one, Default: 1}})
	}

	return out, anyRequired
}

// Request guard middleware as route:list prints it: auth.RequestGuard[U]
// since Laravel Go v0.4.0, auth.via[U] before.
var guardPrefixes = []string{"go.laravel.com/auth.RequestGuard[", "go.laravel.com/auth.via["}

// security maps a route's auth middleware to security requirements. An empty
// requirement ({}) means guests are let through too.
func (b *builder) security(r routes.Route, where string) []map[string][]string {
	var reqs []map[string][]string
	for _, m := range r.Middleware {
		if user, ok := guardUser(m); ok {
			var matched []analyze.Guard
			for _, g := range b.guards {
				if g.UserType == user {
					matched = append(matched, g)
				}
			}
			if len(matched) > 1 {
				b.note("%s: %d auth.Via guards return %s; listing all of them as alternatives", where, len(matched), user)
			}
			var optional, session bool
			for _, g := range matched {
				optional, session = optional || g.Optional, session || g.Session
				name, scheme := guardScheme(g)
				if scheme == nil {
					b.note("%s: can't tell how guard %s reads credentials", where, g.Expr)
					continue
				}
				b.schemes[name] = scheme
				reqs = append(reqs, map[string][]string{name: {}})
			}
			if session {
				reqs = append(reqs, b.sessionCookie("The session cookie set by logging in (`auth.Via(...).OrSession()`)."))
			}
			if optional {
				reqs = append(reqs, map[string][]string{})
			}
			continue
		}
		if m == "go.laravel.com/auth.Authenticate" {
			reqs = append(reqs, b.sessionCookie("The session cookie set by logging in (`auth.Authenticate`)."))
		}
	}

	return reqs
}

// guardUser returns U from an auth.RequestGuard[U] middleware name.
func guardUser(m string) (string, bool) {
	for _, p := range guardPrefixes {
		if rest, ok := strings.CutPrefix(m, p); ok {
			return strings.TrimSuffix(rest, "]"), true
		}
	}

	return "", false
}

// sessionCookie registers the session cookie scheme, described by whichever
// middleware asks for it first, and returns a requirement for it.
func (b *builder) sessionCookie(desc string) map[string][]string {
	if b.schemes["sessionCookie"] == nil {
		b.schemes["sessionCookie"] = &spec.SecurityScheme{Type: "apiKey", In: "cookie", Name: b.opts.SessionCookie, Description: desc}
	}

	return map[string][]string{"sessionCookie": {}}
}

// requiresAuth reports whether reqs turn guests away: there is at least one
// requirement and none of them is empty.
func requiresAuth(reqs []map[string][]string) bool {
	return len(reqs) > 0 && !slices.ContainsFunc(reqs, func(r map[string][]string) bool { return len(r) == 0 })
}

func guardScheme(g analyze.Guard) (string, *spec.SecurityScheme) {
	reads := g.Reads
	if strings.HasPrefix(reads, "r.") {
		reads = "`" + reads + "`"
	}
	desc := fmt.Sprintf("Detected from `auth.Via(%s)`, whose guard reads %s.", g.Expr, reads)
	switch g.Scheme {
	case "bearer":
		return "bearerAuth", &spec.SecurityScheme{Type: "http", Scheme: "bearer", Description: desc}
	case "basic":
		return "basicAuth", &spec.SecurityScheme{Type: "http", Scheme: "basic", Description: desc}
	case "header":
		return "apiKeyHeader", &spec.SecurityScheme{Type: "apiKey", In: "header", Name: g.Name, Description: desc}
	case "query":
		return "apiKeyQuery", &spec.SecurityScheme{Type: "apiKey", In: "query", Name: g.Name, Description: desc}
	case "cookie":
		return "apiKeyCookie", &spec.SecurityScheme{Type: "apiKey", In: "cookie", Name: g.Name, Description: desc}
	}

	return "", nil
}

// operationResponses lists the success responses the handler returns and
// the error responses its request reads, bindings and auth imply.
func (b *builder) operationResponses(h *analyze.Handler, secured bool, where string) map[string]*spec.Response {
	if h == nil {
		return nil
	}
	out := map[string]*spec.Response{}
	for _, r := range h.Responses {
		if r.Error {
			b.errorResponse(out, r.Status)
			continue
		}
		key := strconv.Itoa(r.Status)
		if _, dup := out[key]; dup {
			continue
		}
		resp := &spec.Response{Description: http.StatusText(r.Status)}
		for _, name := range r.Headers {
			if resp.Headers == nil {
				resp.Headers = map[string]spec.Header{}
			}
			resp.Headers[name] = spec.Header{Description: headerDescriptions[name], Schema: &spec.Schema{Type: spec.Types{"string"}}}
		}
		switch {
		case len(r.Fields) > 0:
			obj := &spec.Schema{Type: spec.Types{"object"}, Properties: &spec.Props{}}
			for _, f := range r.Fields {
				obj.Properties.Set(f.Name, b.reg.For(f.Type, schema.Output))
				obj.Required = append(obj.Required, f.Name)
			}
			resp.Content = map[string]spec.MediaType{"application/json": {Schema: obj}}
		case r.Type != nil:
			resp.Content = map[string]spec.MediaType{"application/json": {Schema: b.reg.For(deref(r.Type), schema.Output)}}
		case r.ContentType != "":
			resp.Content = map[string]spec.MediaType{r.ContentType: {Schema: &spec.Schema{Type: spec.Types{"string"}}}}
		}
		out[key] = resp
	}
	if len(out) == 0 {
		b.note("%s: no success response found; documenting 200", where)
		out["200"] = &spec.Response{Description: http.StatusText(http.StatusOK)}
	}

	switch h.BodyKind {
	case analyze.BodyValidated:
		b.errorResponse(out, http.StatusBadRequest)
		b.errorResponse(out, http.StatusUnprocessableEntity)
	case analyze.BodyBound:
		b.errorResponse(out, http.StatusBadRequest)
	}
	if len(h.Bindings) > 0 {
		b.errorResponse(out, http.StatusNotFound)
	}
	if h.Authorizes {
		b.errorResponse(out, http.StatusForbidden)
	}
	if secured {
		b.errorResponse(out, http.StatusUnauthorized)
	}

	return out
}

// headerDescriptions explain well-known response headers.
var headerDescriptions = map[string]string{
	"Location":      "Where the created or accepted resource can be found.",
	"Retry-After":   "How long to wait before trying again.",
	"Cache-Control": "How the response may be cached.",
	"Etag":          "A version identifier for the response.",
}

// sharedResponses are the framework's error responses, registered once under
// components/responses.
var sharedResponses = map[int]struct{ name, desc, example string }{
	http.StatusBadRequest:          {"BadRequest", "Malformed JSON, or a required query parameter failed validation.", "The request body is not valid JSON."},
	http.StatusUnauthorized:        {"Unauthenticated", "Missing or invalid credentials.", "Unauthenticated."},
	http.StatusForbidden:           {"Forbidden", "The authenticated user may not do this.", "Forbidden"},
	http.StatusNotFound:            {"NotFound", "No model matched the route parameter.", ""},
	http.StatusUnprocessableEntity: {"ValidationError", "The input failed validation.", ""},
}

func (b *builder) errorResponse(out map[string]*spec.Response, status int) {
	key := strconv.Itoa(status)
	if _, ok := out[key]; ok {
		return
	}
	b.errorSchemas()
	shared, ok := sharedResponses[status]
	if !ok {
		out[key] = &spec.Response{Description: http.StatusText(status), Content: map[string]spec.MediaType{
			"application/json": {Schema: &spec.Schema{Ref: "#/components/schemas/Error"}},
		}}
		return
	}
	if _, ok := b.responses[shared.name]; !ok {
		schemaName := "Error"
		if status == http.StatusUnprocessableEntity {
			schemaName = "ValidationError"
		}
		mt := spec.MediaType{Schema: &spec.Schema{Ref: "#/components/schemas/" + schemaName}}
		if shared.example != "" {
			mt.Example = map[string]string{"message": shared.example}
		}
		b.responses[shared.name] = &spec.Response{Description: shared.desc, Content: map[string]spec.MediaType{"application/json": mt}}
	}
	out[key] = &spec.Response{Ref: "#/components/responses/" + shared.name}
}

func (b *builder) errorSchemas() {
	if _, ok := b.reg.Components["Error"]; ok {
		return
	}
	str := spec.Types{"string"}
	b.reg.Components["Error"] = &spec.Schema{
		Type:       spec.Types{"object"},
		Properties: spec.NewProps("message", &spec.Schema{Type: str}),
		Required:   []string{"message"},
	}
	b.reg.Components["ValidationError"] = &spec.Schema{
		Type: spec.Types{"object"},
		Properties: spec.NewProps(
			"message", &spec.Schema{Type: str, Examples: []any{"The title field must be between 3 and 255 characters. (and 2 more errors)"}},
			"errors", &spec.Schema{
				Type:                 spec.Types{"object"},
				AdditionalProperties: &spec.Schema{Type: spec.Types{"array"}, Items: &spec.Schema{Type: str}},
				Examples:             []any{map[string][]string{"title": {"The title field must be between 3 and 255 characters."}, "slug": {"The slug field is required."}}},
			},
		),
		Required: []string{"message", "errors"},
	}
}

// fieldByColumn finds the struct field of model t stored in column.
func fieldByColumn(t types.Type, column string) types.Type {
	st, ok := structOf(t)
	if !ok {
		return nil
	}
	for i := range st.NumFields() {
		f := st.Field(i)
		if !f.Exported() {
			continue
		}
		col := strings.Split(reflect.StructTag(st.Tag(i)).Get("db"), ",")[0]
		if col == "" {
			col = snake(f.Name())
		}
		if col == column {
			return f.Type()
		}
	}

	return nil
}

func deref(t types.Type) types.Type {
	if p, ok := t.(*types.Pointer); ok {
		return p.Elem()
	}

	return t
}

func structOf(t types.Type) (*types.Struct, bool) {
	if t == nil {
		return nil, false
	}
	if p, ok := t.(*types.Pointer); ok {
		t = p.Elem()
	}
	st, ok := t.Underlying().(*types.Struct)

	return st, ok
}

// jsonName returns a field's JSON name and whether encoding skips it.
func jsonName(f *types.Var, tag string) (string, bool) {
	if !f.Exported() {
		return "", true
	}
	name := strings.Split(reflect.StructTag(tag).Get("json"), ",")[0]
	switch name {
	case "-":
		return "", true
	case "":
		return f.Name(), false
	}

	return name, false
}

// shortType prints a named type as "models.Post".
func shortType(t types.Type) string {
	return types.TypeString(t, func(p *types.Package) string { return p.Name() })
}

// snake converts a Go field name to the framework's column name:
// "UserID" → "user_id", "PublishedAt" → "published_at".
func snake(s string) string {
	runes := []rune(s)
	var b strings.Builder
	for i, r := range runes {
		if unicode.IsUpper(r) {
			prevLower := i > 0 && unicode.IsLower(runes[i-1])
			nextLower := i+1 < len(runes) && unicode.IsLower(runes[i+1]) && i > 0 && unicode.IsUpper(runes[i-1])
			if prevLower || nextLower {
				b.WriteByte('_')
			}
			r = unicode.ToLower(r)
		}
		b.WriteRune(r)
	}

	return b.String()
}
