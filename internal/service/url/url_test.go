package url

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/GlebDurygin/go-url-shortener/internal/batch"
	model "github.com/GlebDurygin/go-url-shortener/internal/model/url"
	"github.com/GlebDurygin/go-url-shortener/internal/storage/url/inmemory"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"
)

func TestURLServiceFindActiveByUserID(t *testing.T) {
	storage := inmemory.NewURLInMemoryStorage()
	id, err := storage.Save(t.Context(), "https://practicum.yandex.ru/", "user")
	require.NoError(t, err)

	deletedID, err := storage.Save(t.Context(), "https://practicum.yandex.ru/go/", "user")
	require.NoError(t, err)
	require.NoError(t, storage.DeleteAll(t.Context(), []model.URLDeletionModel{{ShortURL: deletedID, UserID: "user"}}))
	service, err := NewURLService(storage, zap.NewNop(), batch.Config{QueueSize: 4, BatchSize: 10, FlushInterval: time.Hour})
	require.NoError(t, err)
	t.Cleanup(service.Close)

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

func TestURLServiceCombinesDeletionRequests(t *testing.T) {
	repository := &recordingRepository{calls: make(chan []model.URLDeletionModel, 4)}
	service, err := NewURLService(repository, zap.NewNop(), batch.Config{QueueSize: 4, BatchSize: 3, FlushInterval: time.Hour})
	require.NoError(t, err)
	t.Cleanup(service.Close)
	ctx, cancel := context.WithCancel(t.Context())
	require.NoError(t, service.DeleteAll(ctx, []string{"first", "first"}, "owner"))
	cancel()
	require.NoError(t, service.DeleteAll(t.Context(), []string{"second"}, "owner"))
	require.NoError(t, service.DeleteAll(t.Context(), []string{"first"}, "other"))
	select {
	case items := <-repository.calls:
		require.Equal(t, []model.URLDeletionModel{
			{ShortURL: "first", UserID: "owner"},
			{ShortURL: "second", UserID: "owner"},
			{ShortURL: "first", UserID: "other"},
		}, items)
	case <-time.After(time.Second):
		t.Fatal("batch was not processed")
	}
}

func TestURLServiceLogsDeletionErrors(t *testing.T) {
	core, logs := observer.New(zap.ErrorLevel)
	repository := &recordingRepository{calls: make(chan []model.URLDeletionModel, 4), err: errors.New("delete failed")}
	service, err := NewURLService(repository, zap.New(core), batch.Config{QueueSize: 4, BatchSize: 1, FlushInterval: time.Hour})
	require.NoError(t, err)
	t.Cleanup(service.Close)
	require.NoError(t, service.DeleteAll(t.Context(), []string{"first", "second"}, "owner"))
	service.Close()
	require.Equal(t, 2, logs.Len())
	require.Equal(t, "delete failed", logs.All()[0].ContextMap()["error"])
	require.ErrorIs(t, service.DeleteAll(t.Context(), []string{"third"}, "owner"), batch.ErrClosed)
}

type recordingRepository struct {
	*inmemory.URLInMemoryStorage
	calls chan []model.URLDeletionModel
	err   error
}

func (s *recordingRepository) DeleteAll(ctx context.Context, models []model.URLDeletionModel) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.calls <- append([]model.URLDeletionModel(nil), models...)
	return s.err
}
