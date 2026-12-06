package url

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	model "github.com/GlebDurygin/go-url-shortener/internal/model/url"
	"github.com/GlebDurygin/go-url-shortener/internal/storage/url/inmemory"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

func TestURLServiceDeleteAll(t *testing.T) {
	deleteError := errors.New("delete failed")
	tests := []struct {
		name          string
		shortURLs     []string
		deleteError   error
		expectedBatch [][]string
	}{
		{
			"duplicate URLs",
			[]string{"first", "second", "first"},
			nil,
			[][]string{{"first", "second"}},
		},
		{
			"multiple batches with error",
			[]string{"1", "2", "3", "4", "5", "6", "7", "8", "9", "10", "11", "1"},
			deleteError,
			[][]string{{"1", "2", "3", "4", "5", "6", "7", "8", "9", "10"}, {"11"}},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			repository := &stubURLRepository{
				URLInMemoryStorage: inmemory.NewURLInMemoryStorage(),
				err:                test.deleteError,
			}
			service := NewURLService(repository, zap.NewNop())

			err := service.deleteAll(t.Context(), test.shortURLs, "user")

			require.ErrorIs(t, err, test.deleteError)
			assert.ElementsMatch(t, test.expectedBatch, repository.batches)
			for _, userID := range repository.userIDs {
				assert.Equal(t, "user", userID)
			}
		})
	}
}

func TestURLServiceFindActiveByUserID(t *testing.T) {
	storage := inmemory.NewURLInMemoryStorage()
	id, err := storage.Save(t.Context(), "https://practicum.yandex.ru/", "user")
	require.NoError(t, err)

	deletedID, err := storage.Save(t.Context(), "https://practicum.yandex.ru/go/", "user")
	require.NoError(t, err)
	require.NoError(t, storage.DeleteAll(t.Context(), []string{deletedID}, "user"))
	service := NewURLService(storage, zap.NewNop())

	actual, err := service.FindActiveByUserID(t.Context(), "user")

	require.NoError(t, err)
	assert.Equal(t, []model.URLModel{
		{
			ShortURL:    id,
			OriginalURL: "https://practicum.yandex.ru/",
			UserID:      "user",
		},
	}, actual)
}

type stubURLRepository struct {
	*inmemory.URLInMemoryStorage
	mutex   sync.Mutex
	batches [][]string
	userIDs []string
	err     error
}

func (s *stubURLRepository) DeleteAll(ctx context.Context, shortURLs []string, userID string) error {
	s.mutex.Lock()
	defer s.mutex.Unlock()

	s.batches = append(s.batches, shortURLs)
	s.userIDs = append(s.userIDs, userID)
	return s.err
}

func TestURLServiceDeleteAllSurvivesRequestCancellation(t *testing.T) {
	type contextKey struct{}
	ctx, cancel := context.WithCancel(context.WithValue(t.Context(), contextKey{}, "request-value"))
	defer cancel()
	repository := &deletionContextRepository{contexts: make(chan context.Context, 1), release: make(chan struct{})}
	t.Cleanup(func() { close(repository.release) })
	service := NewURLService(repository, zap.NewNop())
	service.DeleteAll(ctx, []string{"id"}, "user")
	cancel()

	select {
	case deletionContext := <-repository.contexts:
		require.NoError(t, deletionContext.Err())
		require.Equal(t, "request-value", deletionContext.Value(contextKey{}))
		deadline, ok := deletionContext.Deadline()
		require.True(t, ok)
		require.Positive(t, time.Until(deadline))
		require.LessOrEqual(t, time.Until(deadline), 5*time.Second)
	case <-time.After(time.Second):
		t.Fatal("deletion did not reach repository")
	}
}

type deletionContextRepository struct {
	*inmemory.URLInMemoryStorage
	contexts chan context.Context
	release  chan struct{}
}

func (s *deletionContextRepository) DeleteAll(ctx context.Context, _ []string, _ string) error {
	s.contexts <- ctx
	<-s.release
	return ctx.Err()
}

func TestURLServiceRejectsEmptyUserID(t *testing.T) {
	service := NewURLService(nil, zap.NewNop())
	id, err := service.Save(t.Context(), "https://example.com", "")
	require.ErrorIs(t, err, model.ErrEmptyUserID)
	require.Empty(t, id)

	ids, err := service.SaveAll(t.Context(), []string{"https://example.com"}, "")
	require.ErrorIs(t, err, model.ErrEmptyUserID)
	require.Empty(t, ids)
}
