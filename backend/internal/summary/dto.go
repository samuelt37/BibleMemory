package summary

import "github.com/samuelt37/BibleMemory/internal/scripture"

type NoteUse struct {
	ID           int    `json:"id"`
	Quote        string `json:"quote"`
	SummaryQuote string `json:"summaryQuote,omitempty"`
	NoteQuote    string `json:"noteQuote"`
}

type Request struct {
	Scripture scripture.Query `json:"scripture"`
	Answers   []string        `json:"answers"`
	SourceIDs []int           `json:"sourceIds"` // selected public sources, searched together with the caller's own notes

}

type NoteRef struct {
	NoteID       int     `json:"noteId"`
	Title        string  `json:"title"`
	Quote        string  `json:"quote,omitempty"`
	SummaryQuote string  `json:"summaryQuote"`
	NoteQuote    string  `json:"noteQuote,omitempty"`
	SourceName   *string `json:"sourceName,omitempty"` // set when the note is in a public source
}

type Result struct {
	Accuracy  int       `json:"accuracy"`
	Feedback  string    `json:"feedback"`
	NotesUsed []NoteUse `json:"notesUsed,omitempty"` // from the model, internal
	Notes     []NoteRef `json:"notes,omitempty"`
}

type SummaryRequest = Request
type SummaryResult = Result
