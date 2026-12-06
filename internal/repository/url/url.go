package url

import (
	"context"

	model "github.com/GlebDurygin/go-url-shortener/internal/model/url"
)

type URLRepository interface {
	Save(ctx context.Context, url, userID string) (string, error)

	FindByID(ctx context.Context, id string) (model.URLModel, error)

	SaveAll(ctx context.Context, urls []string, userID string) ([]string, error)

	FindActiveByUserID(ctx context.Context, userID string) ([]model.URLModel, error)

	DeleteAll(ctx context.Context, shortURLs []string, userID string) error
}
