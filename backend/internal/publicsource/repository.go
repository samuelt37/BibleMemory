package publicsource

import (
	"database/sql"
)

type Repository struct {
	db *sql.DB
}

func NewRepository(db *sql.DB) *Repository {
	return &Repository{db: db}
}

// ListVisible returns the sources the caller may see: every published source,
// plus the caller's own drafts. callerID 0 means an anonymous visitor
// (no user has id 0, so no draft matches).
func (r *Repository) ListVisible(callerID int) ([]PublicSource, error) {
	rows, err := r.db.Query(
		`SELECT id, name, status
		 FROM public_sources
		 WHERE status = 'published' OR owner_user_id = $1
		 ORDER BY name`,
		callerID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []PublicSource{} // non-nil so the JSON response is [] and not null
	for rows.Next() {
		var s PublicSource
		if err := rows.Scan(&s.ID, &s.Name, &s.Status); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}
