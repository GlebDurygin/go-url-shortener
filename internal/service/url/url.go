package url

import (
	"context"
	"errors"
	"slices"
	"sync"
	"time"

	model "github.com/GlebDurygin/go-url-shortener/internal/model/url"
	repository "github.com/GlebDurygin/go-url-shortener/internal/repository/url"
	"go.uber.org/zap"
)

const deleteBatchSize = 10

type URLService interface {
	Save(ctx context.Context, url, userID string) (string, error)
	FindByID(ctx context.Context, id string) (model.URLModel, error)
	SaveAll(ctx context.Context, urls []string, userID string) ([]string, error)
	FindByUserID(ctx context.Context, userID string) ([]model.URLModel, error)
	DeleteAll(ctx context.Context, shortURLs []string, userID string)
}

type URLServiceImpl struct {
	repository repository.URLRepository
	logger     *zap.Logger
}

func NewURLService(repository repository.URLRepository, logger *zap.Logger) *URLServiceImpl {
	return &URLServiceImpl{repository: repository, logger: logger}
}

func (s *URLServiceImpl) Save(ctx context.Context, url, userID string) (string, error) {
	return s.repository.Save(ctx, url, userID)
}

func (s *URLServiceImpl) FindByID(ctx context.Context, id string) (model.URLModel, error) {
	return s.repository.FindByID(ctx, id)
}

func (s *URLServiceImpl) SaveAll(ctx context.Context, urls []string, userID string) ([]string, error) {
	return s.repository.SaveAll(ctx, urls, userID)
}

func (s *URLServiceImpl) FindByUserID(ctx context.Context, userID string) ([]model.URLModel, error) {
	urls, err := s.repository.FindByUserID(ctx, userID)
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

func (s *URLServiceImpl) DeleteAll(ctx context.Context, shortURLs []string, userID string) {
	shortURLs = slices.Clone(shortURLs)
	ctx = context.WithoutCancel(ctx)

	go func() {
		ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		if err := s.deleteAll(ctx, shortURLs, userID); err != nil {
			s.logger.Error("delete user short URLs", zap.Error(err))
		}
	}()
}

func (s *URLServiceImpl) deleteAll(ctx context.Context, shortURLs []string, userID string) error {
	uniqueURLs := shortURLs[:0]
	uniqueURLSet := make(map[string]struct{}, len(shortURLs))
	for _, shortURL := range shortURLs {
		if _, exists := uniqueURLSet[shortURL]; exists {
			continue
		}
		uniqueURLSet[shortURL] = struct{}{}
		uniqueURLs = append(uniqueURLs, shortURL)
	}

	return s.deleteBatches(ctx, uniqueURLs, userID)
}

func (s *URLServiceImpl) deleteBatches(ctx context.Context, shortURLs []string, userID string) error {
	results := make(chan error)
	var wg sync.WaitGroup
	for batch := range slices.Chunk(shortURLs, deleteBatchSize) {
		wg.Go(func() {
			results <- s.repository.DeleteAll(ctx, batch, userID)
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
