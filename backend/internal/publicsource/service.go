package publicsource

type Service struct {
	repo *Repository
}

func NewService(repo *Repository) *Service {
	return &Service{repo: repo}
}

// ListSources returns the sources visible to the caller (0 = anonymous).
func (s *Service) ListSources(callerID int) ([]PublicSource, error) {
	return s.repo.ListVisible(callerID)
}
