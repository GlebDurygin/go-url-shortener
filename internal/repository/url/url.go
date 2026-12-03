package url

import model "github.com/GlebDurygin/go-url-shortener/internal/model/url"

type URLRepository interface {
	Save(url, userID string) (string, error)

	FindByID(id string) (model.URLModel, error)

	SaveAll(urls []string, userID string) ([]string, error)

	FindByUserID(userID string) ([]model.URLModel, error)

	DeleteAll(shortURLs []string, userID string) error
}
