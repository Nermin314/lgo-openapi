package analyze

import (
	"fmt"
	"go/ast"
	"go/types"

	"github.com/Nermin314/lgo-openapi/internal/source"
)

const routingPkg = "go.laravel.com/routing"

// Guard is an auth.Via request guard and how it reads credentials.
type Guard struct {
	UserType string // "app/models.User", as route:list prints it in auth.via[...]
	Expr     string // "apitokens.User"
	Scheme   string // "bearer", "basic", "header", "query", "cookie", or "" if unknown
	Name     string // header, query or cookie name for the key schemes
	Reads    string // the call that gave it away, for the description
}

// Guards finds every auth.Via(guard) in the application and inspects each
// guard function.
func Guards(prog *source.Program) []Guard {
	var out []Guard
	seen := map[string]bool{}
	for _, pkg := range prog.Packages() {
		info := pkg.TypesInfo
		for _, file := range pkg.Syntax {
			ast.Inspect(file, func(n ast.Node) bool {
				c, ok := n.(*ast.CallExpr)
				if !ok {
					return true
				}
				fn, targs := callee(c, info)
				if fn == nil || fn.Pkg() == nil || fn.Pkg().Path() != authPkg || fn.Name() != "Via" || len(c.Args) != 1 {
					return true
				}
				g := Guard{Expr: types.ExprString(c.Args[0])}
				if t := firstArg(targs); t != nil {
					g.UserType = types.TypeString(t, nil)
				}
				if key := g.UserType + "|" + g.Expr; seen[key] {
					return true
				} else {
					seen[key] = true
				}
				if gf := funcOf(info, c.Args[0]); gf != nil {
					if fd, gpkg := prog.Decl(gf); fd != nil {
						inspectGuard(fd, gpkg.TypesInfo, &g)
					}
				}
				out = append(out, g)

				return true
			})
		}
	}

	return out
}

func inspectGuard(fd *ast.FuncDecl, info *types.Info, g *Guard) {
	ast.Inspect(fd.Body, func(n ast.Node) bool {
		c, ok := n.(*ast.CallExpr)
		if !ok || g.Scheme != "" {
			return g.Scheme == ""
		}
		fn, _ := callee(c, info)
		if fn == nil || fn.Pkg() == nil {
			return true
		}
		path, name, recv := fn.Pkg().Path(), fn.Name(), recvName(fn)
		switch {
		case path == webPkg && recv == "Request" && name == "BearerToken":
			g.Scheme, g.Reads = "bearer", "r.BearerToken()"
		case path == "net/http" && recv == "Request" && name == "BasicAuth":
			g.Scheme, g.Reads = "basic", "r.BasicAuth()"
		case path == "net/http" && recv == "Header" && name == "Get":
			if k := stringConst(info, arg(c, 0)); k != "" && k != "Authorization" {
				g.Scheme, g.Name, g.Reads = "header", k, fmt.Sprintf("the %s header", k)
			}
		case path == "net/url" && recv == "Values" && name == "Get":
			if k := stringConst(info, arg(c, 0)); k != "" {
				g.Scheme, g.Name, g.Reads = "query", k, fmt.Sprintf("the %s query parameter", k)
			}
		case path == "net/http" && recv == "Request" && name == "Cookie":
			if k := stringConst(info, arg(c, 0)); k != "" {
				g.Scheme, g.Name, g.Reads = "cookie", k, fmt.Sprintf("the %s cookie", k)
			}
		}

		return true
	})
}

// Constraint is a route parameter constraint from .Where(name, constraint).
type Constraint struct {
	Kind    string   // "Number", "Alpha", "AlphaNumeric", "UUID", "ULID", "In", "Matches"
	Values  []string // In
	Pattern string   // Matches
}

// Constraints maps handler symbols ("app/handlers/posts.Show") to their
// routes' parameter constraints. Router-wide constraints are under "*".
func Constraints(prog *source.Program) map[string]map[string]Constraint {
	out := map[string]map[string]Constraint{}
	put := func(handler, param string, c Constraint) {
		if out[handler] == nil {
			out[handler] = map[string]Constraint{}
		}
		out[handler][param] = c
	}
	for _, pkg := range prog.Packages() {
		info := pkg.TypesInfo
		for _, file := range pkg.Syntax {
			ast.Inspect(file, func(n ast.Node) bool {
				c, ok := n.(*ast.CallExpr)
				if !ok {
					return true
				}
				fn, _ := callee(c, info)
				if fn == nil || fn.Pkg() == nil || fn.Pkg().Path() != routingPkg || fn.Name() != "Where" || len(c.Args) != 2 {
					return true
				}
				param := stringConst(info, c.Args[0])
				con, ok := constraintOf(info, c.Args[1])
				if param == "" || !ok {
					return true
				}
				switch recvName(fn) {
				case "Router":
					put("*", param, con)
				case "Route":
					if h := routeHandler(info, c); h != "" {
						put(h, param, con)
					}
				}

				return true
			})
		}
	}

	return out
}

// routeHandler follows a chain like route.Get("/x", h).Name("n").Where(...)
// down to the registering call and returns its handler's symbol.
func routeHandler(info *types.Info, c *ast.CallExpr) string {
	for {
		sel, ok := ast.Unparen(c.Fun).(*ast.SelectorExpr)
		if !ok {
			return ""
		}
		inner, ok := ast.Unparen(sel.X).(*ast.CallExpr)
		if !ok {
			return ""
		}
		fn, _ := callee(inner, info)
		if fn != nil && fn.Pkg() != nil && fn.Pkg().Path() == routingPkg && recvName(fn) == "Router" && len(inner.Args) > 0 {
			if h := funcOf(info, inner.Args[len(inner.Args)-1]); h != nil && h.Pkg() != nil {
				return h.Pkg().Path() + "." + h.Name()
			}
			return ""
		}
		c = inner
	}
}

func constraintOf(info *types.Info, e ast.Expr) (Constraint, bool) {
	if c, ok := ast.Unparen(e).(*ast.CallExpr); ok {
		fn, _ := callee(c, info)
		if fn == nil || fn.Pkg() == nil || fn.Pkg().Path() != routingPkg {
			return Constraint{}, false
		}
		switch fn.Name() {
		case "In":
			con := Constraint{Kind: "In"}
			for _, a := range c.Args {
				con.Values = append(con.Values, stringConst(info, a))
			}
			return con, true
		case "Matches":
			return Constraint{Kind: "Matches", Pattern: stringConst(info, arg(c, 0))}, true
		}
		return Constraint{}, false
	}
	fn := funcOf(info, e)
	if fn == nil || fn.Pkg() == nil || fn.Pkg().Path() != routingPkg {
		return Constraint{}, false
	}
	switch fn.Name() {
	case "Number", "Alpha", "AlphaNumeric", "UUID", "ULID":
		return Constraint{Kind: fn.Name()}, true
	}

	return Constraint{}, false
}

// funcOf returns the function an expression names (pkg.F or F), or nil.
func funcOf(info *types.Info, e ast.Expr) *types.Func {
	var id *ast.Ident
	switch e := ast.Unparen(e).(type) {
	case *ast.Ident:
		id = e
	case *ast.SelectorExpr:
		id = e.Sel
	default:
		return nil
	}
	fn, _ := info.Uses[id].(*types.Func)

	return fn
}
