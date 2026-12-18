package publicsource

import (
	"database/sql"
	"errors"
	"strings"

	"github.com/lib/pq"
)

type Repository struct {
	db *sql.DB
}

func NewRepository(db *sql.DB) *Repository {
	return &Repository{db: db}
}

// A source is public while at least one of its notes is live
// (published_at set); its status is derived, not stored. Readers see only
// such sources. Owners also see their own sources, with a count of the
// notes still waiting to be published. callerID 0 is an anonymous visitor
// (no user has id 0, so nothing is "owned").
func (r *Repository) ListVisible(callerID int) ([]PublicSource, error) {
	rows, err := r.db.Query(
		`SELECT ps.id, ps.name,
		        CASE WHEN EXISTS (SELECT 1 FROM public_source_notes psn
		                          WHERE psn.source_id = ps.id AND psn.published_at IS NOT NULL)
		             THEN 'published' ELSE 'draft' END,
		        ps.owner_user_id = $1,
		        CASE WHEN ps.owner_user_id = $1
		             THEN (SELECT count(*) FROM public_source_notes psn
		                   WHERE psn.source_id = ps.id AND psn.published_at IS NULL)
		             ELSE 0 END
		 FROM public_sources ps
		 WHERE ps.owner_user_id = $1
		    OR EXISTS (SELECT 1 FROM public_source_notes psn
		               WHERE psn.source_id = ps.id AND psn.published_at IS NOT NULL)
		 ORDER BY ps.name`,
		callerID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []PublicSource{} // non-nil so the JSON response is [] and not null
	for rows.Next() {
		var s PublicSource
		if err := rows.Scan(&s.ID, &s.Name, &s.Status, &s.Owned, &s.PendingCount); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// Create makes an empty source owned by ownerID. It stays out of the public
// list until one of its notes is published.
func (r *Repository) Create(ownerID int, name string) (*PublicSource, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, ErrInvalidName
	}
	s := PublicSource{Name: name, Status: "draft", Owned: true}
	err := r.db.QueryRow(
		`INSERT INTO public_sources (name, owner_user_id) VALUES ($1, $2) RETURNING id`,
		name, ownerID,
	).Scan(&s.ID)
	if err != nil {
		return nil, err
	}
	return &s, nil
}

// ownsSource returns ErrNotFound for a missing source and ErrForbidden when
// someone else owns it.
func (r *Repository) ownsSource(ownerID, sourceID int) error {
	var owner int
	err := r.db.QueryRow(`SELECT owner_user_id FROM public_sources WHERE id = $1`, sourceID).Scan(&owner)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if owner != ownerID {
		return ErrForbidden
	}
	return nil
}

// Publish makes every pending note in the source live and returns how many
// were newly published. Publishing again is a no-op.
func (r *Repository) Publish(ownerID, sourceID int) (int, error) {
	if err := r.ownsSource(ownerID, sourceID); err != nil {
		return 0, err
	}
	res, err := r.db.Exec(
		`UPDATE public_source_notes SET published_at = now()
		 WHERE source_id = $1 AND published_at IS NULL`,
		sourceID,
	)
	if err != nil {
		return 0, err
	}
	n, err := res.RowsAffected()
	return int(n), err
}

// Unpublish makes every note in the source pending again, so readers stop
// seeing the source. Nothing is deleted.
func (r *Repository) Unpublish(ownerID, sourceID int) error {
	if err := r.ownsSource(ownerID, sourceID); err != nil {
		return err
	}
	_, err := r.db.Exec(
		`UPDATE public_source_notes SET published_at = NULL WHERE source_id = $1`,
		sourceID,
	)
	return err
}

func (r *Repository) ownsNote(q interface {
	QueryRow(string, ...any) *sql.Row
}, ownerID, noteID int) error {
	var owner int
	err := q.QueryRow(`SELECT user_id FROM notes WHERE id = $1`, noteID).Scan(&owner)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && owner != ownerID) {
		return ErrNotFound // do not reveal other people's note ids
	}
	return err
}

// SetNoteSources makes sourceIDs the exact set of sources the note is in.
// New links start pending; links that are already live stay live; links not
// in the list are removed. Either all of it applies or none.
func (r *Repository) SetNoteSources(ownerID, noteID int, sourceIDs []int) error {
	tx, err := r.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if err := r.ownsNote(tx, ownerID, noteID); err != nil {
		return err
	}

	seen := map[int]bool{}
	ids := make([]int, 0, len(sourceIDs)) // non-nil: pq.Array(nil) would send NULL
	for _, id := range sourceIDs {
		if !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
	}

	var owned int
	if err := tx.QueryRow(
		`SELECT count(*) FROM public_sources WHERE id = ANY($1::int[]) AND owner_user_id = $2`,
		pq.Array(ids), ownerID,
	).Scan(&owned); err != nil {
		return err
	}
	if owned != len(ids) {
		return ErrForbidden
	}

	if _, err := tx.Exec(
		`DELETE FROM public_source_notes WHERE note_id = $1 AND NOT (source_id = ANY($2::int[]))`,
		noteID, pq.Array(ids),
	); err != nil {
		return err
	}
	if _, err := tx.Exec(
		`INSERT INTO public_source_notes (source_id, note_id)
		 SELECT s, $2::int FROM unnest($1::int[]) s
		 ON CONFLICT DO NOTHING`,
		pq.Array(ids), noteID,
	); err != nil {
		return err
	}
	return tx.Commit()
}

// NoteSources lists the caller's sources and marks the ones the note is in.
func (r *Repository) NoteSources(ownerID, noteID int) ([]NoteSource, error) {
	if err := r.ownsNote(r.db, ownerID, noteID); err != nil {
		return nil, err
	}
	rows, err := r.db.Query(
		`SELECT ps.id, ps.name,
		        EXISTS (SELECT 1 FROM public_source_notes psn
		                WHERE psn.source_id = ps.id AND psn.note_id = $2)
		 FROM public_sources ps
		 WHERE ps.owner_user_id = $1
		 ORDER BY ps.name`,
		ownerID, noteID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []NoteSource{}
	for rows.Next() {
		var s NoteSource
		if err := rows.Scan(&s.ID, &s.Name, &s.Selected); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// CanPublish reports whether the user may create and publish sources. Only the
// owner of the app grants it, by hand.
func (r *Repository) CanPublish(userID int) (bool, error) {
	var ok bool
	err := r.db.QueryRow(`SELECT can_publish_sources FROM users WHERE id = $1`, userID).Scan(&ok)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return ok, err
}

// Delete removes a source. Its links go with it (they cascade); the notes stay.
// Only the owner may delete, and no publishing permission is needed.
func (r *Repository) Delete(ownerID, sourceID int) error {
	if err := r.ownsSource(ownerID, sourceID); err != nil {
		return err
	}
	_, err := r.db.Exec(`DELETE FROM public_sources WHERE id = $1`, sourceID)
	return err
}
