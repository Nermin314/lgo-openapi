package routes

import (
	"app/models"

	"go.laravel.com/routing"
	"go.laravel.com/web"
)

func Channels(channel *routing.Channels) {
	channel.Private("example-channel", func(r *web.Request, user *models.User) (bool, error) {
		return true, nil
	})
}
