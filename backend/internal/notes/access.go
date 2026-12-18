package notes

import "fmt"

// liveInSource is true for a note that has at least one published link.
func readableBy(noteAlias, callerParam string) string {
	return fmt.Sprintf(
		`(%[1]s.user_id = %[2]s OR EXISTS (
			SELECT 1 FROM public_source_notes psn
			WHERE psn.note_id = %[1]s.id AND psn.published_at IS NOT NULL))`,
		noteAlias, callerParam,
	)
}

// searchableBy: the caller's own notes, plus notes that are live in one of the
// selected sources (sourcesParam holds an int[]). EXISTS, not a join, so a note
// in two selected sources is returned once.
func searchableBy(noteAlias, callerParam, sourcesParam string) string {
	return fmt.Sprintf(
		`(%[1]s.user_id = %[2]s OR EXISTS (
			SELECT 1 FROM public_source_notes psn
			WHERE psn.note_id = %[1]s.id
			  AND psn.published_at IS NOT NULL
			  AND psn.source_id = ANY(%[3]s::int[])))`,
		noteAlias, callerParam, sourcesParam,
	)
}

// sourceNameOf is one label per note: the first live source by name. Pending
// links are never shown.
func sourceNameOf(noteAlias, callerParam string) string {
	return fmt.Sprintf(
		`(SELECT ps.name FROM public_source_notes psn
		  JOIN public_sources ps ON ps.id = psn.source_id
		  WHERE psn.note_id = %[1]s.id
		    AND (psn.published_at IS NOT NULL OR ps.owner_user_id = %[2]s)
		  ORDER BY ps.name LIMIT 1)`,
		noteAlias, callerParam,
	)
}

// inSelectedSources: notes linked to one of the selected sources, and nothing
// else. A live link counts for everyone; a pending link only for the note's
// owner. The caller's other notes are left out.
func inSelectedSources(noteAlias, callerParam, sourcesParam string) string {
	return fmt.Sprintf(
		`EXISTS (
			SELECT 1 FROM public_source_notes psn
			WHERE psn.note_id = %[1]s.id
			  AND psn.source_id = ANY(%[3]s::int[])
			  AND (psn.published_at IS NOT NULL OR %[1]s.user_id = %[2]s))`,
		noteAlias, callerParam, sourcesParam,
	)
}

// pendingFor is true for the note's owner when the note has a link into a source
// that is not published yet. It is always false for anyone else.
func pendingFor(noteAlias, callerParam string) string {
	return fmt.Sprintf(
		`(%[1]s.user_id = %[2]s AND EXISTS (
			SELECT 1 FROM public_source_notes psn
			WHERE psn.note_id = %[1]s.id AND psn.published_at IS NULL))`,
		noteAlias, callerParam,
	)
}
