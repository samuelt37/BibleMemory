package publicsource

// PublicSource is a named set of notes that can be published for anyone to review against.
type PublicSource struct {
	ID     int    `json:"id"`
	Name   string `json:"name"`
	Status string `json:"status"` // "draft" or "published"
}
