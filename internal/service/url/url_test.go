package url

import (
	"errors"
	"sync"
	"testing"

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

			err := service.deleteAll(test.shortURLs, "user")

			require.ErrorIs(t, err, test.deleteError)
			assert.ElementsMatch(t, test.expectedBatch, repository.batches)
			for _, userID := range repository.userIDs {
				assert.Equal(t, "user", userID)
			}
		})
	}
}

func TestURLServiceFindByUserID(t *testing.T) {
	storage := inmemory.NewURLInMemoryStorage()
	id, err := storage.Save("https://practicum.yandex.ru/", "user")
	require.NoError(t, err)

	deletedID, err := storage.Save("https://practicum.yandex.ru/go/", "user")
	require.NoError(t, err)
	require.NoError(t, storage.DeleteAll([]string{deletedID}, "user"))
	service := NewURLService(storage, zap.NewNop())

	actual, err := service.FindByUserID("user")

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

func (s *stubURLRepository) DeleteAll(shortURLs []string, userID string) error {
	s.mutex.Lock()
	defer s.mutex.Unlock()

	s.batches = append(s.batches, shortURLs)
	s.userIDs = append(s.userIDs, userID)
	return s.err
}
