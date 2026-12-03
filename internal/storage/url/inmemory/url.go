package inmemory

import (
	"crypto/rand"
	"sync"

	model "github.com/GlebDurygin/go-url-shortener/internal/model/url"
	repository "github.com/GlebDurygin/go-url-shortener/internal/repository/url"
)

type URLInMemoryStorage struct {
	mutex sync.RWMutex
	urls  map[string]model.URLModel
	users map[string]string
}

func NewURLInMemoryStorage() *URLInMemoryStorage {
	return &URLInMemoryStorage{urls: make(map[string]model.URLModel), users: make(map[string]string)}
}

func (m *URLInMemoryStorage) Save(originalURL, userID string) (string, error) {
	m.mutex.Lock()
	defer m.mutex.Unlock()

	for {
		id := rand.Text()[:8]
		if _, ok := m.urls[id]; ok {
			continue
		}
		m.urls[id] = model.URLModel{ShortURL: id, OriginalURL: originalURL, UserID: userID}
		m.users[id] = userID
		return id, nil
	}
}

func (m *URLInMemoryStorage) FindByID(id string) (model.URLModel, error) {
	m.mutex.RLock()
	defer m.mutex.RUnlock()

	result, ok := m.urls[id]
	if !ok {
		return model.URLModel{}, repository.ErrNotFound
	}
	return result, nil
}

func (m *URLInMemoryStorage) SaveAll(urls []string, userID string) ([]string, error) {
	m.mutex.Lock()
	defer m.mutex.Unlock()

	ids := make([]string, 0, len(urls))
	for _, originalURL := range urls {
		for {
			id := rand.Text()[:8]
			if _, exists := m.urls[id]; exists {
				continue
			}
			m.urls[id] = model.URLModel{ShortURL: id, OriginalURL: originalURL, UserID: userID}
			m.users[id] = userID
			ids = append(ids, id)
			break
		}
	}
	return ids, nil
}

func (m *URLInMemoryStorage) FindByUserID(userID string) ([]model.URLModel, error) {
	m.mutex.RLock()
	defer m.mutex.RUnlock()

	urls := make([]model.URLModel, 0)
	for id, owner := range m.users {
		if userID != "" && owner == userID {
			urls = append(urls, m.urls[id])
		}
	}
	return urls, nil
}

func (m *URLInMemoryStorage) DeleteAll(shortURLs []string, userID string) error {
	if userID == "" || len(shortURLs) == 0 {
		return nil
	}

	m.mutex.Lock()
	defer m.mutex.Unlock()

	for _, id := range shortURLs {
		record, ok := m.urls[id]
		if !ok || record.UserID != userID {
			continue
		}

		record.Deleted = true
		m.urls[id] = record
	}

	return nil
}
