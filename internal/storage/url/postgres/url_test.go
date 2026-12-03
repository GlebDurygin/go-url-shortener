package postgres

import (
	"context"
	"database/sql"
	"testing"
	"time"

	model "github.com/GlebDurygin/go-url-shortener/internal/model/url"
	repository "github.com/GlebDurygin/go-url-shortener/internal/repository/url"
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
	id, err := storage.Save(url, "user")
	require.NoError(t, err)

	actual, err := storage.FindByID(id)
	require.NoError(t, err)
	assert.Equal(t, url, actual.OriginalURL)
	assert.Equal(t, id, actual.ShortURL)
	assert.Equal(t, "user", actual.UserID)
	assert.False(t, actual.Deleted)
	urls, err := storage.FindByUserID("user")
	require.NoError(t, err)
	assert.Equal(t, []model.URLModel{{ShortURL: id, OriginalURL: url, UserID: "user"}}, urls)
}

func TestPostgresStorageSaveExistingURL(t *testing.T) {
	db := setupTestDatabase(t)
	storage := NewURLPostgresStorage(db)

	url := "https://practicum.yandex.ru/"
	existingID, err := storage.Save(url, "user")
	require.NoError(t, err)

	id, err := storage.Save(url, "user")
	require.ErrorIs(t, err, repository.ErrConflict)
	assert.Equal(t, existingID, id)

	actual, err := storage.FindByID(id)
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
			ids, err := storage.SaveAll(test.urls, "user")

			require.NoError(t, err)
			require.Len(t, ids, len(test.urls))
			for i, id := range ids {
				actual, err := storage.FindByID(id)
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
	existingID, err := storage.Save(url, "user")
	require.NoError(t, err)

	urls := []string{url}
	ids, err := storage.SaveAll(urls, "user")

	require.ErrorIs(t, err, repository.ErrConflict)
	require.Contains(t, ids, existingID)
}

func TestPostgresStorageSaveBatchRollback(t *testing.T) {
	database := setupTestDatabase(t)
	storage := NewURLPostgresStorage(database)

	ids, err := storage.SaveAll([]string{"https://practicum.yandex.ru/", "invalid\x00URL"}, "user")

	require.Error(t, err)
	assert.Empty(t, ids)
	var count int
	require.NoError(t, database.QueryRow("SELECT COUNT(*) FROM urls").Scan(&count))
	assert.Zero(t, count)
}

func TestPostgresStorageDeleteAll(t *testing.T) {
	database := setupTestDatabase(t)
	storage := NewURLPostgresStorage(database)

	id, err := storage.Save("https://practicum.yandex.ru/", "user")
	require.NoError(t, err)
	otherID, err := storage.Save("https://practicum.yandex.ru/go/", "other-user")
	require.NoError(t, err)

	err = storage.DeleteAll([]string{id, otherID}, "user")

	require.NoError(t, err)
	actual, err := storage.FindByID(id)
	require.NoError(t, err)
	assert.True(t, actual.Deleted)
	actual, err = storage.FindByID(otherID)
	require.NoError(t, err)
	assert.False(t, actual.Deleted)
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
