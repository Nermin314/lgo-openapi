// Package rules reads a form's Rules() method and turns its validation rules
// into JSON Schema constraints.
package rules

import (
	"fmt"
	"go/ast"
	"go/constant"
	"go/types"
	"strings"

	"github.com/Nermin314/lgo-openapi/internal/source"
)

const (
	validationPkg = "go.laravel.com/validation"
	rulePkg       = "go.laravel.com/validation/rule"
	modelPkg      = "go.laravel.com/model"
)

// Rule is one parsed rule: its constructor name and constant arguments.
type Rule struct {
	Name  string // "Required", "Max", "In", "Unique", ...
	Args  []any  // constant arguments: string, int64, float64, bool
	Inner []Rule // Each(...) and When(...) wrap other rules
	Model types.Type
}

// Field is the rules attached to one struct field.
type Field struct {
	GoName string
	Rules  []Rule
}

// Parse finds t's Rules method in the application source and returns the
// rules for each top-level field, plus notes about what it couldn't read.
func Parse(prog *source.Program, t *types.Named) ([]Field, []string) {
	fn := rulesMethod(t)
	if fn == nil {
		return nil, nil
	}
	fd, pkg := prog.Decl(fn)
	if fd == nil || fd.Body == nil {
		return nil, nil
	}
	info := pkg.TypesInfo
	var fields []Field
	var notes []string
	ast.Inspect(fd.Body, func(n ast.Node) bool {
		c, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		f := callee(c, info)
		if f == nil || f.Pkg() == nil || f.Pkg().Path() != validationPkg || f.Name() != "For" {
			return true
		}
		fs, ns := parseFields(c.Args[1:], info, t.Obj().Name()+".Rules")
		fields, notes = append(fields, fs...), append(notes, ns...)

		return false
	})

	return fields, notes
}

// ParseInline reads rule.Field(...) arguments passed straight to a request
// method, as in r.ValidateInto(&form, rule.Field(&form.Name, rule.Required)).
// where names the call in notes.
func ParseInline(args []ast.Expr, info *types.Info, where string) ([]Field, []string) {
	return parseFields(args, info, where)
}

func parseFields(args []ast.Expr, info *types.Info, where string) ([]Field, []string) {
	var fields []Field
	var notes []string
	for _, a := range args {
		field, ok := parseField(a, info)
		if !ok {
			notes = append(notes, fmt.Sprintf("%s: can't read %s", where, types.ExprString(a)))
			continue
		}
		fields = append(fields, field)
	}

	return fields, notes
}

func rulesMethod(t *types.Named) *types.Func {
	ms := types.NewMethodSet(types.NewPointer(t))
	for i := range ms.Len() {
		if f, ok := ms.At(i).Obj().(*types.Func); ok && f.Name() == "Rules" {
			return f
		}
	}

	return nil
}

// parseField reads rule.Field(&f.X, rules...), possibly followed by
// .Label(...) or other FieldRules methods.
func parseField(e ast.Expr, info *types.Info) (Field, bool) {
	c, ok := ast.Unparen(e).(*ast.CallExpr)
	if !ok {
		return Field{}, false
	}
	f := callee(c, info)
	if f == nil || f.Pkg() == nil || f.Pkg().Path() != rulePkg {
		return Field{}, false
	}
	if recv(f) == "FieldRules" { // .Label("x"), .Invalid("y")
		sel, ok := ast.Unparen(c.Fun).(*ast.SelectorExpr)
		if !ok {
			return Field{}, false
		}
		return parseField(sel.X, info)
	}
	if f.Name() != "Field" || len(c.Args) == 0 {
		return Field{}, false
	}
	u, ok := ast.Unparen(c.Args[0]).(*ast.UnaryExpr)
	if !ok {
		return Field{}, false
	}
	sel, ok := ast.Unparen(u.X).(*ast.SelectorExpr)
	if !ok {
		return Field{}, false
	}
	if _, nested := ast.Unparen(sel.X).(*ast.Ident); !nested {
		return Field{}, false // &f.Address.City: nested structs carry their own Rules
	}
	field := Field{GoName: sel.Sel.Name}
	for _, r := range c.Args[1:] {
		if rl, ok := parseRule(r, info); ok {
			field.Rules = append(field.Rules, rl)
		}
	}

	return field, true
}

// parseRule reads a rule expression: rule.Required, rule.Max(255),
// rule.In("a", "b"), rule.Each(...), model.Unique[T]("slug"),
// rule.Required.Message("..."), rule.Message(r, "...").
func parseRule(e ast.Expr, info *types.Info) (Rule, bool) {
	e = ast.Unparen(e)
	if c, ok := e.(*ast.CallExpr); ok {
		f := callee(c, info)
		if f == nil || f.Pkg() == nil {
			return Rule{}, false
		}
		path, name := f.Pkg().Path(), f.Name()
		if recv(f) != "" { // method on a rule: .Message(text) keeps the rule
			if sel, ok := ast.Unparen(c.Fun).(*ast.SelectorExpr); ok && name == "Message" {
				return parseRule(sel.X, info)
			}
			return Rule{}, false
		}
		switch {
		case path == rulePkg && name == "Message" && len(c.Args) > 0:
			return parseRule(c.Args[0], info)
		case path == rulePkg && (name == "Each" || name == "When"):
			r := Rule{Name: name}
			args := c.Args
			if name == "When" && len(args) > 0 {
				args = args[1:]
			}
			for _, a := range args {
				if in, ok := parseRule(a, info); ok {
					r.Inner = append(r.Inner, in)
				}
			}
			return r, true
		case path == rulePkg:
			return Rule{Name: name, Args: constArgs(c.Args, info)}, true
		case path == modelPkg && (name == "Unique" || name == "Exists"):
			r := Rule{Name: name, Args: constArgs(c.Args, info)}
			if inst, ok := info.Instances[ident(c.Fun)]; ok && inst.TypeArgs.Len() > 0 {
				r.Model = inst.TypeArgs.At(0)
			}
			return r, true
		}
		return Rule{}, false
	}
	var id *ast.Ident
	switch x := e.(type) {
	case *ast.Ident:
		id = x
	case *ast.SelectorExpr:
		id = x.Sel
	default:
		return Rule{}, false
	}
	if v, ok := info.Uses[id].(*types.Var); ok && v.Pkg() != nil && v.Pkg().Path() == rulePkg {
		return Rule{Name: v.Name()}, true
	}

	return Rule{}, false
}

func constArgs(args []ast.Expr, info *types.Info) []any {
	var out []any
	for _, a := range args {
		tv, ok := info.Types[a]
		if !ok || tv.Value == nil {
			out = append(out, nil)
			continue
		}
		switch v := tv.Value; v.Kind() {
		case constant.String:
			out = append(out, constant.StringVal(v))
		case constant.Int:
			i, _ := constant.Int64Val(v)
			out = append(out, i)
		case constant.Float:
			f, _ := constant.Float64Val(v)
			out = append(out, f)
		case constant.Bool:
			out = append(out, constant.BoolVal(v))
		default:
			out = append(out, nil)
		}
	}

	return out
}

func ident(e ast.Expr) *ast.Ident {
	e = ast.Unparen(e)
	switch x := e.(type) {
	case *ast.IndexExpr:
		e = x.X
	case *ast.IndexListExpr:
		e = x.X
	}
	switch x := e.(type) {
	case *ast.Ident:
		return x
	case *ast.SelectorExpr:
		return x.Sel
	}

	return nil
}

func callee(c *ast.CallExpr, info *types.Info) *types.Func {
	id := ident(c.Fun)
	if id == nil {
		return nil
	}
	f, _ := info.Uses[id].(*types.Func)

	return f
}

func recv(f *types.Func) string {
	sig, ok := f.Type().(*types.Signature)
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

// TableName returns the table a model is stored in: its TableName() method's
// returned constant, or the plural snake_case of its type name.
func TableName(prog *source.Program, t types.Type) string {
	if p, ok := t.(*types.Pointer); ok {
		t = p.Elem()
	}
	n, ok := t.(*types.Named)
	if !ok {
		return ""
	}
	ms := types.NewMethodSet(types.NewPointer(n))
	for i := range ms.Len() {
		f, ok := ms.At(i).Obj().(*types.Func)
		if !ok || f.Name() != "TableName" {
			continue
		}
		if fd, pkg := prog.Decl(f); fd != nil && fd.Body != nil && len(fd.Body.List) == 1 {
			if ret, ok := fd.Body.List[0].(*ast.ReturnStmt); ok && len(ret.Results) == 1 {
				if tv := pkg.TypesInfo.Types[ret.Results[0]]; tv.Value != nil && tv.Value.Kind() == constant.String {
					return constant.StringVal(tv.Value)
				}
			}
		}
	}

	return plural(snake(n.Obj().Name()))
}

func plural(s string) string {
	switch {
	case strings.HasSuffix(s, "y") && len(s) > 1 && !strings.ContainsAny(s[len(s)-2:len(s)-1], "aeiou"):
		return s[:len(s)-1] + "ies"
	case strings.HasSuffix(s, "s"), strings.HasSuffix(s, "x"), strings.HasSuffix(s, "ch"), strings.HasSuffix(s, "sh"):
		return s + "es"
	}

	return s + "s"
}

func snake(s string) string {
	var b strings.Builder
	rs := []rune(s)
	for i, r := range rs {
		if r >= 'A' && r <= 'Z' {
			if i > 0 && (rs[i-1] >= 'a' && rs[i-1] <= 'z' || i+1 < len(rs) && rs[i+1] >= 'a' && rs[i+1] <= 'z' && rs[i-1] >= 'A' && rs[i-1] <= 'Z') {
				b.WriteByte('_')
			}
			r += 'a' - 'A'
		}
		b.WriteRune(r)
	}

	return b.String()
}
