package generate

import (
	"encoding/json"
	"os"
	"reflect"
	"slices"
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

// TestFixtureGolden checks the Phase 1 fields (paths, methods, operation ids,
// tags, summaries, path parameter names) against the hand-written target
// spec. Later phases widen what is compared.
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

	if got, want := phase1(res.Doc), phase1(&golden); !reflect.DeepEqual(got, want) {
		gj, _ := json.MarshalIndent(got, "", "  ")
		wj, _ := json.MarshalIndent(want, "", "  ")
		t.Errorf("phase 1 view differs\n--- got\n%s\n--- want\n%s", gj, wj)
	}
}

type opView struct {
	ID, Summary, Handler string
	Tags, PathParams     []string
}

type docView struct {
	Tags []string
	Ops  map[string]opView // "get /api/posts"
}

func phase1(d *spec.Document) docView {
	v := docView{Ops: map[string]opView{}}
	for _, t := range d.Tags {
		v.Tags = append(v.Tags, t.Name)
	}
	for p, item := range d.Paths {
		for m, op := range item.Operations() {
			var params []string
			for _, prm := range op.Parameters {
				if prm.In == "path" {
					params = append(params, prm.Name)
				}
			}
			v.Ops[m+" "+p] = opView{ID: op.OperationID, Summary: op.Summary, Handler: op.Handler, Tags: op.Tags, PathParams: params}
		}
	}

	return v
}
