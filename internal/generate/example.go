package generate

import (
	"bytes"
	"encoding/json"
	"slices"
	"strings"

	"github.com/Nermin314/lgo-openapi/internal/spec"
)

// addExamples gives every JSON response without an example one built from
// its schema. Viewers otherwise invent examples that include optional fields,
// such as relations the endpoint never loads.
func addExamples(doc *spec.Document) {
	if doc.Components == nil {
		return
	}
	for _, item := range doc.Paths {
		for _, op := range item.Operations() {
			for _, r := range op.Responses {
				if r.Ref != "" {
					continue
				}
				for ct, mt := range r.Content {
					if mt.Example != nil || mt.Schema == nil || !strings.Contains(ct, "json") {
						continue
					}
					mt.Example = example(doc.Components.Schemas, mt.Schema, 0, map[string]bool{})
					r.Content[ct] = mt
				}
			}
		}
	}
}

// example builds a value matching s that lists only required properties.
func example(defs map[string]*spec.Schema, s *spec.Schema, depth int, seen map[string]bool) any {
	if s == nil || depth > 6 {
		return nil
	}
	if s.Ref != "" {
		name := strings.TrimPrefix(s.Ref, "#/components/schemas/")
		if seen[name] {
			return nil
		}
		seen[name] = true
		defer delete(seen, name)

		return example(defs, defs[name], depth+1, seen)
	}
	if len(s.Examples) > 0 {
		return s.Examples[0]
	}
	if len(s.Enum) > 0 {
		return s.Enum[0]
	}
	if len(s.AnyOf) > 0 {
		return example(defs, s.AnyOf[0], depth, seen)
	}
	if s.Default != nil {
		return s.Default
	}
	kind := ""
	for _, t := range s.Type {
		if t == "null" {
			return nil
		}
		kind = t
	}
	switch kind {
	case "object":
		out := &object{}
		if s.Properties.Len() == 0 && s.AdditionalProperties != nil {
			out.set("key", example(defs, s.AdditionalProperties, depth+1, seen))
		}
		for _, k := range s.Properties.Keys() { // property order, required only
			if slices.Contains(s.Required, k) {
				out.set(k, example(defs, s.Properties.Get(k), depth+1, seen))
			}
		}
		return out
	case "array":
		return []any{example(defs, s.Items, depth+1, seen)}
	case "integer":
		if s.Minimum != nil {
			return int64(*s.Minimum)
		}
		return 1
	case "number":
		if s.Minimum != nil {
			return *s.Minimum
		}
		return 1.5
	case "boolean":
		return true
	case "string":
		switch s.Format {
		case "date-time":
			return "2026-01-01T12:00:00Z"
		case "date":
			return "2026-01-01"
		case "uuid":
			return "01938a6e-7c3b-7f1a-9d2e-5b4c3a2f1e0d"
		case "email":
			return "ada@example.com"
		case "uri":
			return "https://example.com"
		}
		return "string"
	}

	return nil
}

// object is a JSON object that keeps its keys in insertion order.
type object struct {
	keys []string
	vals []any
}

func (o *object) set(k string, v any) {
	o.keys = append(o.keys, k)
	o.vals = append(o.vals, v)
}

func (o *object) MarshalJSON() ([]byte, error) {
	var b bytes.Buffer
	b.WriteByte('{')
	for i, k := range o.keys {
		if i > 0 {
			b.WriteByte(',')
		}
		kb, _ := json.Marshal(k)
		vb, err := json.Marshal(o.vals[i])
		if err != nil {
			return nil, err
		}
		b.Write(kb)
		b.WriteByte(':')
		b.Write(vb)
	}
	b.WriteByte('}')

	return b.Bytes(), nil
}
