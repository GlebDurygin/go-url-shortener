package postgres

import (
	"context"
	"database/sql"
	"testing"
	"time"

	model "github.com/GlebDurygin/go-url-shortener/internal/model/url"
	"github.com/GlebDurygin/go-url-shortener/migrations"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	pgcontainer "github.com/testcontainers/testcontainers-go/modules/postgres"
)

func TestPostgresStorageSaveAndFindById(t *testing.T) {
	db := setupTestDatabase(t)
	storage := NewURLPostgresStorage(db)

	url := "https://practicum.yandex.ru/"
	id, err := storage.Save(t.Context(), url, "user")
	require.NoError(t, err)

	actual, err := storage.FindByID(t.Context(), id)
	require.NoError(t, err)
	assert.Equal(t, url, actual.OriginalURL)
	assert.Equal(t, id, actual.ShortURL)
	assert.Equal(t, "user", actual.UserID)
	assert.False(t, actual.Deleted)
	urls, err := storage.FindActiveByUserID(t.Context(), "user")
	require.NoError(t, err)
	assert.Equal(t, []model.URLModel{{ShortURL: id, OriginalURL: url, UserID: "user"}}, urls)
}

func TestPostgresStorageSaveExistingURL(t *testing.T) {
	db := setupTestDatabase(t)
	storage := NewURLPostgresStorage(db)

	url := "https://practicum.yandex.ru/"
	existingID, err := storage.Save(t.Context(), url, "user")
	require.NoError(t, err)

	id, err := storage.Save(t.Context(), url, "user")
	require.ErrorIs(t, err, model.ErrConflict)
	assert.Equal(t, existingID, id)

	actual, err := storage.FindByID(t.Context(), id)
	require.NoError(t, err)
	assert.Equal(t, url, actual.OriginalURL)
	assert.Equal(t, id, actual.ShortURL)
	assert.Equal(t, "user", actual.UserID)
	assert.False(t, actual.Deleted)
}

func TestPostgresStorageSaveBatch(t *testing.T) {
	tests := []struct {
		name string
		urls []string
	}{
		{"empty batch", nil},
		{"multiple URLs", []string{"https://practicum.yandex.ru/", "https://practicum.yandex.ru/go/"}},
	}
	database := setupTestDatabase(t)
	storage := NewURLPostgresStorage(database)
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			ids, err := storage.SaveAll(t.Context(), test.urls, "user")

			require.NoError(t, err)
			require.Len(t, ids, len(test.urls))
			for i, id := range ids {
				actual, err := storage.FindByID(t.Context(), id)
				require.NoError(t, err)
				assert.Equal(t, test.urls[i], actual.OriginalURL)
			}
		})
	}
}

func TestPostgresStorageSaveBatchExistingURL(t *testing.T) {
	database := setupTestDatabase(t)
	storage := NewURLPostgresStorage(database)

	url := "https://practicum.yandex.ru/"
	existingID, err := storage.Save(t.Context(), url, "user")
	require.NoError(t, err)

	urls := []string{url}
	ids, err := storage.SaveAll(t.Context(), urls, "user")

	require.ErrorIs(t, err, model.ErrConflict)
	require.Contains(t, ids, existingID)
}

func TestPostgresStorageSaveBatchRollback(t *testing.T) {
	database := setupTestDatabase(t)
	storage := NewURLPostgresStorage(database)

	ids, err := storage.SaveAll(t.Context(), []string{"https://practicum.yandex.ru/", "invalid\x00URL"}, "user")

	require.Error(t, err)
	assert.Empty(t, ids)
	var count int
	require.NoError(t, database.QueryRow("SELECT COUNT(*) FROM urls").Scan(&count))
	assert.Zero(t, count)
}

func TestPostgresStorageDeleteAll(t *testing.T) {
	database := setupTestDatabase(t)
	storage := NewURLPostgresStorage(database)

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

func TestPostgresStorageCanceledContext(t *testing.T) {
	db, err := sql.Open("pgx", "host=127.0.0.1 port=1 user=test dbname=test sslmode=disable")
	require.NoError(t, err)
	t.Cleanup(func() { db.Close() })
	storage := NewURLPostgresStorage(db)

	operations := []struct {
		name string
		call func(context.Context) error
	}{
		{
			"save", func(ctx context.Context) error {
				_, err := storage.Save(ctx, "https://yandex.practicum", "user")
				return err
			},
		},
		{"find", func(ctx context.Context) error { _, err := storage.FindByID(ctx, "id"); return err }},
		{
			"save batch", func(ctx context.Context) error {
				_, err := storage.SaveAll(ctx, []string{"https://yandex.practicum"}, "user")
				return err
			},
		},
		{
			"find user URLs",
			func(ctx context.Context) error { _, err := storage.FindActiveByUserID(ctx, "user"); return err },
		},
		{
			"delete", func(ctx context.Context) error {
				return storage.DeleteAll(ctx, []model.URLDeletionModel{{ShortURL: "id", UserID: "user"}})
			},
		},
	}
	for _, operation := range operations {
		t.Run(operation.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			cancel()
			require.ErrorIs(t, operation.call(ctx), context.Canceled)

			ctx, cancel = context.WithDeadline(t.Context(), time.Now().Add(-time.Second))
			defer cancel()
			require.ErrorIs(t, operation.call(ctx), context.DeadlineExceeded)
		})
	}
}

func TestPostgresStorageFindActiveByUserID(t *testing.T) {
	storage := NewURLPostgresStorage(setupTestDatabase(t))
	ids, err := storage.SaveAll(t.Context(), []string{
		"https://yandex.practicum/active",
		"https://yandex.practicum/deleted",
	}, "owner")
	require.NoError(t, err)
	_, err = storage.Save(t.Context(), "https://yandex.practicum/other", "other")
	require.NoError(t, err)
	require.NoError(t, storage.DeleteAll(t.Context(), []model.URLDeletionModel{{ShortURL: ids[1], UserID: "owner"}}))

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

func TestPostgresStorageDeleteAllMultipleOwners(t *testing.T) {
	storage := NewURLPostgresStorage(setupTestDatabase(t))
	first, err := storage.Save(t.Context(), "https://yandex.practicum/first", "first-owner")
	require.NoError(t, err)
	second, err := storage.Save(t.Context(), "https://yandex.practicum/second", "second-owner")
	require.NoError(t, err)
	protected, err := storage.Save(t.Context(), "https://yandex.practicum/protected", "first-owner")
	require.NoError(t, err)
	err = storage.DeleteAll(t.Context(), []model.URLDeletionModel{
		{ShortURL: first, UserID: "second-owner"},
		{ShortURL: first, UserID: "first-owner"},
		{ShortURL: second, UserID: "second-owner"},
		{ShortURL: protected, UserID: "second-owner"},
	})
	require.NoError(t, err)

	for _, id := range []string{first, second} {
		record, err := storage.FindByID(t.Context(), id)
		require.NoError(t, err)
		require.True(t, record.Deleted)
	}
	record, err := storage.FindByID(t.Context(), protected)
	require.NoError(t, err)
	require.False(t, record.Deleted)
}

func setupTestDatabase(t *testing.T) *sql.DB {
	t.Helper()

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	container, err := pgcontainer.Run(ctx, "postgres:18-alpine",
		pgcontainer.WithDatabase("shortener_test"),
		pgcontainer.WithUsername("postgres"),
		pgcontainer.WithPassword(""),
		testcontainers.WithEnv(map[string]string{"POSTGRES_HOST_AUTH_METHOD": "trust"}),
		pgcontainer.BasicWaitStrategies(),
	)
	testcontainers.CleanupContainer(t, container)
	require.NoError(t, err)
	dsn, err := container.ConnectionString(ctx, "sslmode=disable")
	require.NoError(t, err)

	db, err := sql.Open("pgx", dsn)
	require.NoError(t, err)
	t.Cleanup(func() { db.Close() })
	db.SetMaxOpenConns(1)
	require.NoError(t, migrations.Up(ctx, db))

	return db
}
