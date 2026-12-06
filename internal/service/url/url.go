package url

import (
	"context"
	"time"

	"github.com/GlebDurygin/go-url-shortener/internal/batch"
	model "github.com/GlebDurygin/go-url-shortener/internal/model/url"
	repository "github.com/GlebDurygin/go-url-shortener/internal/repository/url"
	"go.uber.org/zap"
)

type URLService interface {
	Save(ctx context.Context, url, userID string) (string, error)
	FindByID(ctx context.Context, id string) (model.URLModel, error)
	SaveAll(ctx context.Context, urls []string, userID string) ([]string, error)
	FindActiveByUserID(ctx context.Context, userID string) ([]model.URLModel, error)
	DeleteAll(ctx context.Context, shortURLs []string, userID string) error
}

type URLServiceImpl struct {
	repository     repository.URLRepository
	logger         *zap.Logger
	deletionWorker *batch.Worker[model.URLDeletionModel]
}

func NewURLService(repository repository.URLRepository, logger *zap.Logger, config batch.Config) (*URLServiceImpl, error) {
	s := &URLServiceImpl{repository: repository, logger: logger}
	worker, err := batch.New(config, s.deleteBatch)

	if err != nil {
		return nil, err
	}

	s.deletionWorker = worker
	return s, nil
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

func (s *URLServiceImpl) FindActiveByUserID(ctx context.Context, userID string) ([]model.URLModel, error) {
	return s.repository.FindActiveByUserID(ctx, userID)
}

func (s *URLServiceImpl) DeleteAll(ctx context.Context, shortURLs []string, userID string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if len(shortURLs) == 0 {
		return nil
	}
	items := make([]model.URLDeletionModel, len(shortURLs))
	for i, shortURL := range shortURLs {
		items[i] = model.URLDeletionModel{ShortURL: shortURL, UserID: userID}
	}
	return s.deletionWorker.Enqueue(ctx, items)
}

func (s *URLServiceImpl) Close() {
	s.deletionWorker.Close()
}

func (s *URLServiceImpl) deleteBatch(items []model.URLDeletionModel) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := s.repository.DeleteAll(ctx, items); err != nil {
		s.logger.Error("delete user short URLs", zap.Error(err))
	}
}
