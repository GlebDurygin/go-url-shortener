package inmemory

import (
	"context"
	"crypto/rand"
	"sync"

	model "github.com/GlebDurygin/go-url-shortener/internal/model/url"
)

type URLInMemoryStorage struct {
	mutex sync.RWMutex
	urls  map[string]model.URLModel
}

func NewURLInMemoryStorage() *URLInMemoryStorage {
	return &URLInMemoryStorage{urls: make(map[string]model.URLModel)}
}

func (m *URLInMemoryStorage) Save(ctx context.Context, originalURL, userID string) (string, error) {
	m.mutex.Lock()
	defer m.mutex.Unlock()

	if err := ctx.Err(); err != nil {
		return "", err
	}

	for {
		id := rand.Text()[:8]
		if _, ok := m.urls[id]; ok {
			continue
		}
		m.urls[id] = model.URLModel{ShortURL: id, OriginalURL: originalURL, UserID: userID}
		return id, nil
	}
}

func (m *URLInMemoryStorage) FindByID(ctx context.Context, id string) (model.URLModel, error) {
	m.mutex.RLock()
	defer m.mutex.RUnlock()

	if err := ctx.Err(); err != nil {
		return model.URLModel{}, err
	}

	result, ok := m.urls[id]
	if !ok {
		return model.URLModel{}, model.ErrNotFound
	}
	return result, nil
}

func (m *URLInMemoryStorage) SaveAll(ctx context.Context, urls []string, userID string) ([]string, error) {
	m.mutex.Lock()
	defer m.mutex.Unlock()

	if err := ctx.Err(); err != nil {
		return nil, err
	}

	ids := make([]string, 0, len(urls))
	for _, originalURL := range urls {
		for {
			id := rand.Text()[:8]
			if _, exists := m.urls[id]; exists {
				continue
			}
			m.urls[id] = model.URLModel{ShortURL: id, OriginalURL: originalURL, UserID: userID}
			ids = append(ids, id)
			break
		}
	}
	return ids, nil
}

func (m *URLInMemoryStorage) FindActiveByUserID(ctx context.Context, userID string) ([]model.URLModel, error) {
	m.mutex.RLock()
	defer m.mutex.RUnlock()

	if err := ctx.Err(); err != nil {
		return nil, err
	}

	urls := make([]model.URLModel, 0)
	for _, url := range m.urls {
		if userID != "" && url.UserID == userID && !url.Deleted {
			urls = append(urls, url)
		}
	}
	return urls, nil
}

func (m *URLInMemoryStorage) DeleteAll(ctx context.Context, models []model.URLDeletionModel) error {
	if len(models) == 0 {
		return nil
	}

	m.mutex.Lock()
	defer m.mutex.Unlock()

	if err := ctx.Err(); err != nil {
		return err
	}

	for _, deletion := range models {
		id := deletion.ShortURL
		record, ok := m.urls[id]
		if !ok || deletion.UserID == "" || record.UserID != deletion.UserID {
			continue
		}

		record.Deleted = true
		m.urls[id] = record
	}

	return nil
}
