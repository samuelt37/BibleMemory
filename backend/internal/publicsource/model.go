package publicsource

import "errors"

// PublicSource is a named set of notes that can be published for anyone to review against.
type PublicSource struct {
	ID           int    `json:"id"`
	Name         string `json:"name"`
	Status       string `json:"status"` // derived: "published" if any note is live, else "draft"
	Owned        bool   `json:"owned"`
	PendingCount int    `json:"pendingCount"` // notes waiting to be published; owners only
}

type NoteSource struct {
	ID       int    `json:"id"`
	Name     string `json:"name"`
	Selected bool   `json:"selected"`
}

var (
	ErrNotFound    = errors.New("not found")
	ErrForbidden   = errors.New("forbidden")
	ErrInvalidName = errors.New("invalid name")
)
