package url

import (
	"errors"

	model "github.com/GlebDurygin/go-url-shortener/internal/model/url"
)

var ErrNotFound = errors.New("URL not found")

var ErrConflict = errors.New("original URL already exists")

type URLRepository interface {
	Save(url, userID string) (string, error)

	FindByID(id string) (model.URLModel, error)

	SaveAll(urls []string, userID string) ([]string, error)

	FindByUserID(userID string) ([]model.URLModel, error)

	DeleteAll(shortURLs []string, userID string) error
}
