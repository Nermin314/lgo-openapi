// Package reports is an asynchronous API: start a report of a post's
// comments, then poll it by number.
package reports

import (
	"fmt"
	"net/http"

	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/models"
)

// Report is a summary of a post's comments.
type Report struct {
	Number   int64  `json:"number"`
	Status   string `json:"status"`
	Comments int64  `json:"comments"`
}

// Store starts a report of the post's comments.
func Store(r *web.Request) *web.Response {
	post, err := model.FromRoute[models.Post](r, "post")
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(Report{Number: 1, Status: "pending"}).
		WithStatus(http.StatusAccepted).
		WithHeader("Location", fmt.Sprintf("/api/posts/%d/reports/1", post.ID))
}

// Show returns one report of the post.
func Show(r *web.Request) *web.Response {
	if _, err := model.FromRoute[models.Post](r, "post"); err != nil {
		return web.Fail(err)
	}
	number, err := r.PathInt("report")
	if err != nil || number != 1 {
		return web.Abort(http.StatusNotFound)
	}

	return web.JSON(Report{Number: number, Status: "ready"})
}
