// Package apitokens authenticates API requests with a bearer token.
package apitokens

import (
	"crypto/sha256"
	"encoding/hex"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/models"
)

// User returns the user whose API token the request carries, or nil.
func User(r *web.Request) (*models.User, error) {
	token := r.BearerToken()
	if token == "" {
		return nil, nil
	}
	sum := sha256.Sum256([]byte(token))
	user, err := model.Query[models.User]().Where("api_token", "=", hex.EncodeToString(sum[:])).First(r)
	if db.IsNotFound(err) {
		return nil, nil
	}

	return &user, err
}
