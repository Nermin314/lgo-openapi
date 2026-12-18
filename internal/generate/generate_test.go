package generate

import (
	"encoding/json"
	"maps"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/Nermin314/lgo-openapi/internal/routes"
	"github.com/Nermin314/lgo-openapi/internal/source"
	"github.com/Nermin314/lgo-openapi/internal/spec"
)

func TestConvertURI(t *testing.T) {
	tests := []struct {
		uri, path string
		params    []string
	}{
		{"/api/posts", "/api/posts", nil},
		{"/api/posts/{post}", "/api/posts/{post}", []string{"post"}},
		{"/api/posts/{post:slug}", "/api/posts/{post}", []string{"post"}},
		{"/api/teams/{team}/posts/{post:slug}", "/api/teams/{team}/posts/{post}", []string{"team", "post"}},
		{"/files/{path...}", "/files/{path}", []string{"path"}},
	}
	for _, tt := range tests {
		p, params := convertURI(tt.uri)
		var names []string
		for _, prm := range params {
			names = append(names, prm.Name)
			if prm.In != "path" || !prm.Required {
				t.Errorf("%s: param %s must be a required path param", tt.uri, prm.Name)
			}
		}
		if p != tt.path || !slices.Equal(names, tt.params) {
			t.Errorf("convertURI(%q) = %q %v, want %q %v", tt.uri, p, names, tt.path, tt.params)
		}
	}
}

func TestDocSummary(t *testing.T) {
	tests := []struct{ name, doc, summary, desc string }{
		{"Index", "Index lists posts, newest first, 15 per page.\n", "Lists posts, newest first, 15 per page.", ""},
		{"Store", "Store creates a post. It needs a token.\n\nSlugs are unique.\n", "Creates a post.", "It needs a token.\n\nSlugs are unique."},
		{"Show", "Returns one post\nwith its comments.", "Returns one post with its comments.", ""},
		{"Show", "", "", ""},
	}
	for _, tt := range tests {
		s, d := docSummary(tt.name, tt.doc)
		if s != tt.summary || d != tt.desc {
			t.Errorf("docSummary(%q, %q) = %q, %q; want %q, %q", tt.name, tt.doc, s, d, tt.summary, tt.desc)
		}
	}
}

func TestFilters(t *testing.T) {
	list := []routes.Route{
		{Methods: []string{"GET", "HEAD"}, URI: "/api/posts", Handler: "app/handlers/posts.Index"},
		{Methods: []string{"GET", "HEAD"}, URI: "/api/internal/stats", Handler: "app/handlers/stats.Show"},
		{Methods: []string{"GET", "HEAD"}, URI: "/", Handler: "app/handlers/welcome.Show"},
		{Methods: []string{}, URI: "/api/{fallback...}", Handler: "go.laravel.com.notFound"},
		{Methods: []string{"GET", "POST"}, URI: "/api/search", Handler: "app/handlers/search.Run"},
	}
	doc := Build(list, nil, Options{Exclude: []string{"/api/internal/*"}}).Doc
	var got []string
	for p := range doc.Paths {
		got = append(got, p)
	}
	slices.Sort(got)
	if want := []string{"/api/posts", "/api/search"}; !slices.Equal(got, want) {
		t.Fatalf("paths = %v, want %v", got, want)
	}
	if doc.Paths["/api/posts"].Get == nil || len(doc.Paths["/api/posts"].Operations()) != 1 {
		t.Error("GET|HEAD should give exactly one get operation")
	}
	s := doc.Paths["/api/search"]
	if s.Get.OperationID != "search.run.get" || s.Post.OperationID != "search.run.post" {
		t.Errorf("multi-method ids = %q, %q", s.Get.OperationID, s.Post.OperationID)
	}
}

// TestFixtureGolden checks the fields the generator owns so far against the
// hand-written target spec: paths, ids, tags, summaries, parameter types,
// request bodies, responses and security. Schema constraints from Rules()
// (Phase 4) and component bodies (Phase 3) are compared by later tests.
func TestFixtureGolden(t *testing.T) {
	f, err := os.Open("../../testdata/routes.fixture.json")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	list, err := routes.Parse(f)
	if err != nil {
		t.Fatal(err)
	}
	prog, err := source.Load("../../testdata/fixtureapp")
	if err != nil {
		t.Fatal(err)
	}
	res := Build(list, prog, Options{Title: "Fixture API"})
	if len(res.Notes) > 0 {
		t.Errorf("unexpected notes: %v", res.Notes)
	}

	var golden spec.Document
	raw, err := os.ReadFile("../../testdata/golden/openapi.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &golden); err != nil {
		t.Fatal(err)
	}

	got, want := view(res.Doc), view(&golden)
	for k, w := range want.Ops {
		if g, ok := got.Ops[k]; !ok {
			t.Errorf("%s: missing", k)
		} else if !reflect.DeepEqual(g, w) {
			gj, _ := json.MarshalIndent(g, "", "  ")
			wj, _ := json.MarshalIndent(w, "", "  ")
			t.Errorf("%s differs\n--- got\n%s\n--- want\n%s", k, gj, wj)
		}
	}
	for k := range got.Ops {
		if _, ok := want.Ops[k]; !ok {
			t.Errorf("%s: not in golden", k)
		}
	}
	if !slices.Equal(got.Tags, want.Tags) {
		t.Errorf("tags = %v, want %v", got.Tags, want.Tags)
	}
	if !reflect.DeepEqual(got.Schemes, want.Schemes) {
		t.Errorf("security schemes = %v, want %v", got.Schemes, want.Schemes)
	}
	if !reflect.DeepEqual(got.Responses, want.Responses) {
		t.Errorf("shared responses = %v, want %v", got.Responses, want.Responses)
	}
}

type paramView struct {
	Name, In, Type, Format, Description string
	Required                            bool
}

type opView struct {
	ID, Summary, Handler string
	Tags                 []string
	Params               []paramView
	Body                 string
	Responses            map[string]string // status → $ref or schema
	Security             []map[string][]string
}

type docView struct {
	Tags      []string
	Ops       map[string]opView // "get /api/posts"
	Schemes   map[string]spec.SecurityScheme
	Responses map[string]string
}

func view(d *spec.Document) docView {
	v := docView{Ops: map[string]opView{}, Schemes: map[string]spec.SecurityScheme{}, Responses: map[string]string{}}
	for _, t := range d.Tags {
		v.Tags = append(v.Tags, t.Name)
	}
	if c := d.Components; c != nil {
		for k, s := range c.SecuritySchemes {
			v.Schemes[k] = *s
		}
		for k, r := range c.Responses {
			b, _ := json.Marshal(r)
			v.Responses[k] = string(b)
		}
	}
	for p, item := range d.Paths {
		for m, op := range item.Operations() {
			o := opView{ID: op.OperationID, Summary: op.Summary, Handler: op.Handler, Tags: op.Tags, Security: op.Security, Responses: map[string]string{}}
			for _, prm := range op.Parameters {
				pv := paramView{Name: prm.Name, In: prm.In, Required: prm.Required}
				if prm.Schema != nil {
					pv.Type, pv.Format = strings.Join(prm.Schema.Type, "|"), prm.Schema.Format
				}
				if prm.In == "path" {
					pv.Description = prm.Description
				}
				o.Params = append(o.Params, pv)
			}
			if op.RequestBody != nil {
				o.Body = refOrJSON(op.RequestBody.Content["application/json"].Schema)
			}
			for code, r := range op.Responses {
				switch {
				case r.Ref != "":
					o.Responses[code] = r.Ref
				case r.Content != nil:
					o.Responses[code] = r.Description + " " + refOrJSON(r.Content["application/json"].Schema)
				default:
					o.Responses[code] = r.Description
				}
			}
			v.Ops[m+" "+p] = o
		}
	}

	return v
}

// refOrJSON prints a schema's $ref, or "inline" for schemas that Phase 3
// fills in (their body is compared there).
func refOrJSON(s *spec.Schema) string {
	if s == nil {
		return ""
	}
	if s.Ref != "" {
		return s.Ref
	}

	return "inline:" + strings.Join(s.Type, "|")
}

// TestFixtureSchemas compares component schemas with the golden spec.
// Response-side schemas must match exactly; request bodies are compared on
// property names and types here, and on their constraints in the Phase 4
// rules test.
func TestFixtureSchemas(t *testing.T) {
	got, golden := fixtureDoc(t)
	inputs := map[string]bool{"NewPost": true, "EditPost": true, "NewComment": true}
	for name, want := range golden.Components.Schemas {
		g := got.Components.Schemas[name]
		if g == nil {
			t.Errorf("schema %s missing", name)
			continue
		}
		if inputs[name] {
			if gs, ws := shape(g), shape(want); gs != ws {
				t.Errorf("schema %s shape\n got: %s\nwant: %s", name, gs, ws)
			}
			continue
		}
		if gj, wj := canon(g), canon(want); gj != wj {
			t.Errorf("schema %s\n got: %s\nwant: %s", name, gj, wj)
		}
	}
	for name := range got.Components.Schemas {
		if golden.Components.Schemas[name] == nil {
			t.Errorf("schema %s not in golden", name)
		}
	}
	v := got.Paths["/api/version"].Get.Responses["200"].Content["application/json"].Schema
	w := golden.Paths["/api/version"].Get.Responses["200"].Content["application/json"].Schema
	if canon(v) != canon(w) {
		t.Errorf("map literal response\n got: %s\nwant: %s", canon(v), canon(w))
	}
}

func fixtureDoc(t *testing.T) (*spec.Document, *spec.Document) {
	t.Helper()
	f, err := os.Open("../../testdata/routes.fixture.json")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	list, err := routes.Parse(f)
	if err != nil {
		t.Fatal(err)
	}
	prog, err := source.Load("../../testdata/fixtureapp")
	if err != nil {
		t.Fatal(err)
	}
	var golden spec.Document
	raw, err := os.ReadFile("../../testdata/golden/openapi.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &golden); err != nil {
		t.Fatal(err)
	}

	return Build(list, prog, Options{Title: "Fixture API", Servers: []string{"http://localhost:8000"}}).Doc, &golden
}

func canon(s *spec.Schema) string {
	b, _ := json.Marshal(s)

	return string(b)
}

// shape prints a schema's property names and types, in order.
func shape(s *spec.Schema) string {
	var parts []string
	for _, k := range s.Properties.Keys() {
		parts = append(parts, k+":"+strings.Join(s.Properties.Get(k).Type, "|"))
	}

	return strings.Join(parts, " ")
}

// TestFixtureExact is the end goal: the generated document equals the
// hand-written target byte for byte (after canonical encoding).
func TestFixtureExact(t *testing.T) {
	got, golden := fixtureDoc(t)
	g, _ := json.MarshalIndent(got, "", "  ")
	w, _ := json.MarshalIndent(golden, "", "  ")
	// Examples decode as maps, which re-encode with sorted keys: compare
	// both sides after the same round trip.
	var gotRT spec.Document
	if err := json.Unmarshal(g, &gotRT); err != nil {
		t.Fatal(err)
	}
	if rt, _ := json.MarshalIndent(&gotRT, "", "  "); string(rt) != string(w) {
		if os.Getenv("LGO_UPDATE_GOLDEN") == "1" {
			if err := os.WriteFile("../../testdata/golden/openapi.json", append(g, '\n'), 0o644); err != nil {
				t.Fatal(err)
			}
			t.Log("updated testdata/golden/openapi.json; review the diff before committing")
			return
		}
		t.Errorf("generated document differs from testdata/golden/openapi.json (review, then rerun with LGO_UPDATE_GOLDEN=1)")
	}
}

// Rules passed inline to r.ValidateInto (framework v0.2.0+) constrain the
// body of that one operation.
func TestInlineRules(t *testing.T) {
	prog, err := source.Load("../../testdata/fixtureapp")
	if err != nil {
		t.Fatal(err)
	}
	list := []routes.Route{
		{Methods: []string{"PATCH"}, URI: "/api/reports/{report}/title", Handler: "app/handlers/api/reports.Rename"},
		{Methods: []string{"PUT"}, URI: "/api/reports/{report}/title", Handler: "app/handlers/api/reports.Retitle"},
	}
	res := Build(list, prog, Options{})
	if len(res.Notes) > 0 {
		t.Errorf("unexpected notes: %v", res.Notes)
	}
	item := res.Doc.Paths["/api/reports/{report}/title"]
	for method, op := range map[string]*spec.Operation{"PATCH": item.Patch, "PUT": item.Put} {
		if op == nil || op.RequestBody == nil {
			t.Fatalf("%s: no request body", method)
		}
		s := op.RequestBody.Content["application/json"].Schema
		if s.Ref != "" {
			t.Fatalf("%s: body is %s, want an inline schema", method, s.Ref)
		}
		if !slices.Equal(s.Required, []string{"title"}) {
			t.Errorf("%s: required = %v, want [title]", method, s.Required)
		}
		title := s.Properties.Get("title")
		if title == nil {
			t.Fatalf("%s: no title property", method)
		}
		switch method {
		case "PATCH":
			if title.MaxLength == nil || *title.MaxLength != 255 {
				t.Errorf("PATCH: title = %s, want maxLength 255", canon(title))
			}
		case "PUT": // the inline rules replace retitle.Rules() and its Max(10)
			if title.MaxLength != nil {
				t.Errorf("PUT: title = %s, want no maxLength", canon(title))
			}
		}
	}
}

// TestGuardChain documents a route behind
// auth.Via(AdminHeader).Or(AdminQuery).OrSession().Optional(), which route:list
// prints as auth.RequestGuard[app/models.Admin] (Laravel Go v0.4.0).
func TestGuardChain(t *testing.T) {
	prog, err := source.Load("../../testdata/fixtureapp")
	if err != nil {
		t.Fatal(err)
	}
	list := []routes.Route{{
		Methods: []string{"GET"}, URI: "/api/posts", Handler: "app/handlers/api/posts.Index",
		Middleware: []string{"go.laravel.com/auth.RequestGuard[app/models.Admin]"},
	}}
	res := Build(list, prog, Options{})
	op := res.Doc.Paths["/api/posts"].Get
	var got []string
	for _, req := range op.Security {
		names := slices.Sorted(maps.Keys(req))
		got = append(got, "{"+strings.Join(names, ",")+"}")
	}
	if want := []string{"{apiKeyHeader}", "{apiKeyQuery}", "{sessionCookie}", "{}"}; !slices.Equal(got, want) {
		t.Errorf("security = %v, want %v", got, want)
	}
	if _, ok := op.Responses["401"]; ok {
		t.Error("guests are let through, so there is no 401")
	}
}
