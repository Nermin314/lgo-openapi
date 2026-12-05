package reports

import (
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"
)

// Rename validates an inline struct with rules passed to r.ValidateInto
// (framework v0.2.0+). Not routed: the analyzer tests call it directly.
func Rename(r *web.Request) *web.Response {
	var form struct {
		Title string `json:"title"`
	}
	if err := r.ValidateInto(&form, rule.Field(&form.Title, rule.Required, rule.Max(255))); err != nil {
		return web.Fail(err)
	}

	return web.NoContent()
}

type retitle struct {
	Title string `json:"title"`
}

// Retitle is Rename with a named error bag.
func Retitle(r *web.Request) *web.Response {
	var form retitle
	if err := r.ValidateInInto("retitle", &form, rule.Field(&form.Title, rule.Required)); err != nil {
		return web.Fail(err)
	}

	return web.NoContent()
}
