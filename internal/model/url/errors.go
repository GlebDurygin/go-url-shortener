package url

import "errors"

var ErrNotFound = errors.New("URL not found")

var ErrConflict = errors.New("original URL already exists")

var ErrEmptyUserID = errors.New("empty user ID")
