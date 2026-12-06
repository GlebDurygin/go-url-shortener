package postgres

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"fmt"
	"time"

	model "github.com/GlebDurygin/go-url-shortener/internal/model/url"
)

type queryRowContext func(context.Context, string, ...any) *sql.Row

type URLPostgresStorage struct {
	database *sql.DB
}

func NewURLPostgresStorage(database *sql.DB) *URLPostgresStorage {
	return &URLPostgresStorage{database: database}
}

func (s *URLPostgresStorage) Save(ctx context.Context, originalURL, userID string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	return s.saveURL(ctx, s.database.QueryRowContext, originalURL, userID)
}

func (s *URLPostgresStorage) FindByID(ctx context.Context, id string) (model.URLModel, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	var result model.URLModel
	err := s.database.QueryRowContext(ctx, "SELECT short_url, original_url, COALESCE(user_id, ''), deleted FROM urls WHERE short_url = $1", id).Scan(&result.ShortURL, &result.OriginalURL, &result.UserID, &result.Deleted)
	if errors.Is(err, sql.ErrNoRows) {
		return model.URLModel{}, model.ErrNotFound
	}
	if err != nil {
		return model.URLModel{}, fmt.Errorf("find URL by ID: %w", err)
	}
	return result, nil
}

func (s *URLPostgresStorage) SaveAll(ctx context.Context, urls []string, userID string) ([]string, error) {

	ids := make([]string, 0, len(urls))
	if len(urls) == 0 {
		return ids, nil
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	tx, err := s.database.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin URL batch: %w", err)
	}
	defer tx.Rollback()

	var batchError error
	for _, originalURL := range urls {
		id, err := s.saveURL(ctx, tx.QueryRowContext, originalURL, userID)
		if err != nil {
			if errors.Is(err, model.ErrConflict) {
				batchError = errors.Join(batchError, err)
			} else {
				return nil, fmt.Errorf("save URL batch: %w", err)
			}
		}
		ids = append(ids, id)
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit URL batch: %w", err)
	}

	return ids, batchError
}

func (s *URLPostgresStorage) FindActiveByUserID(ctx context.Context, userID string) ([]model.URLModel, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	rows, err := s.database.QueryContext(ctx, "SELECT short_url, original_url, user_id, deleted FROM urls WHERE user_id = $1 AND deleted = FALSE", userID)
	if err != nil {
		return nil, fmt.Errorf("find user URLs: %w", err)
	}
	defer rows.Close()

	urls := make([]model.URLModel, 0)
	for rows.Next() {
		var result model.URLModel
		if err := rows.Scan(&result.ShortURL, &result.OriginalURL, &result.UserID, &result.Deleted); err != nil {
			return nil, fmt.Errorf("scan user URL: %w", err)
		}
		urls = append(urls, result)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read user URLs: %w", err)
	}
	return urls, nil
}

func (s *URLPostgresStorage) DeleteAll(ctx context.Context, models []model.URLDeletionModel) error {
	if len(models) == 0 {
		return nil
	}

	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	shortURLs := make([]string, len(models))
	userIDs := make([]string, len(models))
	for i, deletion := range models {
		shortURLs[i], userIDs[i] = deletion.ShortURL, deletion.UserID
	}
	_, err := s.database.ExecContext(ctx, `
		UPDATE urls AS u SET deleted = TRUE
		FROM unnest($1::text[], $2::text[]) AS batch(short_url, user_id)
		WHERE u.short_url = batch.short_url AND u.user_id = batch.user_id AND u.deleted = FALSE`, shortURLs, userIDs)
	if err != nil {
		return fmt.Errorf("delete URL batch: %w", err)
	}
	return nil
}

func (s *URLPostgresStorage) saveURL(ctx context.Context, queryRow queryRowContext, originalURL, userID string) (string, error) {
	var id string
	var conflictedOriginalURL bool

	err := queryRow(ctx, `
		INSERT INTO urls (short_url, original_url, user_id)
		VALUES ($1, $2, $3)
		ON CONFLICT (original_url)
		DO UPDATE SET original_url = EXCLUDED.original_url
		RETURNING short_url, OLD.short_url IS NOT NULL`,
		rand.Text()[:8], originalURL, userID).Scan(&id, &conflictedOriginalURL)
	if err != nil {
		return "", fmt.Errorf("save URL: %w", err)
	}

	if conflictedOriginalURL {
		return id, model.ErrConflict
	}
	return id, nil
}
