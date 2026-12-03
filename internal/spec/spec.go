// Package spec holds the subset of OpenAPI 3.1 that the generator writes.
//
// The types are our own so that applications importing the runtime package
// pull in no OpenAPI library.
package spec

import "encoding/json"

// Version is the OpenAPI version written to every document.
const Version = "3.1.0"

type Document struct {
	OpenAPI    string               `json:"openapi"`
	Info       Info                 `json:"info"`
	Servers    []Server             `json:"servers,omitempty"`
	Tags       []Tag                `json:"tags,omitempty"`
	Paths      map[string]*PathItem `json:"paths"`
	Components *Components          `json:"components,omitempty"`
}

type Info struct {
	Title       string `json:"title"`
	Version     string `json:"version"`
	Description string `json:"description,omitempty"`
}

type Server struct {
	URL string `json:"url"`
}

type Tag struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
}

type PathItem struct {
	Get     *Operation `json:"get,omitempty"`
	Put     *Operation `json:"put,omitempty"`
	Post    *Operation `json:"post,omitempty"`
	Patch   *Operation `json:"patch,omitempty"`
	Delete  *Operation `json:"delete,omitempty"`
	Options *Operation `json:"options,omitempty"`
}

// Set stores op under the lower- or upper-case HTTP method. It reports false
// for methods OpenAPI path items can't hold here (HEAD is implied by GET).
func (p *PathItem) Set(method string, op *Operation) bool {
	switch method {
	case "GET", "get":
		p.Get = op
	case "PUT", "put":
		p.Put = op
	case "POST", "post":
		p.Post = op
	case "PATCH", "patch":
		p.Patch = op
	case "DELETE", "delete":
		p.Delete = op
	case "OPTIONS", "options":
		p.Options = op
	default:
		return false
	}

	return true
}

// Operations returns the item's operations keyed by lower-case method.
func (p *PathItem) Operations() map[string]*Operation {
	all := map[string]*Operation{"get": p.Get, "put": p.Put, "post": p.Post, "patch": p.Patch, "delete": p.Delete, "options": p.Options}
	for m, op := range all {
		if op == nil {
			delete(all, m)
		}
	}

	return all
}

type Operation struct {
	OperationID string                `json:"operationId,omitempty"`
	Tags        []string              `json:"tags,omitempty"`
	Summary     string                `json:"summary,omitempty"`
	Description string                `json:"description,omitempty"`
	Handler     string                `json:"x-lgo-handler,omitempty"`
	Parameters  []Parameter           `json:"parameters,omitempty"`
	RequestBody *RequestBody          `json:"requestBody,omitempty"`
	Responses   map[string]*Response  `json:"responses,omitempty"`
	Security    []map[string][]string `json:"security,omitempty"`
}

type Parameter struct {
	Name        string  `json:"name"`
	In          string  `json:"in"`
	Required    bool    `json:"required,omitempty"`
	Description string  `json:"description,omitempty"`
	Schema      *Schema `json:"schema,omitempty"`
}

type RequestBody struct {
	Required bool                 `json:"required,omitempty"`
	Content  map[string]MediaType `json:"content"`
}

type Response struct {
	Ref         string               `json:"$ref,omitempty"`
	Description string               `json:"description,omitempty"`
	Headers     map[string]Header    `json:"headers,omitempty"`
	Content     map[string]MediaType `json:"content,omitempty"`
}

// Header describes a response header.
type Header struct {
	Description string  `json:"description,omitempty"`
	Schema      *Schema `json:"schema"`
}

type MediaType struct {
	Schema  *Schema `json:"schema,omitempty"`
	Example any     `json:"example,omitempty"`
}

type Components struct {
	Schemas         map[string]*Schema         `json:"schemas,omitempty"`
	Responses       map[string]*Response       `json:"responses,omitempty"`
	SecuritySchemes map[string]*SecurityScheme `json:"securitySchemes,omitempty"`
}

type SecurityScheme struct {
	Type        string `json:"type"`
	Scheme      string `json:"scheme,omitempty"`
	In          string `json:"in,omitempty"`
	Name        string `json:"name,omitempty"`
	Description string `json:"description,omitempty"`
}

// Schema is a JSON Schema (2020-12, as OpenAPI 3.1 uses it). It grows as the
// generator learns more types.
type Schema struct {
	Ref                  string    `json:"$ref,omitempty"`
	Type                 Types     `json:"type,omitempty"`
	Format               string    `json:"format,omitempty"`
	Description          string    `json:"description,omitempty"`
	Enum                 []any     `json:"enum,omitempty"`
	Default              any       `json:"default,omitempty"`
	Minimum              *float64  `json:"minimum,omitempty"`
	Maximum              *float64  `json:"maximum,omitempty"`
	MinLength            *int      `json:"minLength,omitempty"`
	MaxLength            *int      `json:"maxLength,omitempty"`
	Pattern              string    `json:"pattern,omitempty"`
	Items                *Schema   `json:"items,omitempty"`
	AdditionalProperties *Schema   `json:"additionalProperties,omitempty"`
	Examples             []any     `json:"examples,omitempty"`
	AnyOf                []*Schema `json:"anyOf,omitempty"`
	MinItems             *int      `json:"minItems,omitempty"`
	MaxItems             *int      `json:"maxItems,omitempty"`
	Not                  *Schema   `json:"not,omitempty"`
	MultipleOf           *float64  `json:"multipleOf,omitempty"`
	UniqueItems          bool      `json:"uniqueItems,omitempty"`
	Properties           *Props    `json:"properties,omitempty"`
	Required             []string  `json:"required,omitempty"`
}

// Types is a schema's "type": one name marshals as a string, several (such as
// ["string", "null"]) as an array.
type Types []string

func (t Types) MarshalJSON() ([]byte, error) {
	if len(t) == 1 {
		return json.Marshal(t[0])
	}

	return json.Marshal([]string(t))
}

func (t *Types) UnmarshalJSON(b []byte) error {
	var one string
	if err := json.Unmarshal(b, &one); err == nil {
		*t = Types{one}
		return nil
	}

	return json.Unmarshal(b, (*[]string)(t))
}
