package file

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"sync"

	model "github.com/GlebDurygin/go-url-shortener/internal/model/url"
)

type URLFileStorage struct {
	mutex    sync.RWMutex
	filePath string
	urls     map[string]model.URLModel
}

type urlEntity struct {
	UUID        string `json:"uuid"`
	ShortURL    string `json:"short_url"`
	OriginalURL string `json:"original_url"`
	UserID      string `json:"user_id,omitempty"`
	Deleted     bool   `json:"deleted"`
}

func NewURLFileStorage(path string) (*URLFileStorage, error) {
	m := &URLFileStorage{filePath: path, urls: make(map[string]model.URLModel)}
	entities, err := m.read()
	if err != nil {
		return nil, err
	}

	for _, entity := range entities {
		m.urls[entity.ShortURL] = model.URLModel{
			ShortURL:    entity.ShortURL,
			OriginalURL: entity.OriginalURL,
			UserID:      entity.UserID,
			Deleted:     entity.Deleted,
		}
	}
	return m, nil
}

func (m *URLFileStorage) Save(ctx context.Context, originalURL, userID string) (string, error) {
	m.mutex.Lock()
	defer m.mutex.Unlock()

	if err := ctx.Err(); err != nil {
		return "", err
	}

	for {
		id := rand.Text()[:8]
		if _, exists := m.urls[id]; exists {
			continue
		}

		if err := m.persist([]urlEntity{
			{
				UserID:      userID,
				UUID:        rand.Text(),
				ShortURL:    id,
				OriginalURL: originalURL,
			},
		}); err != nil {
			return "", err
		}
		m.urls[id] = model.URLModel{ShortURL: id, OriginalURL: originalURL, UserID: userID}
		return id, nil
	}
}

func (m *URLFileStorage) FindByID(ctx context.Context, id string) (model.URLModel, error) {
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

func (m *URLFileStorage) SaveAll(ctx context.Context, urls []string, userID string) ([]string, error) {
	ids := make([]string, 0, len(urls))
	if len(urls) == 0 {
		return ids, nil
	}
	m.mutex.Lock()
	defer m.mutex.Unlock()

	if err := ctx.Err(); err != nil {
		return nil, err
	}

	records := make([]urlEntity, 0, len(urls))
	pending := make(map[string]string, len(urls))
	for _, originalURL := range urls {
		for {
			id := rand.Text()[:8]
			if _, exists := m.urls[id]; exists {
				continue
			}
			if _, exists := pending[id]; exists {
				continue
			}
			pending[id] = originalURL
			ids = append(ids, id)
			records = append(records, urlEntity{
				UserID:      userID,
				UUID:        rand.Text(),
				ShortURL:    id,
				OriginalURL: originalURL,
			})
			break
		}
	}
	if err := m.persist(records); err != nil {
		return nil, err
	}
	for id, originalURL := range pending {
		m.urls[id] = model.URLModel{ShortURL: id, OriginalURL: originalURL, UserID: userID}
	}
	return ids, nil
}

func (m *URLFileStorage) FindActiveByUserID(ctx context.Context, userID string) ([]model.URLModel, error) {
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

func (m *URLFileStorage) DeleteAll(ctx context.Context, models []model.URLDeletionModel) error {
	if len(models) == 0 {
		return nil
	}
	m.mutex.Lock()
	defer m.mutex.Unlock()

	if err := ctx.Err(); err != nil {
		return err
	}

	records := make([]urlEntity, 0, len(models))
	for _, deletion := range models {
		id := deletion.ShortURL
		record, ok := m.urls[id]
		if !ok || deletion.UserID == "" || record.UserID != deletion.UserID || record.Deleted {
			continue
		}

		records = append(records, urlEntity{
			UUID:        rand.Text(),
			ShortURL:    record.ShortURL,
			OriginalURL: record.OriginalURL,
			UserID:      record.UserID,
			Deleted:     true,
		})
	}

	if len(records) == 0 {
		return nil
	}

	if err := m.persist(records); err != nil {
		return err
	}

	for _, record := range records {
		result := m.urls[record.ShortURL]
		result.Deleted = true
		m.urls[record.ShortURL] = result
	}

	return nil
}

func (m *URLFileStorage) persist(records []urlEntity) error {
	f, err := os.OpenFile(m.filePath, os.O_WRONLY|os.O_APPEND, 0666)
	if err != nil {
		return fmt.Errorf("open URL storage for append: %w", err)
	}
	defer f.Close()

	if err := json.NewEncoder(f).Encode(records); err != nil {
		return fmt.Errorf("write URL storage: %w", err)
	}
	return nil
}

func (m *URLFileStorage) read() ([]urlEntity, error) {
	f, err := os.OpenFile(m.filePath, os.O_RDWR|os.O_CREATE, 0666)
	if err != nil {
		return nil, fmt.Errorf("open URL storage: %w", err)
	}
	defer f.Close()

	var entities []urlEntity
	decoder := json.NewDecoder(f)
	for {
		var records []urlEntity
		if err := decoder.Decode(&records); err != nil {
			if errors.Is(err, io.EOF) {
				return entities, nil
			}
			return nil, fmt.Errorf("decode URL storage: %w", err)
		}
		entities = append(entities, records...)
	}
}
