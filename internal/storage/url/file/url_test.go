package file

import (
	"os"
	"path/filepath"
	"sync"
	"testing"

	model "github.com/GlebDurygin/go-url-shortener/internal/model/url"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestURLFileStorageSaveAndFindById(t *testing.T) {
	path := filepath.Join(t.TempDir(), "urls.json")
	storage, err := NewURLFileStorage(path)
	require.NoError(t, err)
	require.FileExists(t, path)
	url := "https://practicum.yandex.ru/"

	id, err := storage.Save(t.Context(), url, "user")
	require.NoError(t, err)
	actual, err := storage.FindByID(t.Context(), id)

	require.NoError(t, err)
	assert.Equal(t, url, actual.OriginalURL)
	assert.Equal(t, id, actual.ShortURL)
	assert.Equal(t, "user", actual.UserID)
	assert.False(t, actual.Deleted)
	storage, err = NewURLFileStorage(path)
	require.NoError(t, err)

	urls, err := storage.FindActiveByUserID(t.Context(), "user")
	require.NoError(t, err)
	assert.Equal(t, []model.URLModel{{ShortURL: id, OriginalURL: url, UserID: "user"}}, urls)
}

func TestURLFileStorageFindById(t *testing.T) {
	path := filepath.Join(t.TempDir(), "urls.json")
	require.NoError(t, os.WriteFile(path, nil, 0600))
	storage, err := NewURLFileStorage(path)
	require.NoError(t, err)

	actual, err := storage.FindByID(t.Context(), "unknown_id")

	require.ErrorIs(t, err, model.ErrNotFound)
	assert.Empty(t, actual)
}

func TestURLFileStorageFindByIdUsesMemory(t *testing.T) {
	path := filepath.Join(t.TempDir(), "urls.json")
	data := []byte(`[{"uuid":"external","short_url":"known_id","original_url":"https://practicum.yandex.ru/","user_id":"user","deleted":true}]`)
	require.NoError(t, os.WriteFile(path, data, 0600))
	storage, err := NewURLFileStorage(path)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(path, []byte("invalid"), 0600))

	actual, err := storage.FindByID(t.Context(), "known_id")

	require.NoError(t, err)
	assert.Equal(t, "https://practicum.yandex.ru/", actual.OriginalURL)
	assert.Equal(t, "known_id", actual.ShortURL)
	assert.Equal(t, "user", actual.UserID)
	assert.True(t, actual.Deleted)
}

func TestURLFileStorageSaveError(t *testing.T) {
	path := filepath.Join(t.TempDir(), "urls.json")
	storage, err := NewURLFileStorage(path)
	require.NoError(t, err)
	require.NoError(t, os.Rename(path, path+".backup"))
	require.NoError(t, os.Mkdir(path, 0700))

	id, err := storage.Save(t.Context(), "https://practicum.yandex.ru/", "user")

	require.Error(t, err)
	assert.Empty(t, id)
	assert.Empty(t, storage.urls)
}

func TestURLFileStorageInvalidFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "urls.json")
	require.NoError(t, os.WriteFile(path, []byte("invalid"), 0600))

	storage, err := NewURLFileStorage(path)

	require.Error(t, err)
	assert.Nil(t, storage)
}

func TestURLFileStorageBatchSaveAndFindById(t *testing.T) {
	tests := []struct {
		name string
		urls []string
	}{
		{"empty batch", nil},
		{"single URL", []string{"https://practicum.yandex.ru/"}},
		{"multiple URLs", []string{"https://practicum.yandex.ru/", "https://practicum.yandex.ru/go/"}},
		{"duplicate URLs", []string{"https://practicum.yandex.ru/", "https://practicum.yandex.ru/"}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "urls.json")
			storage, err := NewURLFileStorage(path)
			require.NoError(t, err)
			existingID, err := storage.Save(t.Context(), "https://practicum.yandex.ru/existing/", "user")
			require.NoError(t, err)

			ids, err := storage.SaveAll(t.Context(), test.urls, "user")

			require.NoError(t, err)
			require.Len(t, ids, len(test.urls))
			storage, err = NewURLFileStorage(path)
			require.NoError(t, err)
			actual, err := storage.FindByID(t.Context(), existingID)
			require.NoError(t, err)
			assert.Equal(t, "https://practicum.yandex.ru/existing/", actual.OriginalURL)
			seen := make(map[string]bool)
			for i, id := range ids {
				assert.NotEmpty(t, id)
				assert.False(t, seen[id])
				seen[id] = true
				actual, err := storage.FindByID(t.Context(), id)
				require.NoError(t, err)
				assert.Equal(t, test.urls[i], actual.OriginalURL)
			}
		})
	}
}

func TestURLFileStorageConcurrentSave(t *testing.T) {
	path := filepath.Join(t.TempDir(), "urls.json")
	storage, err := NewURLFileStorage(path)
	require.NoError(t, err)
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Go(func() {
			id, err := storage.Save(t.Context(), "https://practicum.yandex.ru/", "user")
			assert.NoError(t, err)
			actual, err := storage.FindByID(t.Context(), id)
			assert.NoError(t, err)
			assert.Equal(t, "https://practicum.yandex.ru/", actual.OriginalURL)
			ids, err := storage.SaveAll(t.Context(), []string{
				"https://practicum.yandex.ru/go/",
				"https://practicum.yandex.ru/backend/",
			}, "user")
			assert.NoError(t, err)
			for i, id := range ids {
				actual, err := storage.FindByID(t.Context(), id)
				assert.NoError(t, err)
				assert.Equal(t, []string{
					"https://practicum.yandex.ru/go/",
					"https://practicum.yandex.ru/backend/",
				}[i], actual.OriginalURL)
			}
		})
	}
	wg.Wait()
	storage, err = NewURLFileStorage(path)
	require.NoError(t, err)
	assert.Len(t, storage.urls, 60)
}

func TestURLFileStorageSaveBatchError(t *testing.T) {
	path := filepath.Join(t.TempDir(), "urls.json")
	storage, err := NewURLFileStorage(path)
	require.NoError(t, err)
	require.NoError(t, os.Rename(path, path+".backup"))
	require.NoError(t, os.Mkdir(path, 0700))

	ids, err := storage.SaveAll(t.Context(), []string{
		"https://practicum.yandex.ru/",
		"https://practicum.yandex.ru/go/",
	}, "user")

	require.Error(t, err)
	assert.Empty(t, ids)
	assert.Empty(t, storage.urls)
}

func TestURLFileStorageDeleteAll(t *testing.T) {
	path := filepath.Join(t.TempDir(), "urls.json")
	storage, err := NewURLFileStorage(path)
	require.NoError(t, err)
	id, err := storage.Save(t.Context(), "https://practicum.yandex.ru/", "user")
	require.NoError(t, err)
	otherID, err := storage.Save(t.Context(), "https://practicum.yandex.ru/go/", "other-user")
	require.NoError(t, err)

	err = storage.DeleteAll(t.Context(), []model.URLDeletionModel{
		{ShortURL: id, UserID: "user"},
		{ShortURL: otherID, UserID: "user"},
	})

	require.NoError(t, err)
	actual, err := storage.FindByID(t.Context(), id)
	require.NoError(t, err)
	assert.True(t, actual.Deleted)

	actual, err = storage.FindByID(t.Context(), otherID)
	require.NoError(t, err)
	assert.False(t, actual.Deleted)
}

func TestFileStorageFindActiveByUserID(t *testing.T) {
	path := filepath.Join(t.TempDir(), "urls.json")
	storage, err := NewURLFileStorage(path)
	require.NoError(t, err)
	ids, err := storage.SaveAll(t.Context(), []string{
		"https://yandex.practicum/active",
		"https://yandex.practicum/deleted",
	}, "owner")
	require.NoError(t, err)
	_, err = storage.Save(t.Context(), "https://yandex.practicum/other", "other")
	require.NoError(t, err)
	require.NoError(t, storage.DeleteAll(t.Context(), []model.URLDeletionModel{{ShortURL: ids[1], UserID: "owner"}}))
	storage, err = NewURLFileStorage(path)
	require.NoError(t, err)
	urls, err := storage.FindActiveByUserID(t.Context(), "owner")
	require.NoError(t, err)
	require.Equal(t, []model.URLModel{
		{
			ShortURL:    ids[0],
			OriginalURL: "https://yandex.practicum/active",
			UserID:      "owner",
		},
	}, urls)

	require.NoError(t, storage.DeleteAll(t.Context(), []model.URLDeletionModel{{ShortURL: ids[0], UserID: "owner"}}))
	urls, err = storage.FindActiveByUserID(t.Context(), "owner")
	require.NoError(t, err)
	require.Empty(t, urls)
}
