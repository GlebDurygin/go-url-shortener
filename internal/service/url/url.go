package url

import (
	"errors"
	"slices"
	"sync"

	"github.com/GlebDurygin/go-url-shortener/internal/middleware/logger"
	model "github.com/GlebDurygin/go-url-shortener/internal/model/url"
	repository "github.com/GlebDurygin/go-url-shortener/internal/repository/url"
	"go.uber.org/zap"
)

const deleteBatchSize = 10

type URLService interface {
	Save(url, userID string) (string, error)
	FindByID(id string) (model.URLModel, error)
	SaveAll(urls []string, userID string) ([]string, error)
	FindByUserID(userID string) ([]model.URLModel, error)
	DeleteAll(shortURLs []string, userID string)
}

type URLServiceImpl struct {
	repository repository.URLRepository
}

func NewURLService(repository repository.URLRepository) *URLServiceImpl {
	return &URLServiceImpl{repository: repository}
}

func (s *URLServiceImpl) Save(url, userID string) (string, error) {
	return s.repository.Save(url, userID)
}

func (s *URLServiceImpl) FindByID(id string) (model.URLModel, error) {
	return s.repository.FindByID(id)
}

func (s *URLServiceImpl) SaveAll(urls []string, userID string) ([]string, error) {
	return s.repository.SaveAll(urls, userID)
}

func (s *URLServiceImpl) FindByUserID(userID string) ([]model.URLModel, error) {
	urls, err := s.repository.FindByUserID(userID)
	if err != nil {
		return nil, err
	}

	activeURLs := make([]model.URLModel, 0, len(urls))
	for _, url := range urls {
		if !url.Deleted {
			activeURLs = append(activeURLs, url)
		}
	}
	return activeURLs, nil
}

func (s *URLServiceImpl) DeleteAll(shortURLs []string, userID string) {
	shortURLs = slices.Clone(shortURLs)

	go func() {
		if err := s.deleteAll(shortURLs, userID); err != nil {
			logger.Log.Error("delete user short URLs", zap.Error(err))
		}
	}()
}

func (s *URLServiceImpl) deleteAll(shortURLs []string, userID string) error {
	uniqueURLs := shortURLs[:0]
	uniqueURLSet := make(map[string]struct{}, len(shortURLs))
	for _, shortURL := range shortURLs {
		if _, exists := uniqueURLSet[shortURL]; exists {
			continue
		}
		uniqueURLSet[shortURL] = struct{}{}
		uniqueURLs = append(uniqueURLs, shortURL)
	}

	return s.deleteBatches(uniqueURLs, userID)
}

func (s *URLServiceImpl) deleteBatches(shortURLs []string, userID string) error {
	results := make(chan error)
	var wg sync.WaitGroup
	for batch := range slices.Chunk(shortURLs, deleteBatchSize) {
		wg.Go(func() {
			results <- s.repository.DeleteAll(batch, userID)
		})
	}

	go func() {
		wg.Wait()
		close(results)
	}()

	var result error
	for err := range results {
		result = errors.Join(result, err)
	}
	return result
}
