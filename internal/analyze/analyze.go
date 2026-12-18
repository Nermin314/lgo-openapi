// Package analyze reads a handler's body and reports what its OpenAPI
// operation needs: the request body and query types, bound route models, and
// the responses it can return.
package analyze

import (
	"fmt"
	"go/ast"
	"go/constant"
	"go/types"
	"net/http"
	"slices"

	"go.laravel.com/str"
	"golang.org/x/tools/go/packages"

	"github.com/Nermin314/lgo-openapi/internal/rules"
	"github.com/Nermin314/lgo-openapi/internal/source"
)

// Framework import paths.
const (
	webPkg     = "go.laravel.com/web"
	modelPkg   = "go.laravel.com/model"
	authPkg    = "go.laravel.com/auth"
	inertiaPkg = "go.laravel.com/inertia"
)

// Body kinds: how a handler reads its request body.
const (
	BodyValidated = "validated" // r.Validate: 400 malformed, 422 invalid
	BodyBound     = "bound"     // r.Bind / r.JSON: 400 malformed only
)

// Handler is what one handler's body tells us.
type Handler struct {
	Body       types.Type // request body type, or nil
	BodyKind   string
	BodyRules  []rules.Field // rule.Field arguments passed to r.ValidateInto
	Query      types.Type    // query string type, or nil
	Bindings   []Binding
	Responses  []Response // successes and errors the body itself returns
	PageParam  string     // query parameter read by r.Page / r.PageNamed
	IntParams  []string   // path parameters read with r.PathInt
	Authorizes bool       // calls auth.Authorize: 403
	Inertia    bool       // renders an Inertia page: not an API operation
	Notes      []string
}

// Field is one key of a map literal response body.
type Field struct {
	Name string
	Type types.Type
}

// Binding is a route model lookup: model.FromRoute[T](r, Param), or
// model.FromRoute[T](r) with Param inferred from T.
type Binding struct {
	Param string
	Model types.Type
}

// Response is one possible response.
type Response struct {
	Status      int
	Type        types.Type // JSON body type; nil for none
	Fields      []Field    // keys of a map literal body, such as map[string]string{"a": x}
	ContentType string     // "" means application/json when Type is set
	Error       bool       // framework error body {message}
	Headers     []string   // headers set with res.WithHeader, such as Location
}

// Analyze reads fd, declared in pkg.
func Analyze(prog *source.Program, fd *ast.FuncDecl, pkg *packages.Package) *Handler {
	h := &Handler{}
	a := &analyzer{prog: prog, h: h, seen: map[visit]bool{}}
	a.function(fd, pkg, 0, false)

	return h
}

type analyzer struct {
	prog *source.Program
	h    *Handler
	seen map[visit]bool
}

// visit is a function scanned either for everything or for request reads
// only, so following a helper for its reads doesn't hide its responses when
// the handler later returns through it.
type visit struct {
	fd        *ast.FuncDecl
	readsOnly bool
}

func (a *analyzer) note(format string, args ...any) {
	a.h.Notes = append(a.h.Notes, fmt.Sprintf(format, args...))
}

// function scans a function body. depth > 0 is a helper: one the handler
// returns through, such as `return respond(post)`, or (readsOnly) one it
// passes the request to, such as `board, err := find(r)`.
func (a *analyzer) function(fd *ast.FuncDecl, pkg *packages.Package, depth int, readsOnly bool) {
	v := visit{fd, readsOnly}
	if fd.Body == nil || a.seen[v] {
		return
	}
	a.seen[v] = true
	info := pkg.TypesInfo
	ast.Inspect(fd.Body, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.FuncLit:
			return false // closures run elsewhere (tasks, callbacks)
		case *ast.CallExpr:
			a.call(n, info)
			a.helper(n, info, depth)
		case *ast.ReturnStmt:
			if len(n.Results) == 1 && !readsOnly {
				a.result(n.Results[0], info, pkg, depth)
			}
		}

		return true
	})
}

// call records request reads that don't depend on being returned.
func (a *analyzer) call(c *ast.CallExpr, info *types.Info) {
	fn, targs := callee(c, info)
	if fn == nil || fn.Pkg() == nil {
		return
	}
	path, name := fn.Pkg().Path(), fn.Name()
	recv := recvName(fn)
	switch {
	case path == webPkg && recv == "Request":
		switch name {
		case "Validate", "ValidateIn":
			a.body(firstArg(targs), BodyValidated)
		case "ValidateInto", "ValidateIntoBag", "ValidateInInto": // ValidateInInto before v0.4.0
			i := 0
			if name != "ValidateInto" {
				i = 1 // the error bag comes first
			}
			a.body(pointee(info, arg(c, i)), BodyValidated)
			if len(c.Args) > i+1 {
				fields, notes := rules.ParseInline(c.Args[i+1:], info, "r."+name)
				a.h.BodyRules = append(a.h.BodyRules, fields...)
				a.h.Notes = append(a.h.Notes, notes...)
			}
		case "Bind", "JSON":
			a.body(firstArg(targs), BodyBound)
		case "BindInto", "JSONInto":
			a.body(pointee(info, c.Args[0]), BodyBound)
		case "Query":
			a.h.Query = firstArg(targs)
		case "QueryInto":
			a.h.Query = pointee(info, c.Args[0])
		case "Page":
			a.h.PageParam = "page"
		case "PageNamed":
			a.h.PageParam = stringConst(info, c.Args[0])
		case "PathInt":
			if p := stringConst(info, arg(c, 0)); p != "" && !slices.Contains(a.h.IntParams, p) {
				a.h.IntParams = append(a.h.IntParams, p)
			}
		}
	case path == modelPkg && (name == "FromRoute" || name == "FromRouteBy") && recv == "":
		a.bind(routeParam(c, info, firstArg(targs)), firstArg(targs))
	case path == modelPkg && recv == "Builder" && (name == "FromRoute" || name == "FromRouteBy"):
		a.bind(routeParam(c, info, builderModel(fn)), builderModel(fn))
	case path == authPkg && (name == "Authorize" || name == "AuthorizeFor"):
		a.h.Authorizes = true
	}
}

// helper follows a call into an application function that is passed the
// request, such as `board, err := find(r)`, so route bindings, authorization
// and input reads made there count for the handler. Its own return values
// aren't responses, so only its request reads are collected.
func (a *analyzer) helper(c *ast.CallExpr, info *types.Info, depth int) {
	if depth >= 3 || !passesRequest(c, info) {
		return
	}
	fn, _ := callee(c, info)
	if fn == nil {
		return
	}
	if fd, pkg := a.prog.Decl(fn); fd != nil {
		a.function(fd, pkg, depth+1, true)
	}
}

// passesRequest reports whether one of the call's arguments is the request.
func passesRequest(c *ast.CallExpr, info *types.Info) bool {
	for _, arg := range c.Args {
		if t := info.TypeOf(arg); t != nil && isRequest(t) {
			return true
		}
	}

	return false
}

func isRequest(t types.Type) bool {
	p, ok := t.(*types.Pointer)
	if !ok {
		return false
	}
	n, ok := p.Elem().(*types.Named)

	return ok && n.Obj().Pkg() != nil && n.Obj().Pkg().Path() == webPkg && n.Obj().Name() == "Request"
}

func (a *analyzer) body(t types.Type, kind string) {
	if t == nil {
		return
	}
	if a.h.Body != nil && !types.Identical(a.h.Body, t) {
		a.note("reads two different request bodies (%s, %s); documenting the first", a.h.Body, t)
		return
	}
	a.h.Body, a.h.BodyKind = t, kind
}

func (a *analyzer) bind(param string, model types.Type) {
	if param == "" || model == nil {
		return
	}
	for _, b := range a.h.Bindings {
		if b.Param == param {
			return
		}
	}
	a.h.Bindings = append(a.h.Bindings, Binding{Param: param, Model: model})
}

// result classifies one returned expression.
func (a *analyzer) result(e ast.Expr, info *types.Info, pkg *packages.Package, depth int) {
	c, ok := ast.Unparen(e).(*ast.CallExpr)
	if !ok {
		if t := info.TypeOf(e); t != nil && isResponse(t) {
			a.note("returns a *web.Response held in a variable (%s); its status is unknown", types.ExprString(e))
		}
		return
	}
	fn, _ := callee(c, info)
	if fn == nil || fn.Pkg() == nil {
		return
	}
	path, name, recv := fn.Pkg().Path(), fn.Name(), recvName(fn)

	switch {
	case path == webPkg && recv == "Response":
		// res.WithStatus(code), res.WithHeader(...): classify the receiver.
		sel, ok := c.Fun.(*ast.SelectorExpr)
		if !ok {
			return
		}
		before := len(a.h.Responses)
		a.result(sel.X, info, pkg, depth)
		if len(a.h.Responses) == before {
			return
		}
		last := &a.h.Responses[len(a.h.Responses)-1]
		switch name {
		case "WithStatus":
			if code, ok := intConst(info, arg(c, 0)); ok {
				last.Status = code
			}
		case "WithHeader":
			if h := http.CanonicalHeaderKey(stringConst(info, arg(c, 0))); h != "" && !slices.Contains(last.Headers, h) {
				last.Headers = append(last.Headers, h)
			}
		}
	case path == webPkg && recv == "":
		a.webCall(name, c, info)
	case path == inertiaPkg:
		a.h.Inertia = true
	default:
		if !isResponse(fn.Type().(*types.Signature).Results().At(0).Type()) {
			return
		}
		if fd, dpkg := a.prog.Decl(fn); fd != nil && depth < 3 {
			a.function(fd, dpkg, depth+1, false)
			return
		}
		a.note("returns %s(...), which isn't followed; its responses are unknown", fn.FullName())
	}
}

func (a *analyzer) webCall(name string, c *ast.CallExpr, info *types.Info) {
	add := func(r Response) { a.h.Responses = append(a.h.Responses, r) }
	switch name {
	case "JSON":
		add(Response{Status: http.StatusOK, Type: info.TypeOf(arg(c, 0)), Fields: mapLiteral(info, arg(c, 0))})
	case "Created":
		add(Response{Status: http.StatusCreated, Type: info.TypeOf(arg(c, 0)), Fields: mapLiteral(info, arg(c, 0))})
	case "NoContent":
		add(Response{Status: http.StatusNoContent})
	case "Text":
		add(Response{Status: http.StatusOK, ContentType: "text/plain"})
	case "HTML":
		add(Response{Status: http.StatusOK, ContentType: "text/html"})
	case "File", "Download", "Attachment", "StreamDownload":
		add(Response{Status: http.StatusOK, ContentType: "application/octet-stream"})
	case "Redirect", "RedirectRoute", "Back":
		add(Response{Status: http.StatusFound})
	case "Abort", "Abortf":
		if code, ok := intConst(info, arg(c, 0)); ok {
			add(Response{Status: code, Error: true})
		} else {
			a.note("web.%s with a status that isn't a constant", name)
		}
	case "Fail":
		// The error's status comes from what produced it (validation, a
		// missing model, ...), which the request reads already record.
	}
}

// mapLiteral returns the keys and value types of a map literal whose keys
// are all string constants, such as map[string]any{"id": id, "ok": true}.
func mapLiteral(info *types.Info, e ast.Expr) []Field {
	lit, ok := ast.Unparen(e).(*ast.CompositeLit)
	if !ok {
		return nil
	}
	if _, ok := info.TypeOf(lit).Underlying().(*types.Map); !ok {
		return nil
	}
	var out []Field
	for _, el := range lit.Elts {
		kv, ok := el.(*ast.KeyValueExpr)
		if !ok {
			return nil
		}
		k := stringConst(info, kv.Key)
		if k == "" {
			return nil
		}
		out = append(out, Field{Name: k, Type: info.TypeOf(kv.Value)})
	}

	return out
}

// callee returns the function or method a call invokes and its type
// arguments, seeing through generic instantiation.
func callee(c *ast.CallExpr, info *types.Info) (*types.Func, *types.TypeList) {
	fun := ast.Unparen(c.Fun)
	switch f := fun.(type) {
	case *ast.IndexExpr:
		fun = f.X
	case *ast.IndexListExpr:
		fun = f.X
	}
	var id *ast.Ident
	switch f := fun.(type) {
	case *ast.Ident:
		id = f
	case *ast.SelectorExpr:
		id = f.Sel
	default:
		return nil, nil
	}
	fn, _ := info.Uses[id].(*types.Func)
	if fn == nil {
		return nil, nil
	}
	var targs *types.TypeList
	if inst, ok := info.Instances[id]; ok {
		targs = inst.TypeArgs
	}

	return fn, targs
}

// recvName returns the receiver's type name for a method, or "".
func recvName(fn *types.Func) string {
	sig, ok := fn.Type().(*types.Signature)
	if !ok || sig.Recv() == nil {
		return ""
	}
	t := sig.Recv().Type()
	if p, ok := t.(*types.Pointer); ok {
		t = p.Elem()
	}
	if n, ok := t.(*types.Named); ok {
		return n.Obj().Name()
	}

	return ""
}

// routeParam is the route parameter a FromRoute(r, param) or
// FromRouteBy(r, param, column) call reads. Since Laravel Go v0.4.0,
// FromRoute(r) infers it from the model: blog_post for BlogPost.
func routeParam(c *ast.CallExpr, info *types.Info, model types.Type) string {
	if len(c.Args) > 1 {
		return stringConst(info, c.Args[1])
	}
	if len(c.Args) == 0 || c.Ellipsis.IsValid() {
		return ""
	}
	if p, ok := types.Unalias(model).(*types.Pointer); ok {
		model = p.Elem()
	}
	if n, ok := types.Unalias(model).(*types.Named); ok {
		return str.Snake(n.Obj().Name())
	}

	return ""
}

func builderModel(fn *types.Func) types.Type {
	sig := fn.Type().(*types.Signature)
	t := sig.Recv().Type()
	if p, ok := t.(*types.Pointer); ok {
		t = p.Elem()
	}
	if n, ok := t.(*types.Named); ok && n.TypeArgs().Len() == 1 {
		return n.TypeArgs().At(0)
	}

	return nil
}

func isResponse(t types.Type) bool {
	p, ok := t.(*types.Pointer)
	if !ok {
		return false
	}
	n, ok := p.Elem().(*types.Named)

	return ok && n.Obj().Pkg() != nil && n.Obj().Pkg().Path() == webPkg && n.Obj().Name() == "Response"
}

func firstArg(l *types.TypeList) types.Type {
	if l == nil || l.Len() == 0 {
		return nil
	}

	return l.At(0)
}

func pointee(info *types.Info, e ast.Expr) types.Type {
	if p, ok := info.TypeOf(e).(*types.Pointer); ok {
		return p.Elem()
	}

	return nil
}

func arg(c *ast.CallExpr, i int) ast.Expr {
	if i < len(c.Args) {
		return c.Args[i]
	}

	return nil
}

func stringConst(info *types.Info, e ast.Expr) string {
	if e == nil {
		return ""
	}
	if tv, ok := info.Types[e]; ok && tv.Value != nil && tv.Value.Kind() == constant.String {
		return constant.StringVal(tv.Value)
	}

	return ""
}

func intConst(info *types.Info, e ast.Expr) (int, bool) {
	if e == nil {
		return 0, false
	}
	if tv, ok := info.Types[e]; ok && tv.Value != nil && tv.Value.Kind() == constant.Int {
		v, exact := constant.Int64Val(tv.Value)
		return int(v), exact
	}

	return 0, false
}
