package routes

import (
	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"app/handlers/api/comments"
	"app/handlers/api/posts"
	"app/handlers/api/reports"
	"app/handlers/apitokens"
)

func API(route *routing.Router, cfg *config.Config) {
	route.Get("/version", version)

	route.Get("/posts", posts.Index).Name("posts.index")
	route.Get("/posts/{post:slug}", posts.Show).Name("posts.show")
	route.Get("/posts/{post}/comments/{comment}", comments.Show).Name("posts.comments.show").Where("comment", routing.Number)
	route.Post("/posts/{post}/reports", reports.Store).Name("posts.reports.store")
	route.Get("/posts/{post}/reports/{report}", reports.Show).Name("posts.reports.show")

	route.Middleware(auth.Via(apitokens.User)).Group(func(route *routing.Router) {
		route.Post("/posts", posts.Store).Name("posts.store")
		route.Patch("/posts/{post}", posts.Update).Name("posts.update")
		route.Delete("/posts/{post}", posts.Destroy).Name("posts.destroy")
		route.Post("/posts/{post}/comments", comments.Store).Name("posts.comments.store")
		route.Delete("/posts/{post}/comments/{comment}", comments.Destroy).Name("posts.comments.destroy")
	})
}

// version returns the framework version.
func version(*web.Request) *web.Response {
	return web.JSON(map[string]string{"laravel": laravel.Version})
}
