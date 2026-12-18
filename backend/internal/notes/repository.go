package notes

import (
	"database/sql"
	"encoding/json"

	"github.com/lib/pq"
)

type Repository struct {
	db *sql.DB
}

func NewRepository(db *sql.DB) *Repository {
	return &Repository{db: db}
}

func (r *Repository) CreateNote(userID int, filename, r2Key, mimeType string, fileSize int64) (*Note, error) {
	var n Note
	err := r.db.QueryRow(
		`INSERT INTO notes (user_id, filename, r2_key, mime_type, file_size, status)
		 VALUES ($1, $2, $3, $4, $5, 'processing')
		 RETURNING id, user_id, filename, r2_key, mime_type, file_size, status, created_at, updated_at`,
		userID, filename, r2Key, mimeType, fileSize,
	).Scan(&n.ID, &n.UserID, &n.Filename, &n.R2Key, &n.MimeType, &n.FileSize, &n.Status, &n.CreatedAt, &n.UpdatedAt)
	if err != nil {
		return nil, err
	}
	return &n, nil
}

func (r *Repository) CreateTextNote(userID int, filename, text string) (*Note, error) {
	var n Note
	err := r.db.QueryRow(
		`INSERT INTO notes (user_id, filename, source_type, raw_text, status)
		 VALUES ($1, $2, 'text', $3, 'processing')
		 RETURNING id, user_id, filename, source_type, r2_key, mime_type, file_size, raw_text, status, created_at, updated_at`,
		userID, filename, text,
	).Scan(&n.ID, &n.UserID, &n.Filename, &n.SourceType, &n.R2Key, &n.MimeType, &n.FileSize, &n.RawText, &n.Status, &n.CreatedAt, &n.UpdatedAt)
	if err != nil {
		return nil, err
	}
	return &n, nil
}

func (r *Repository) GetByID(userID, noteID int) (*Note, error) {
	var n Note
	err := r.db.QueryRow(
		`SELECT id, user_id, filename, source_type, r2_key, mime_type, file_size, raw_text, status, created_at, updated_at
		 FROM notes WHERE id = $1 AND user_id = $2`,
		noteID, userID,
	).Scan(&n.ID, &n.UserID, &n.Filename, &n.SourceType, &n.R2Key, &n.MimeType, &n.FileSize, &n.RawText, &n.Status, &n.CreatedAt, &n.UpdatedAt)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &n, nil
}

func (r *Repository) UpdateStatus(noteID int, status string) error {
	_, err := r.db.Exec(
		`UPDATE notes SET status = $1, updated_at = now() WHERE id = $2`,
		status, noteID,
	)
	return err
}

func (r *Repository) Delete(userID, noteID int) error {
	_, err := r.db.Exec(`DELETE FROM notes WHERE id = $1 AND user_id = $2`, noteID, userID)
	return err
}

func (r *Repository) UpdateRawText(noteID int, text string) error {
	_, err := r.db.Exec(
		`UPDATE notes SET raw_text = $1, updated_at = now() WHERE id = $2`,
		text, noteID,
	)
	return err
}

func (r *Repository) ListReadableByIDs(callerID int, ids []int) ([]Note, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	rows, err := r.db.Query(
		`SELECT n.id, n.user_id, n.filename, n.source_type, n.r2_key, n.mime_type, n.file_size, n.status, n.created_at, n.updated_at, `+sourceNameOf("n", "$2")+`, `+pendingFor("n", "$2")+`
		 FROM notes n
		 WHERE n.id = ANY($1)
		   AND `+readableBy("n", "$2"),
		pq.Array(ids), callerID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []Note
	for rows.Next() {
		var n Note
		if err := rows.Scan(&n.ID, &n.UserID, &n.Filename, &n.SourceType, &n.R2Key, &n.MimeType, &n.FileSize, &n.Status, &n.CreatedAt, &n.UpdatedAt, &n.SourceName, &n.Pending); err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

func (r *Repository) SaveSegments(noteID int, segs []Segment) error {
	b, err := json.Marshal(segs)
	if err != nil {
		return err
	}
	_, err = r.db.Exec(`UPDATE notes SET segments = $1 WHERE id = $2`, b, noteID)
	return err
}

func (r *Repository) GetSegments(noteID int) ([]Segment, error) {
	var b []byte
	if err := r.db.QueryRow(`SELECT segments FROM notes WHERE id = $1`, noteID).Scan(&b); err != nil {
		return nil, err
	}
	if len(b) == 0 {
		return nil, nil // text/pdf/old notes have no segments
	}
	var segs []Segment
	if err := json.Unmarshal(b, &segs); err != nil {
		return nil, err
	}
	return segs, nil
}

func (r *Repository) GetReadable(callerID, noteID int) (*Note, error) {
	var n Note
	err := r.db.QueryRow(
		`SELECT n.id, n.user_id, n.filename, n.source_type, n.r2_key, n.mime_type, n.file_size, n.raw_text, n.status, n.created_at, n.updated_at, `+sourceNameOf("n", "$2")+`
		 FROM notes n
		 WHERE n.id = $1
		   AND `+readableBy("n", "$2"),
		noteID, callerID,
	).Scan(&n.ID, &n.UserID, &n.Filename, &n.SourceType, &n.R2Key, &n.MimeType, &n.FileSize, &n.RawText, &n.Status, &n.CreatedAt, &n.UpdatedAt, &n.SourceName)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &n, nil
}

// ListWithSources returns the caller's own notes plus the notes in the selected
// sources the caller may read, newest first. SourceName is set for notes that
// belong to a source. callerID 0 means an anonymous visitor.
func (r *Repository) ListWithSources(callerID int, sourceIDs []int, f NoteFilter) ([]Note, error) {
	visible := searchableBy("n", "$1", "$2")
	if f.SourcesOnly {
		visible = inSelectedSources("n", "$1", "$2")
	}
	rows, err := r.db.Query(
		`SELECT n.id, n.user_id, n.filename, n.source_type, n.r2_key, n.mime_type, n.file_size, n.status, n.created_at, n.updated_at, `+sourceNameOf("n", "$1")+`, `+pendingFor("n", "$1")+`
		 FROM notes n
		 WHERE `+visible+`
		   AND ($3::text = '' OR n.filename ILIKE '%' || $3 || '%' OR n.raw_text ILIKE '%' || $3 || '%')
		   AND ($4::int IS NULL OR EXISTS (
		         SELECT 1 FROM chunk_refs cr
		         WHERE cr.note_id = n.id AND cr.book_id = $4
		         AND ($5::int IS NULL OR cr.chapter = $5)))
		 ORDER BY n.created_at DESC`,
		callerID, pq.Array(sourceIDs), f.Query, f.BookID, f.Chapter,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []Note
	for rows.Next() {
		var n Note
		if err := rows.Scan(&n.ID, &n.UserID, &n.Filename, &n.SourceType, &n.R2Key, &n.MimeType, &n.FileSize, &n.Status, &n.CreatedAt, &n.UpdatedAt, &n.SourceName, &n.Pending); err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}
