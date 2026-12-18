// Package schema turns Go types into JSON Schemas for components/schemas.
package schema

import (
	"go/constant"
	"go/types"
	"reflect"
	"slices"
	"strings"

	"github.com/Nermin314/lgo-openapi/internal/source"
	"github.com/Nermin314/lgo-openapi/internal/spec"
)

// Mode is the direction a type travels. Responses list every field the
// encoder always writes as required; request bodies only list what their
// validation rules require (Phase 4), so the same Go type can need two
// schemas.
type Mode int

const (
	Output Mode = iota
	Input
)

// modelStatePkg declares model.Model, an alias since Laravel Go v0.4.0.
const modelStatePkg = "go.laravel.com/internal/modelstate"

// ULIDPattern matches a ULID in Crockford base32.
const ULIDPattern = "^[0-7][0-9A-HJKMNP-TV-Za-hjkmnp-tv-z]{25}$"

// Registry converts types and collects the named schemas they reference.
type Registry struct {
	Components map[string]*spec.Schema
	prog       *source.Program
	names      map[string]string // type string + mode → component name
	owners     map[string]string // component name → type string
	// Decorate, if set, adjusts each struct schema after it is built; the
	// generator applies validation rules through it.
	Decorate func(t *types.Named, s *spec.Schema, m Mode)
	// Overrides replaces inference for named types, keyed by
	// "import/path.Name", such as types with their own MarshalJSON.
	Overrides map[string]*spec.Schema
}

// NewRegistry returns an empty registry. prog supplies doc comments and may
// be nil.
func NewRegistry(prog *source.Program) *Registry {
	return &Registry{Components: map[string]*spec.Schema{}, prog: prog, names: map[string]string{}, owners: map[string]string{}}
}

// For returns the schema for t: a $ref for named structs, inline otherwise.
func (r *Registry) For(t types.Type, m Mode) *spec.Schema {
	switch t := types.Unalias(t).(type) {
	case *types.Pointer:
		return Nullable(r.For(t.Elem(), m))
	case *types.Named:
		if pkg := t.Obj().Pkg(); pkg != nil {
			if o, ok := r.Overrides[pkg.Path()+"."+t.Obj().Name()]; ok {
				c := *o
				return &c
			}
		}
		if s := r.special(t, m); s != nil {
			return s
		}
		if _, ok := t.Underlying().(*types.Struct); ok {
			return r.ref(t, m)
		}
		s := r.For(t.Underlying(), m)
		if enum := enumOf(t); len(enum) > 0 && s.Ref == "" {
			s.Enum = enum
		}
		if doc, _ := r.docs(t); doc != "" && s.Ref == "" {
			s.Description = doc
		}
		return s
	case *types.Basic:
		return basic(t)
	case *types.Slice:
		if b, ok := t.Elem().Underlying().(*types.Basic); ok && b.Kind() == types.Byte {
			return &spec.Schema{Type: spec.Types{"string"}, Format: "byte"}
		}
		return &spec.Schema{Type: spec.Types{"array"}, Items: r.For(t.Elem(), m)}
	case *types.Array:
		n := int(t.Len())
		return &spec.Schema{Type: spec.Types{"array"}, Items: r.For(t.Elem(), m), MinItems: &n, MaxItems: &n}
	case *types.Map:
		return &spec.Schema{Type: spec.Types{"object"}, AdditionalProperties: r.For(t.Elem(), m)}
	case *types.Struct:
		return r.object(t, nil, m)
	}

	return &spec.Schema{} // interfaces, funcs: anything
}

// Nullable allows null as well as s.
func Nullable(s *spec.Schema) *spec.Schema {
	switch {
	case s.Ref != "":
		return &spec.Schema{AnyOf: []*spec.Schema{s, {Type: spec.Types{"null"}}}}
	case len(s.Type) > 0 && !slices.Contains(s.Type, "null"):
		c := *s
		c.Type = append(slices.Clone(s.Type), "null")
		return &c
	}

	return s
}

// special handles standard and framework types with their own JSON form.
func (r *Registry) special(t *types.Named, m Mode) *spec.Schema {
	obj := t.Obj()
	if obj.Pkg() == nil {
		return nil
	}
	str := func(format string) *spec.Schema { return &spec.Schema{Type: spec.Types{"string"}, Format: format} }
	arg := func() types.Type { return t.TypeArgs().At(0) }
	switch obj.Pkg().Path() + "." + obj.Name() {
	case "time.Time":
		return str("date-time")
	case "time.Duration":
		return &spec.Schema{Type: spec.Types{"integer"}, Format: "int64", Description: "Nanoseconds."}
	case "uuid.UUID", "github.com/google/uuid.UUID":
		return str("uuid")
	case "go.laravel.com/date.Date":
		return str("date")
	case "go.laravel.com/numeric.Decimal":
		return &spec.Schema{Type: spec.Types{"string"}, Format: "decimal", Examples: []any{"19.99"}}
	case "net/netip.Addr":
		return &spec.Schema{Type: spec.Types{"string"}, Description: "An IPv4 or IPv6 address."}
	case "encoding/json.RawMessage":
		return &spec.Schema{}
	case "go.laravel.com/db.Vector":
		return &spec.Schema{Type: spec.Types{"array"}, Items: &spec.Schema{Type: spec.Types{"number"}}}
	case "go.laravel.com/db.JSON", "go.laravel.com/crypt.Encrypted", "go.laravel.com/validation.Sometimes":
		return r.For(arg(), m)
	case "go.laravel.com/pagination.Paginator":
		return r.paginator(t, arg(), "Paginator", m)
	case "go.laravel.com/pagination.SimplePaginator":
		return r.paginator(t, arg(), "SimplePaginator", m)
	case "go.laravel.com/pagination.CursorPaginator":
		return r.paginator(t, arg(), "CursorPaginator", m)
	}
	if hasMethod(t, "MarshalJSON") {
		return &spec.Schema{Description: "Custom JSON encoding (" + obj.Name() + ".MarshalJSON)."}
	}
	if hasMethod(t, "MarshalText") {
		return &spec.Schema{Type: spec.Types{"string"}}
	}

	return nil
}

// ref registers a named struct under components/schemas and returns a $ref.
func (r *Registry) ref(t *types.Named, m Mode) *spec.Schema {
	key := types.TypeString(t, nil)
	if name, ok := r.names[modeKey(key, m)]; ok {
		return refTo(name)
	}
	name := r.nameFor(t, key, m)
	r.names[modeKey(key, m)] = name
	r.owners[name] = modeKey(key, m)
	r.Components[name] = &spec.Schema{} // placeholder while recursing

	s := r.object(t.Underlying().(*types.Struct), t, m)
	if doc, _ := r.docs(t); doc != "" {
		s.Description = doc
	}
	if r.Decorate != nil {
		r.Decorate(t, s, m)
	}
	r.Components[name] = s

	return refTo(name)
}

func (r *Registry) nameFor(t *types.Named, key string, m Mode) string {
	name := Name(t)
	if _, taken := r.owners[name]; taken {
		if other := r.names[modeKey(key, 1-m)]; other == name && m == Input {
			name += "Input"
		} else {
			name = t.Obj().Pkg().Name() + "." + name
		}
	}

	return name
}

func modeKey(key string, m Mode) string {
	if m == Input {
		return key + "#in"
	}

	return key
}

func refTo(name string) *spec.Schema {
	return &spec.Schema{Ref: "#/components/schemas/" + name}
}

// object builds an object schema from a struct's encoded fields.
func (r *Registry) object(st *types.Struct, named *types.Named, m Mode) *spec.Schema {
	s := &spec.Schema{Type: spec.Types{"object"}, Properties: &spec.Props{}}
	var fieldDocs map[string]string
	if named != nil {
		_, fieldDocs = r.docs(named)
	}
	tracked := tracksRelations(st)
	for i := range st.NumFields() {
		f := st.Field(i)
		tag := reflect.StructTag(st.Tag(i))
		name, opts, _ := strings.Cut(tag.Get("json"), ",")
		if name == "-" && opts == "" {
			continue
		}
		if f.Embedded() && name == "" {
			if est, ok := deref(f.Type()).Underlying().(*types.Struct); ok {
				var en *types.Named
				if n, ok := deref(f.Type()).(*types.Named); ok {
					en = n
				}
				inner := r.object(est, en, m)
				for _, k := range inner.Properties.Keys() {
					s.Properties.Set(k, inner.Properties.Get(k))
				}
				s.Required = append(s.Required, inner.Required...)
			}
			continue
		}
		if !f.Exported() {
			continue
		}
		if name == "" {
			name = f.Name()
		}
		omit := hasOpt(opts, "omitempty") || hasOpt(opts, "omitzero")
		ft := f.Type()
		if omit { // a nil pointer is left out, not written as null
			ft = deref(ft)
		}
		fs := r.For(ft, m)
		if hasOpt(opts, "string") {
			fs = &spec.Schema{Type: spec.Types{"string"}}
		}
		for _, o := range dbOpts(tag) {
			switch o {
			case "uuid":
				fs.Format = "uuid"
			case "ulid":
				fs.Pattern = ULIDPattern
			}
		}
		if rel := tag.Get("model"); rel != "" {
			kind, _, _ := strings.Cut(rel, ",")
			text := "Present only when eager-loaded (`" + kind + "`)."
			if tracked && sendsNull(f.Type(), kind, opts) {
				// Laravel Go v0.4.0+: a loaded relationship that matched
				// nothing is written as null rather than left out.
				fs = Nullable(fs)
				text = "Present only when eager-loaded (`" + kind + "`); null when nothing matched."
			}
			fs = describe(fs, text)
			omit = true
		}
		if d := fieldDocs[f.Name()]; d != "" {
			fs = describe(fs, d)
		}
		s.Properties.Set(name, fs)
		if m == Output && !omit {
			s.Required = append(s.Required, name)
		}
	}

	return s
}

// describe sets a description, copying so shared schemas stay untouched.
func describe(s *spec.Schema, text string) *spec.Schema {
	c := *s
	c.Description = text

	return &c
}

// paginator registers a framework paginator of item as "<Item><Kind>".
func (r *Registry) paginator(t *types.Named, item types.Type, kind string, m Mode) *spec.Schema {
	key := types.TypeString(t, nil)
	if name, ok := r.names[key]; ok {
		return refTo(name)
	}
	name := Name(t)
	r.names[key], r.owners[name] = name, key
	r.Components[name] = &spec.Schema{}

	str, num := &spec.Schema{Type: spec.Types{"string"}}, &spec.Schema{Type: spec.Types{"integer"}}
	nstr, nnum := Nullable(str), Nullable(num)
	data := &spec.Schema{Type: spec.Types{"array"}, Items: r.For(item, m)}
	// Field order follows the framework's MarshalJSON output.
	var props *spec.Props
	switch kind {
	case "Paginator":
		props = spec.NewProps(
			"current_page", num, "data", data, "first_page_url", str, "from", nnum, "last_page", num,
			"last_page_url", str, "links", &spec.Schema{Type: spec.Types{"array"}, Items: r.pageLink()}, "next_page_url", nstr,
			"path", str, "per_page", num, "prev_page_url", nstr, "to", nnum, "total", num,
		)
	case "SimplePaginator":
		props = spec.NewProps(
			"current_page", num, "current_page_url", str, "data", data, "first_page_url", str, "from", nnum,
			"next_page_url", nstr, "path", str, "per_page", num, "prev_page_url", nstr, "to", nnum,
		)
	case "CursorPaginator":
		props = spec.NewProps(
			"data", data, "path", str, "per_page", num, "next_cursor", nstr, "next_page_url", nstr,
			"prev_cursor", nstr, "prev_page_url", nstr,
		)
	}
	itemName := "item"
	if n, ok := deref(item).(*types.Named); ok {
		itemName = Name(n)
	}
	s := &spec.Schema{
		Type: spec.Types{"object"}, Properties: props,
		Description: "A page of `" + itemName + "` results (`pagination." + kind + "`).",
	}
	s.Required = props.Keys()
	r.Components[name] = s

	return refTo(name)
}

func (r *Registry) pageLink() *spec.Schema {
	if _, ok := r.Components["PageLink"]; !ok {
		r.Components["PageLink"] = &spec.Schema{
			Type: spec.Types{"object"},
			Properties: spec.NewProps(
				"url", Nullable(&spec.Schema{Type: spec.Types{"string"}}),
				"label", &spec.Schema{Type: spec.Types{"string"}},
				"page", Nullable(&spec.Schema{Type: spec.Types{"integer"}}),
				"active", &spec.Schema{Type: spec.Types{"boolean"}},
			),
			Required: []string{"url", "label", "page", "active"},
		}
	}

	return refTo("PageLink")
}

func (r *Registry) docs(t *types.Named) (string, map[string]string) {
	if r.prog == nil {
		return "", nil
	}

	return r.prog.TypeDocs(t.Obj())
}

// Name is a type's component name: "Post", or for generic types the type
// arguments then the base name: Paginator[models.Post] → "PostPaginator".
func Name(t *types.Named) string {
	name := t.Obj().Name()
	if args := t.TypeArgs(); args != nil {
		prefix := ""
		for i := range args.Len() {
			if n, ok := deref(args.At(i)).(*types.Named); ok {
				prefix += Name(n)
			}
		}
		name = prefix + name
	}

	return name
}

// enumOf lists the constants declared with a named basic type in its own
// package, such as `const Draft Status = "draft"`.
func enumOf(t *types.Named) []any {
	if _, ok := t.Underlying().(*types.Basic); !ok || t.Obj().Pkg() == nil {
		return nil
	}
	scope := t.Obj().Pkg().Scope()
	var out []any
	for _, n := range scope.Names() {
		c, ok := scope.Lookup(n).(*types.Const)
		if !ok || !types.Identical(c.Type(), t) {
			continue
		}
		switch v := c.Val(); v.Kind() {
		case constant.String:
			out = append(out, constant.StringVal(v))
		case constant.Int:
			if i, ok := constant.Int64Val(v); ok {
				out = append(out, i)
			}
		}
	}

	return out
}

func hasMethod(t types.Type, name string) bool {
	ms := types.NewMethodSet(types.NewPointer(t))
	for i := range ms.Len() {
		if ms.At(i).Obj().Name() == name {
			return true
		}
	}

	return false
}

func hasOpt(opts, want string) bool {
	for o := range strings.SplitSeq(opts, ",") {
		if o == want {
			return true
		}
	}

	return false
}

func dbOpts(tag reflect.StructTag) []string {
	parts := strings.Split(tag.Get("db"), ",")

	return parts[1:]
}

// tracksRelations reports whether st embeds model.Model by value, which makes
// the framework remember which relationships it loaded.
func tracksRelations(st *types.Struct) bool {
	for i := range st.NumFields() {
		f := st.Field(i)
		if !f.Embedded() || f.Name() != "Model" {
			continue
		}
		if n, ok := types.Unalias(f.Type()).(*types.Named); ok && n.Obj().Pkg() != nil &&
			n.Obj().Pkg().Path() == modelStatePkg && n.Obj().Name() == "Model" {
			return true
		}
	}

	return false
}

// sendsNull reports whether a relationship field on a tracked model is
// written as null once loaded with no match: pointer and interface fields
// tagged omitzero, except counts and has-one-of-many style options
// (internal/modelstate/json.go, responseFor).
func sendsNull(t types.Type, kind, opts string) bool {
	switch t.Underlying().(type) {
	case *types.Pointer, *types.Interface:
	default:
		return false
	}

	return kind != "count" && !strings.Contains(kind, "=") && hasOpt(opts, "omitzero")
}

func deref(t types.Type) types.Type {
	if p, ok := t.(*types.Pointer); ok {
		return p.Elem()
	}

	return t
}

func basic(t *types.Basic) *spec.Schema {
	info := t.Info()
	switch {
	case info&types.IsBoolean != 0:
		return &spec.Schema{Type: spec.Types{"boolean"}}
	case info&types.IsInteger != 0:
		s := &spec.Schema{Type: spec.Types{"integer"}}
		switch t.Kind() {
		case types.Int64, types.Uint64, types.Int, types.Uint:
			s.Format = "int64"
		case types.Int32, types.Uint32:
			s.Format = "int32"
		}
		return s
	case info&types.IsFloat != 0:
		return &spec.Schema{Type: spec.Types{"number"}}
	case info&types.IsString != 0:
		return &spec.Schema{Type: spec.Types{"string"}}
	}

	return &spec.Schema{}
}
