package apitokens

import (
	"go.laravel.com/auth"
	"go.laravel.com/web"

	"app/models"
)

// Admins tries the X-Admin-Key header, then the api_key query parameter, then
// the session, and lets guests through (Laravel Go v0.4.0 request guard
// chains). Not routed: the generator's tests read it.
var Admins = auth.Via(AdminHeader).Or(AdminQuery).OrSession().Optional()

// AdminHeader reads the X-Admin-Key header.
func AdminHeader(r *web.Request) (*models.Admin, error) {
	return admin(r.Header.Get("X-Admin-Key"))
}

// AdminQuery reads the api_key query parameter.
func AdminQuery(r *web.Request) (*models.Admin, error) {
	return admin(r.URL.Query().Get("api_key"))
}

func admin(key string) (*models.Admin, error) {
	if key == "" {
		return nil, nil
	}

	return &models.Admin{APIKey: &key}, nil
}
