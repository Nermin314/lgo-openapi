package rules

import (
	"fmt"
	"go/types"
	"reflect"
	"slices"
	"strings"

	"github.com/Nermin314/lgo-openapi/internal/source"
	"github.com/Nermin314/lgo-openapi/internal/spec"
)

// ulidPattern matches a ULID in Crockford base32.
const ulidPattern = "^[0-7][0-9A-HJKMNP-TV-Za-hjkmnp-tv-z]{25}$"

// Result is what a field's rules mean for its schema.
type Result struct {
	Required bool     // a presence rule: the field must be sent
	Notes    []string // sentences for the description
	HasRules bool
}

// ApplyStruct applies t's Rules() to the object schema s built for it: it
// constrains each property and lists the required ones. It returns notes
// about rules it couldn't read.
func ApplyStruct(prog *source.Program, t *types.Named, s *spec.Schema) []string {
	fields, notes := Parse(prog, t)
	if st, ok := t.Underlying().(*types.Struct); ok {
		ApplyFields(prog, st, fields, s)
	}

	return notes
}

// ApplyFields applies parsed field rules to s, the object schema built for st.
func ApplyFields(prog *source.Program, st *types.Struct, fields []Field, s *spec.Schema) {
	if len(fields) == 0 {
		return
	}
	for _, f := range fields {
		name, ft, ok := jsonField(st, f.GoName)
		if !ok {
			continue
		}
		prop := s.Properties.Get(name)
		if prop == nil {
			continue
		}
		c := *prop
		res := Apply(prog, &c, f.Rules, name)
		sometimes, inner := sometimesOf(ft)
		switch {
		case sometimes && res.Required:
			res.Notes = append([]string{"Optional. If sent, must not be empty."}, res.Notes...)
		case sometimes && isPointer(inner):
			res.Notes = append([]string{"Optional. `null` clears it."}, res.Notes...)
		case sometimes:
			res.Notes = append([]string{"Optional."}, res.Notes...)
		case res.Required && !slices.Contains(s.Required, name):
			s.Required = append(s.Required, name)
		}
		describe(&c, res.Notes)
		s.Properties.Set(name, &c)
	}
	// Keep required in property order.
	slices.SortStableFunc(s.Required, func(a, b string) int {
		return slices.Index(s.Properties.Keys(), a) - slices.Index(s.Properties.Keys(), b)
	})
}

// Apply turns rules into keywords on s, a property schema. field is the
// property's JSON name, used in messages.
func Apply(prog *source.Program, s *spec.Schema, rules []Rule, field string) Result {
	var res Result
	kind := kindOf(s)
	for _, r := range rules {
		res.HasRules = true
		switch r.Name {
		case "Required", "Filled", "Present", "Accepted":
			res.Required = true
		case "Min":
			setMin(s, kind, num(r, 0))
		case "Max":
			setMax(s, kind, num(r, 0))
		case "Between":
			setMin(s, kind, num(r, 0))
			setMax(s, kind, num(r, 1))
		case "Size":
			setMin(s, kind, num(r, 0))
			setMax(s, kind, num(r, 0))
		case "In":
			s.Enum = append(s.Enum, r.Args...)
		case "NotIn":
			s.Not = &spec.Schema{Enum: r.Args}
		case "Email":
			s.Format = "email"
		case "URL", "URLSchemes":
			s.Format = "uri"
		case "UUID", "UUIDVersion":
			s.Format = "uuid"
		case "ULID":
			s.Pattern = ulidPattern
		case "Date":
			s.Format = "date"
		case "DateTime":
			s.Format = "date-time"
		case "Password":
			s.Format = "password"
		case "Regex":
			if p, ok := str(r, 0); ok {
				s.Pattern = p
			}
		case "Alpha":
			s.Pattern = `^[\p{L}\p{M}]+$`
		case "AlphaNum":
			s.Pattern = `^[\p{L}\p{M}\p{N}]+$`
		case "AlphaDash":
			s.Pattern = `^[\p{L}\p{M}\p{N}_-]+$`
		case "ASCII":
			s.Pattern = `^[\x00-\x7F]*$`
		case "HexColor":
			s.Pattern = `^#([0-9a-fA-F]{3}){1,2}$|^#([0-9a-fA-F]{4}){1,2}$`
		case "Digits":
			s.Pattern = fmt.Sprintf("^[0-9]{%d}$", int(num(r, 0)))
		case "DigitsBetween":
			s.Pattern = fmt.Sprintf("^[0-9]{%d,%d}$", int(num(r, 0)), int(num(r, 1)))
		case "Integer":
			if kind == "number" {
				s.Type = replaceType(s.Type, "number", "integer")
			}
		case "MultipleOf":
			v := num(r, 0)
			s.MultipleOf = &v
		case "Distinct":
			s.UniqueItems = true
		case "IP":
			res.Notes = append(res.Notes, "An IP address.")
		case "Lowercase":
			res.Notes = append(res.Notes, "Lowercase only.")
		case "Uppercase":
			res.Notes = append(res.Notes, "Uppercase only.")
		case "StartsWith":
			res.Notes = append(res.Notes, "Must start with "+list(r.Args)+".")
		case "EndsWith":
			res.Notes = append(res.Notes, "Must end with "+list(r.Args)+".")
		case "Confirmed":
			res.Notes = append(res.Notes, "Must match `"+field+"_confirmation`.")
		case "Unique", "Exists":
			// model.Unique[T](column...) or rule.Unique(table, column).
			table, col := "", field
			if r.Model != nil {
				table = TableName(prog, r.Model)
				if c, ok := str(r, 0); ok && c != "" {
					col = c
				}
			} else if t, ok := str(r, 0); ok {
				table = t
				if c, ok := str(r, 1); ok && c != "" {
					col = c
				}
			}
			if table != "" {
				msg := "Must be unique in `%s.%s`."
				if r.Name == "Exists" {
					msg = "Must exist in `%s.%s`."
				}
				res.Notes = append(res.Notes, fmt.Sprintf(msg, table, col))
			}
		case "Each":
			if s.Items != nil {
				items := *s.Items
				inner := Apply(prog, &items, r.Inner, field+".*")
				describe(&items, inner.Notes)
				s.Items = &items
			}
		case "When":
			res.Notes = append(res.Notes, "Has conditional rules.")
		}
	}

	return res
}

func describe(s *spec.Schema, notes []string) {
	if len(notes) == 0 {
		return
	}
	text := strings.Join(notes, " ")
	if s.Description != "" {
		text = s.Description + " " + text
	}
	s.Description = text
}

// kindOf returns the schema's non-null type, or "".
func kindOf(s *spec.Schema) string {
	for _, t := range s.Type {
		if t != "null" {
			return t
		}
	}

	return ""
}

func setMin(s *spec.Schema, kind string, v float64) {
	switch kind {
	case "string":
		n := int(v)
		s.MinLength = &n
	case "integer", "number":
		s.Minimum = &v
	case "array":
		n := int(v)
		s.MinItems = &n
	}
}

func setMax(s *spec.Schema, kind string, v float64) {
	switch kind {
	case "string":
		n := int(v)
		s.MaxLength = &n
	case "integer", "number":
		s.Maximum = &v
	case "array":
		n := int(v)
		s.MaxItems = &n
	}
}

func replaceType(ts spec.Types, from, to string) spec.Types {
	out := slices.Clone(ts)
	for i, t := range out {
		if t == from {
			out[i] = to
		}
	}

	return out
}

func num(r Rule, i int) float64 {
	if i >= len(r.Args) {
		return 0
	}
	switch v := r.Args[i].(type) {
	case int64:
		return float64(v)
	case float64:
		return v
	}

	return 0
}

func str(r Rule, i int) (string, bool) {
	if i >= len(r.Args) {
		return "", false
	}
	s, ok := r.Args[i].(string)

	return s, ok
}

func list(args []any) string {
	var parts []string
	for _, a := range args {
		parts = append(parts, fmt.Sprintf("`%v`", a))
	}

	return strings.Join(parts, " or ")
}

// jsonField returns the JSON name and type of the struct field goName.
func jsonField(st *types.Struct, goName string) (string, types.Type, bool) {
	for i := range st.NumFields() {
		f := st.Field(i)
		if f.Name() != goName {
			continue
		}
		name, _, _ := strings.Cut(reflect.StructTag(st.Tag(i)).Get("json"), ",")
		if name == "-" {
			return "", nil, false
		}
		if name == "" {
			name = f.Name()
		}
		return name, f.Type(), true
	}

	return "", nil, false
}

// sometimesOf reports whether t is validation.Sometimes[T], and returns T.
func sometimesOf(t types.Type) (bool, types.Type) {
	n, ok := t.(*types.Named)
	if !ok || n.Obj().Pkg() == nil || n.Obj().Pkg().Path() != validationPkg || n.Obj().Name() != "Sometimes" {
		return false, t
	}

	return true, n.TypeArgs().At(0)
}

func isPointer(t types.Type) bool {
	_, ok := t.(*types.Pointer)

	return ok
}
