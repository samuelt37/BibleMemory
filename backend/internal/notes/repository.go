package notes

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"

	"github.com/lib/pq"
	"github.com/pgvector/pgvector-go"
)

type Repository struct {
	db *sql.DB
}

func NewRepository(db *sql.DB) *Repository {
	return &Repository{db: db}
}

// readableBy is the single definition of who may read a note: its owner, or
// anyone (including anonymous visitors, callerID 0) if the note belongs to a
// published public source. noteAlias is the notes table alias in the query
// (e.g. "n"); callerParam is the placeholder holding the caller's user id.
func readableBy(noteAlias, callerParam string) string {
	return fmt.Sprintf(
		`(%[1]s.user_id = %[2]s OR EXISTS (
			SELECT 1 FROM public_sources ps
			WHERE ps.id = %[1]s.public_source_id AND ps.status = 'published'))`,
		noteAlias, callerParam,
	)
}

// searchableBy narrows readableBy for retrieval: the caller's own notes, plus
// notes in the sources they selected (sourcesParam holds an int[]). A published
// source that was not selected stays out of the results.
func searchableBy(noteAlias, callerParam, sourcesParam string) string {
	return fmt.Sprintf(
		`(%[4]s AND (%[1]s.user_id = %[2]s OR %[1]s.public_source_id = ANY(%[3]s::int[])))`,
		noteAlias, callerParam, sourcesParam, readableBy(noteAlias, callerParam),
	)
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

func (r *Repository) ListByUser(userID int, f NoteFilter) ([]Note, error) {
	rows, err := r.db.Query(
		`SELECT n.id, n.user_id, n.filename, n.source_type, n.r2_key, n.mime_type, n.file_size, n.status, n.created_at, n.updated_at
		FROM notes n
		WHERE n.user_id = $1
		AND ($2::text = '' OR n.filename ILIKE '%' || $2 || '%' OR n.raw_text ILIKE '%' || $2 || '%')
		AND ($3::int IS NULL OR EXISTS (
				SELECT 1 FROM chunk_refs cr
				WHERE cr.note_id = n.id AND cr.book_id = $3
				AND ($4::int IS NULL OR cr.chapter = $4)))
		ORDER BY n.created_at DESC`,
		userID, f.Query, f.BookID, f.Chapter,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var notesList []Note
	for rows.Next() {
		var n Note
		if err := rows.Scan(&n.ID, &n.UserID, &n.Filename, &n.SourceType, &n.R2Key, &n.MimeType, &n.FileSize, &n.Status, &n.CreatedAt, &n.UpdatedAt); err != nil {
			return nil, err
		}
		notesList = append(notesList, n)
	}
	return notesList, rows.Err()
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

func (r *Repository) ListByIDs(userID int, ids []int) ([]Note, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	rows, err := r.db.Query(
		`SELECT id, user_id, filename, source_type, r2_key, mime_type, file_size, status, created_at, updated_at
		 FROM notes WHERE user_id = $1 AND id = ANY($2)`,
		userID, pq.Array(ids),
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []Note
	for rows.Next() {
		var n Note
		if err := rows.Scan(&n.ID, &n.UserID, &n.Filename, &n.SourceType, &n.R2Key, &n.MimeType, &n.FileSize, &n.Status, &n.CreatedAt, &n.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

// ListReadableByIDs returns the notes among ids that the caller may read.
// callerID 0 means an anonymous visitor.
func (r *Repository) ListReadableByIDs(callerID int, ids []int) ([]Note, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	rows, err := r.db.Query(
		`SELECT n.id, n.user_id, n.filename, n.source_type, n.r2_key, n.mime_type, n.file_size, n.status, n.created_at, n.updated_at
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
		if err := rows.Scan(&n.ID, &n.UserID, &n.Filename, &n.SourceType, &n.R2Key, &n.MimeType, &n.FileSize, &n.Status, &n.CreatedAt, &n.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

type ChunkRepository struct {
	db *sql.DB
}

func NewChunkRepository(db *sql.DB) *ChunkRepository {
	return &ChunkRepository{db: db}
}

func (r *ChunkRepository) Create(userID, noteID int, content string, embedding []float32, refs []verseRef, startSeconds *int) error {
	tx, err := r.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback() // no-op after a successful Commit

	var chunkID int
	err = tx.QueryRow(
		`INSERT INTO note_chunks (note_id, user_id, content, embedding, start_seconds)
		 VALUES ($1, $2, $3, $4, $5)
		 RETURNING id`,
		noteID, userID, content, pgvector.NewVector(embedding), startSeconds,
	).Scan(&chunkID)
	if err != nil {
		return err
	}

	// only tagged chunks get a ref row
	for _, ref := range refs {
		if ref.BookID == nil {
			continue
		}

		var quotesArg any // nil stores NULL
		if len(ref.Quotes) > 0 {
			b, _ := json.Marshal(ref.Quotes)
			quotesArg = string(b)
		}

		_, err = tx.Exec(
			`INSERT INTO chunk_refs (user_id, note_id, chunk_id, book_id, chapter, verse_start, verse_end, quotes)
			 VALUES ($1, $2, $3, $4, $5, $6, $7, $8::jsonb)
			 ON CONFLICT DO NOTHING`,
			userID, noteID, chunkID, *ref.BookID, ref.Chapter, ref.VerseStart, ref.VerseEnd, quotesArg,
		)
		if err != nil {
			return err
		}
	}

	return tx.Commit()
}

func (r *ChunkRepository) ListByNote(noteID int) ([]Chunk, error) {
	rows, err := r.db.Query(
		`SELECT c.id, c.note_id, c.content, c.start_seconds,
		        COALESCE(
		          json_agg(json_build_object(
		            'id', cr.id, 'bookId', cr.book_id, 'endBookId', cr.end_book_id,
		            'chapter', cr.chapter, 'endChapter', cr.end_chapter,
		            'verseStart', cr.verse_start, 'verseEnd', cr.verse_end,
		            'source', cr.source, 'quotes', cr.quotes
		          ) ORDER BY cr.id) FILTER (WHERE cr.id IS NOT NULL),
		          '[]'
		        )
		 FROM note_chunks c
		 LEFT JOIN chunk_refs cr ON cr.chunk_id = c.id
		 WHERE c.note_id = $1
		 GROUP BY c.id
		 ORDER BY c.id`,
		noteID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	chunks := []Chunk{}
	for rows.Next() {
		var c Chunk
		var raw []byte
		if err := rows.Scan(&c.ID, &c.NoteID, &c.Content, &c.StartSeconds, &raw); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(raw, &c.Refs); err != nil {
			return nil, err
		}
		chunks = append(chunks, c)
	}
	return chunks, rows.Err()
}

func (r *ChunkRepository) FindReferences(userID, startBookID, endBookID int, queryEmb []float32, sourceIDs []int) ([]ChunkHit, error) {
	loBook, hiBook := startBookID, endBookID
	if hiBook < loBook {
		loBook, hiBook = hiBook, loBook
	}

	// Chunks the caller may search: their own, plus those in a selected,
	// published source. userID 0 (anonymous) matches no chunk of its own.
	visible := searchableBy("n", "$1", "$4")

	query := `SELECT c.id, c.note_id, n.filename, c.content
			FROM note_chunks c
			JOIN notes n ON n.id = c.note_id
			WHERE ` + visible + `
			AND EXISTS (SELECT 1 FROM chunk_refs cr
						WHERE cr.chunk_id = c.id AND cr.book_id BETWEEN $2 AND $3)
			ORDER BY c.created_at DESC
			LIMIT 5`
	args := []any{userID, loBook, hiBook, pq.Array(sourceIDs)}

	if queryEmb != nil {
		query = `SELECT c.id, c.note_id, n.filename, c.content
			FROM note_chunks c
			JOIN notes n ON n.id = c.note_id
			WHERE ` + visible + `
			AND EXISTS (SELECT 1 FROM chunk_refs cr
						WHERE cr.chunk_id = c.id AND cr.book_id BETWEEN $2 AND $3)
			AND c.embedding IS NOT NULL
			ORDER BY c.embedding <=> $5
			LIMIT 5`
		args = append(args, pgvector.NewVector(queryEmb))
	}

	rows, err := r.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var contents []ChunkHit
	for rows.Next() {
		var c ChunkHit
		if err := rows.Scan(&c.ChunkID, &c.NoteID, &c.Title, &c.Content); err != nil {
			return nil, err
		}
		contents = append(contents, c)
	}
	return contents, rows.Err()
}

func (r *ChunkRepository) CountByBooks(userID, startBookID, endBookID int) (int, error) {
	loBook, hiBook := startBookID, endBookID
	if hiBook < loBook {
		loBook, hiBook = hiBook, loBook
	}

	var count int
	err := r.db.QueryRow(
		`SELECT count(*) 
		FROM note_chunks c
		WHERE user_id = $1 
		AND EXISTS (SELECT 1 FROM chunk_refs cr
						WHERE cr.chunk_id = c.id AND cr.book_id BETWEEN $2 AND $3)`,
		userID, loBook, hiBook,
	).Scan(&count)
	return count, err
}

func (r *ChunkRepository) SearchNoteIDs(
	userID int,
	queryEmb []float32,
	bookID, chapter *int,
	maxDist float64,
	limit int,
	sourceIDs []int,
) ([]int, error) {
	// Chunks the caller may search: their own, plus those in a selected,
	// published source. userID 0 (anonymous) matches no chunk of its own.
	visible := searchableBy("n", "$1", "$7")

	rows, err := r.db.Query(
		`SELECT c.note_id
		FROM note_chunks c
		JOIN notes n ON n.id = c.note_id
		WHERE `+visible+`
		AND c.embedding IS NOT NULL
		AND ($3::int IS NULL OR EXISTS (
				SELECT 1 FROM chunk_refs cr
				WHERE cr.chunk_id = c.id
				AND cr.book_id = $3
				AND ($4::int IS NULL OR cr.chapter = $4)))
		GROUP BY c.note_id
		HAVING MIN(c.embedding <=> $2) <= $5
		ORDER BY MIN(c.embedding <=> $2)
		LIMIT $6`,
		userID, pgvector.NewVector(queryEmb), bookID, chapter, maxDist, limit, pq.Array(sourceIDs),
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var ids []int
	for rows.Next() {
		var id int
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

func (r *ChunkRepository) ReplaceRefs(userID, noteID, chunkID int, refs []verseRef) error {
	tx, err := r.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if _, err = tx.Exec(`DELETE FROM chunk_refs WHERE chunk_id = $1 AND source = 'auto'`, chunkID); err != nil {
		return err
	}
	for _, ref := range refs {
		if ref.BookID == nil {
			continue
		}

		var quotesArg any // nil stores NULL
		if len(ref.Quotes) > 0 {
			b, _ := json.Marshal(ref.Quotes)
			quotesArg = string(b)
		}

		if _, err = tx.Exec(
			`INSERT INTO chunk_refs (user_id, note_id, chunk_id, book_id, chapter, verse_start, verse_end, quotes)
			 VALUES ($1, $2, $3, $4, $5, $6, $7, $8::jsonb)
			 ON CONFLICT DO NOTHING`,
			userID, noteID, chunkID, *ref.BookID, ref.Chapter, ref.VerseStart, ref.VerseEnd, quotesArg,
		); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (r *ChunkRepository) CreateWithRefs(ctx context.Context, userID, noteID int, content string, embedding []float32, refs []verseRef, startSeconds *int) (int, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	var chunkID int
	err = tx.QueryRowContext(ctx, `
		INSERT INTO note_chunks (note_id, user_id, content, embedding, source, start_seconds)
		VALUES ($1, $2, $3, $4, 'user', $5)
		RETURNING id`,
		noteID, userID, content, pgvector.NewVector(embedding), startSeconds).Scan(&chunkID)
	if err != nil {
		return 0, err
	}

	for _, ref := range refs {
		var quotesArg any
		if len(ref.Quotes) > 0 {
			b, _ := json.Marshal(ref.Quotes)
			quotesArg = string(b)
		}
		_, err := tx.ExecContext(ctx, `
			INSERT INTO chunk_refs (user_id, note_id, chunk_id, book_id, chapter, verse_start,
									end_book_id, end_chapter, verse_end, source, quotes)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, 'user', $10::jsonb)
			ON CONFLICT DO NOTHING`,
			userID, noteID, chunkID, ref.BookID, ref.Chapter, ref.VerseStart,
			ref.EndBookID, ref.EndChapter, ref.VerseEnd, quotesArg)
		if err != nil {
			return 0, err
		}
	}

	return chunkID, tx.Commit()
}

func (r *ChunkRepository) DeleteRefs(ctx context.Context, userID, noteID int, ref verseRef) ([]DeletedRef, error) {
	rows, err := r.db.QueryContext(ctx, `
	DELETE FROM chunk_refs
	WHERE user_id = $1
	  AND note_id = $2
	  AND book_id = $3
	  AND chapter      IS NOT DISTINCT FROM $4::int
	  AND verse_start  IS NOT DISTINCT FROM $5::int
	  AND end_book_id  IS NOT DISTINCT FROM $6::int
	  AND end_chapter  IS NOT DISTINCT FROM $7::int
	  AND verse_end    IS NOT DISTINCT FROM $8::int
	RETURNING chunk_id, source, book_id, chapter, verse_start, end_book_id, end_chapter, verse_end`,
		userID, noteID, ref.BookID, ref.Chapter, ref.VerseStart,
		ref.EndBookID, ref.EndChapter, ref.VerseEnd)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	deleted := []DeletedRef{}
	for rows.Next() {
		var d DeletedRef
		var source string
		if err := rows.Scan(
			&d.ChunkID, &source, &d.BookID, &d.Chapter, &d.VerseStart,
			&d.EndBookID, &d.EndChapter, &d.VerseEnd,
		); err != nil {
			return nil, err
		}
		d.Source = &source
		deleted = append(deleted, d)
	}
	return deleted, rows.Err()
}

func (r *ChunkRepository) CountByBook(ctx context.Context, userID int) ([]BookNoteCount, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT b AS book_id, COUNT(DISTINCT cr.note_id)
		FROM chunk_refs cr
		CROSS JOIN LATERAL generate_series(
			cr.book_id, COALESCE(cr.end_book_id, cr.book_id)
		) AS b
		WHERE cr.user_id = $1
		GROUP BY b`, userID)
	if err != nil {
		return nil, fmt.Errorf("count notes by book: %w", err)
	}
	defer rows.Close()

	var out []BookNoteCount
	for rows.Next() {
		var c BookNoteCount
		if err := rows.Scan(&c.BookID, &c.Count); err != nil {
			return nil, fmt.Errorf("scan note count: %w", err)
		}
		out = append(out, c)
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
		`SELECT n.id, n.user_id, n.filename, n.source_type, n.r2_key, n.mime_type, n.file_size, n.raw_text, n.status, n.created_at, n.updated_at
		 FROM notes n
		 WHERE n.id = $1
		   AND `+readableBy("n", "$2"),
		noteID, callerID,
	).Scan(&n.ID, &n.UserID, &n.Filename, &n.SourceType, &n.R2Key, &n.MimeType, &n.FileSize, &n.RawText, &n.Status, &n.CreatedAt, &n.UpdatedAt)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &n, nil
}

func (r *Repository) ListBySource(callerID, sourceID int, f NoteFilter) ([]Note, error) {
	rows, err := r.db.Query(
		`SELECT n.id, n.user_id, n.filename, n.source_type, n.r2_key, n.mime_type, n.file_size, n.status, n.created_at, n.updated_at
		 FROM notes n
		 WHERE n.public_source_id = $1
		   AND `+readableBy("n", "$2")+`
		   AND ($3::text = '' OR n.filename ILIKE '%' || $3 || '%' OR n.raw_text ILIKE '%' || $3 || '%')
		   AND ($4::int IS NULL OR EXISTS (
		         SELECT 1 FROM chunk_refs cr
		         WHERE cr.note_id = n.id AND cr.book_id = $4
		         AND ($5::int IS NULL OR cr.chapter = $5)))
		 ORDER BY n.created_at DESC`,
		sourceID, callerID, f.Query, f.BookID, f.Chapter,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []Note
	for rows.Next() {
		var n Note
		if err := rows.Scan(&n.ID, &n.UserID, &n.Filename, &n.SourceType, &n.R2Key, &n.MimeType, &n.FileSize, &n.Status, &n.CreatedAt, &n.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}
