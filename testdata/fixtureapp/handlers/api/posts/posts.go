// Package posts is the JSON API for blog posts.
package posts

import (
	"net/http"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/models"
)

// PostFilters narrows the post listing.
type PostFilters struct {
	Status string `json:"status"`
	Search string `json:"search"`
}

func (f *PostFilters) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Status, rule.In("draft", "published")),
		rule.Field(&f.Search, rule.Max(100)),
	)
}

// NewPost is the body for creating a post.
type NewPost struct {
	Title  string  `json:"title"`
	Slug   string  `json:"slug"`
	Body   *string `json:"body"`
	Status string  `json:"status"`
}

func (f *NewPost) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Title, rule.Required, rule.Between(3, 255)),
		rule.Field(&f.Slug, rule.Required, rule.Max(255), model.Unique[models.Post]("slug")),
		rule.Field(&f.Body, rule.Max(10000)),
		rule.Field(&f.Status, rule.Required, rule.In("draft", "published")),
	)
}

// EditPost is the body for changing a post; omitted fields stay as they are.
type EditPost struct {
	Title  validation.Sometimes[string]  `json:"title"`
	Body   validation.Sometimes[*string] `json:"body"`
	Status validation.Sometimes[string]  `json:"status"`
}

func (f *EditPost) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Title, rule.Required, rule.Between(3, 255)),
		rule.Field(&f.Body, rule.Max(10000)),
		rule.Field(&f.Status, rule.Required, rule.In("draft", "published")),
	)
}

// Index lists posts, newest first, 15 per page.
func Index(r *web.Request) *web.Response {
	filters, err := r.Query[PostFilters]()
	if err != nil {
		return web.Fail(err)
	}
	query := model.Query[models.Post]().Latest("created_at")
	if filters.Status != "" {
		query = query.WhereEq("status", filters.Status)
	}
	posts, err := query.Paginate(r, r.Page(15))
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(posts)
}

// Show returns one post with its comments.
func Show(r *web.Request) *web.Response {
	post, err := model.FromRoute[models.Post](r, "post")
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(post)
}

// Store creates a post owned by the authenticated user.
func Store(r *web.Request) *web.Response {
	form, err := r.Validate[NewPost]()
	if err != nil {
		return web.Fail(err)
	}
	user := r.User[models.User]()
	post := models.Post{UserID: user.ID, Title: form.Title, Slug: form.Slug, Body: form.Body, Status: form.Status}
	if err := model.Create(r, &post); err != nil {
		return web.Fail(err)
	}

	return web.Created(post)
}

// Update changes the fields the request sends.
func Update(r *web.Request) *web.Response {
	post, err := model.FromRoute[models.Post](r, "post")
	if err != nil {
		return web.Fail(err)
	}
	if post.UserID != r.User[models.User]().ID {
		return web.Abort(http.StatusForbidden)
	}
	form, err := r.Validate[EditPost]()
	if err != nil {
		return web.Fail(err)
	}
	if err := model.Update(r, &post, db.Values{"title": form.Title, "body": form.Body, "status": form.Status}); err != nil {
		return web.Fail(err)
	}

	return web.JSON(post)
}

// Destroy deletes a post.
func Destroy(r *web.Request) *web.Response {
	post, err := model.FromRoute[models.Post](r, "post")
	if err != nil {
		return web.Fail(err)
	}
	if post.UserID != r.User[models.User]().ID {
		return web.Abort(http.StatusForbidden)
	}
	if err := model.Delete(r, &post); err != nil {
		return web.Fail(err)
	}

	return web.NoContent()
}
