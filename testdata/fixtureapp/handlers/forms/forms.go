// Package forms holds request types that exercise every rule mapping. They
// aren't routed.
package forms

import (
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"

	"app/models"
)

const maxBio = 500

// SignUp exercises the rule catalogue.
type SignUp struct {
	Email    string                       `json:"email"`
	Password string                       `json:"password"`
	Website  string                       `json:"website"`
	Age      int                          `json:"age"`
	Score    float64                      `json:"score"`
	Tags     []string                     `json:"tags"`
	Pin      string                       `json:"pin"`
	Handle   string                       `json:"handle"`
	Role     string                       `json:"role"`
	TeamID   int64                        `json:"team_id"`
	Bio      validation.Sometimes[string] `json:"bio"`
	Code     string                       `json:"code"`
}

func (f *SignUp) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Email, rule.Required, rule.Email, model.Unique[models.User]()).Label("e-mail"),
		rule.Field(&f.Password, rule.Required, rule.Password, rule.Confirmed),
		rule.Field(&f.Website, rule.URL),
		rule.Field(&f.Age, rule.Required, rule.Between(18, 130)),
		rule.Field(&f.Score, rule.Min(0.5), rule.MultipleOf(0.5)),
		rule.Field(&f.Tags, rule.Max(5), rule.Distinct, rule.Each(rule.AlphaDash, rule.Max(20))),
		rule.Field(&f.Pin, rule.Digits(4)),
		rule.Field(&f.Handle, rule.Regex(`^@[a-z]+$`), rule.Lowercase),
		rule.Field(&f.Role, rule.NotIn("root", "admin").Message("Nice try.")),
		rule.Field(&f.TeamID, rule.Exists("posts", "id")),
		rule.Field(&f.Bio, rule.Required, rule.Max(maxBio)),
		rule.Field(&f.Code, rule.When(true, rule.Required), rule.ULID),
	)
}
