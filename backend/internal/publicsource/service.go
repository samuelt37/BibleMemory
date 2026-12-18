package publicsource

import (
	"strings"
	"unicode/utf8"
)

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

const maxNameLen = 100

func (s *Service) requirePublisher(userID int) error {
	ok, err := s.repo.CanPublish(userID)
	if err != nil {
		return err
	}
	if !ok {
		return ErrForbidden
	}
	return nil
}

func (s *Service) CreateSource(ownerID int, name string) (*PublicSource, error) {
	if err := s.requirePublisher(ownerID); err != nil {
		return nil, err
	}
	name = strings.TrimSpace(name)
	if name == "" || utf8.RuneCountInString(name) > maxNameLen {
		return nil, ErrInvalidName
	}
	return s.repo.Create(ownerID, name)
}

func (s *Service) Publish(ownerID, sourceID int) (int, error) {
	if err := s.requirePublisher(ownerID); err != nil {
		return 0, err
	}
	return s.repo.Publish(ownerID, sourceID)
}

func (s *Service) Unpublish(ownerID, sourceID int) error {
	return s.repo.Unpublish(ownerID, sourceID)
}

func (s *Service) NoteSources(ownerID, noteID int) ([]NoteSource, error) {
	return s.repo.NoteSources(ownerID, noteID)
}

func (s *Service) SetNoteSources(ownerID, noteID int, sourceIDs []int) error {
	if len(sourceIDs) > 0 {
		if err := s.requirePublisher(ownerID); err != nil {
			return err
		}
	}
	return s.repo.SetNoteSources(ownerID, noteID, sourceIDs)
}

func (s *Service) CanPublish(userID int) (bool, error) {
	return s.repo.CanPublish(userID)
}

func (s *Service) DeleteSource(ownerID, sourceID int) error {
	return s.repo.Delete(ownerID, sourceID)
}
