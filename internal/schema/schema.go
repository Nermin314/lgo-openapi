// Package schema turns Go types into JSON Schemas for components/schemas.
package schema

import (
	"go/types"

	"github.com/Nermin314/lgo-openapi/internal/spec"
)

// Registry converts types and collects the named schemas they reference.
type Registry struct {
	Components map[string]*spec.Schema
	names      map[string]string // type string → component name
}

func NewRegistry() *Registry {
	return &Registry{Components: map[string]*spec.Schema{}, names: map[string]string{}}
}

// For returns the schema for t: a $ref for named structs, inline otherwise.
func (r *Registry) For(t types.Type) *spec.Schema {
	switch t := t.(type) {
	case *types.Pointer:
		return r.For(t.Elem())
	case *types.Slice:
		return &spec.Schema{Type: spec.Types{"array"}, Items: r.For(t.Elem())}
	case *types.Map:
		return &spec.Schema{Type: spec.Types{"object"}}
	case *types.Basic:
		return basic(t)
	case *types.Named:
		if _, ok := t.Underlying().(*types.Struct); ok {
			return r.ref(t)
		}
		return r.For(t.Underlying())
	}

	return &spec.Schema{}
}

// ref registers a named struct (placeholder body until Phase 3).
func (r *Registry) ref(t *types.Named) *spec.Schema {
	key := types.TypeString(t, nil)
	name, ok := r.names[key]
	if !ok {
		name = Name(t)
		r.names[key] = name
		r.Components[name] = &spec.Schema{Type: spec.Types{"object"}, Description: key}
	}

	return &spec.Schema{Ref: "#/components/schemas/" + name}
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
