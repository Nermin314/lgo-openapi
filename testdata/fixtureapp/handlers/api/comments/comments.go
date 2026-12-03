// Package comments is the JSON API for comments on posts.
package comments

import (
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/models"
)

// NewComment is the body for adding a comment.
type NewComment struct {
	Body string `json:"body"`
}

func (f *NewComment) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Body, rule.Required, rule.Min(2), rule.Max(2000)),
	)
}

// Store adds a comment to the post.
func Store(r *web.Request) *web.Response {
	post, err := model.FromRoute[models.Post](r, "post")
	if err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[NewComment]()
	if err != nil {
		return web.Fail(err)
	}
	comment := models.Comment{PostID: post.ID, UserID: r.User[models.User]().ID, Body: form.Body}
	if err := model.Create(r, &comment); err != nil {
		return web.Fail(err)
	}

	return web.Created(comment)
}

// Show returns one comment on the post.
func Show(r *web.Request) *web.Response {
	post, err := model.FromRoute[models.Post](r, "post")
	if err != nil {
		return web.Fail(err)
	}
	comment, err := model.Query[models.Comment]().WhereEq("post_id", post.ID).FromRoute(r, "comment")
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(comment)
}

// Destroy deletes a comment from the post.
func Destroy(r *web.Request) *web.Response {
	comment, err := find(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := model.Delete(r, &comment); err != nil {
		return web.Fail(err)
	}

	return web.NoContent()
}

// find loads the {comment} on the {post}. Real apps keep lookups like this
// in helpers; the generator has to follow them.
func find(r *web.Request) (models.Comment, error) {
	post, err := model.FromRoute[models.Post](r, "post")
	if err != nil {
		return models.Comment{}, err
	}

	return model.Query[models.Comment]().WhereEq("post_id", post.ID).FromRoute(r, "comment")
}
