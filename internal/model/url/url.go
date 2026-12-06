package url

type URLModel struct {
	ShortURL    string
	OriginalURL string
	UserID      string
	Deleted     bool
}

type URLDeletionModel struct {
	ShortURL string
	UserID   string
}
