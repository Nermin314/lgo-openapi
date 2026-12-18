package analyze

import (
	"go/types"
	"slices"
	"testing"

	"github.com/Nermin314/lgo-openapi/internal/source"
)

var prog *source.Program

func load(t *testing.T) *source.Program {
	t.Helper()
	if prog == nil {
		p, err := source.Load("../../testdata/fixtureapp")
		if err != nil {
			t.Fatal(err)
		}
		prog = p
	}

	return prog
}

func analyzeHandler(t *testing.T, sym string) *Handler {
	t.Helper()
	p := load(t)
	fd, pkg := p.FuncIn(p.Symbol(sym))
	if fd == nil {
		t.Fatalf("%s not found", sym)
	}

	return Analyze(p, fd, pkg)
}

func name(t types.Type) string {
	if t == nil {
		return ""
	}
	return types.TypeString(t, func(p *types.Package) string { return p.Name() })
}

func TestAnalyzeUpdate(t *testing.T) {
	h := analyzeHandler(t, "app/handlers/api/posts.Update")
	if name(h.Body) != "posts.EditPost" || h.BodyKind != BodyValidated {
		t.Errorf("body = %s (%s)", name(h.Body), h.BodyKind)
	}
	if len(h.Bindings) != 1 || h.Bindings[0].Param != "post" || name(h.Bindings[0].Model) != "models.Post" {
		t.Errorf("bindings = %+v", h.Bindings)
	}
	var statuses []int
	for _, r := range h.Responses {
		statuses = append(statuses, r.Status)
	}
	slices.Sort(statuses)
	if !slices.Equal(statuses, []int{200, 403}) {
		t.Errorf("statuses = %v", statuses)
	}
	if len(h.Notes) > 0 {
		t.Errorf("notes = %v", h.Notes)
	}
}

func TestAnalyzeIndex(t *testing.T) {
	h := analyzeHandler(t, "app/handlers/api/posts.Index")
	if name(h.Query) != "posts.PostFilters" || h.PageParam != "page" || h.Body != nil {
		t.Errorf("query = %s, page = %q, body = %v", name(h.Query), h.PageParam, h.Body)
	}
	if len(h.Responses) != 1 || name(h.Responses[0].Type) != "*pagination.Paginator[models.Post]" {
		t.Errorf("responses = %+v", h.Responses)
	}
}

func TestAnalyzeBuilderFromRoute(t *testing.T) {
	h := analyzeHandler(t, "app/handlers/api/comments.Show")
	got := map[string]string{}
	for _, b := range h.Bindings {
		got[b.Param] = name(b.Model)
	}
	if got["post"] != "models.Post" || got["comment"] != "models.Comment" {
		t.Errorf("bindings = %v", got)
	}
}

func TestGuards(t *testing.T) {
	got := map[string]Guard{}
	for _, g := range Guards(load(t)) {
		got[g.Expr] = g
	}
	if len(got) != 3 {
		t.Fatalf("guards = %+v", got)
	}
	if g := got["apitokens.User"]; g.UserType != "app/models.User" || g.Scheme != "bearer" || g.Optional || g.Session {
		t.Errorf("User guard = %+v", g)
	}
	// auth.Via(AdminHeader).Or(AdminQuery).OrSession().Optional()
	for expr, want := range map[string]Guard{
		"AdminHeader": {Scheme: "header", Name: "X-Admin-Key"},
		"AdminQuery":  {Scheme: "query", Name: "api_key"},
	} {
		g := got[expr]
		if g.UserType != "app/models.Admin" || g.Scheme != want.Scheme || g.Name != want.Name || !g.Optional || !g.Session {
			t.Errorf("%s guard = %+v", expr, g)
		}
	}
}

func TestConstraints(t *testing.T) {
	c := Constraints(load(t))
	if got := c["app/handlers/api/comments.Show"]["comment"]; got.Kind != "Number" {
		t.Errorf("comment constraint = %+v (all: %v)", got, c)
	}
}

func TestAnalyzeFollowsRequestHelpers(t *testing.T) {
	h := analyzeHandler(t, "app/handlers/api/comments.Destroy")
	got := map[string]string{}
	for _, b := range h.Bindings {
		got[b.Param] = name(b.Model)
	}
	if got["post"] != "models.Post" || got["comment"] != "models.Comment" {
		t.Errorf("bindings found through find(r) = %v", got)
	}
	if len(h.Responses) != 1 || h.Responses[0].Status != 204 {
		t.Errorf("responses = %+v (the helper's return values aren't responses)", h.Responses)
	}
}

func TestAnalyzePathIntTypesTheParameter(t *testing.T) {
	h := analyzeHandler(t, "app/handlers/api/reports.Show")
	if !slices.Contains(h.IntParams, "report") {
		t.Errorf("int params = %v, want report (read with r.PathInt)", h.IntParams)
	}
}

func TestAnalyzeResponseHeaders(t *testing.T) {
	h := analyzeHandler(t, "app/handlers/api/reports.Store")
	if len(h.Responses) != 1 || h.Responses[0].Status != 202 || !slices.Equal(h.Responses[0].Headers, []string{"Location"}) {
		t.Errorf("responses = %+v, want one 202 with a Location header", h.Responses)
	}
}

func TestAnalyzeValidateIntoWithInlineRules(t *testing.T) {
	for sym, want := range map[string]string{
		"app/handlers/api/reports.Rename":  "struct{Title string \"json:\\\"title\\\"\"}",
		"app/handlers/api/reports.Retitle": "reports.retitle",
	} {
		h := analyzeHandler(t, sym)
		if name(h.Body) != want || h.BodyKind != BodyValidated {
			t.Errorf("%s: body = %s (%s), want %s (validated)", sym, name(h.Body), h.BodyKind, want)
		}
	}
}
