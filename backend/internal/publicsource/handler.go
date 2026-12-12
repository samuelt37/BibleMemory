package publicsource

import (
	"encoding/json"
	"log"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/samuelt37/BibleMemory/internal/auth"
)

type Handler struct {
	service *Service
}

func NewHandler(s *Service) *Handler {
	return &Handler{service: s}
}

func (h *Handler) RegisterRoutes(r chi.Router) {
	r.Get("/public/sources", h.List)
}

func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	// Anonymous visitors are allowed: userID stays 0 and sees published sources only.
	userID, _ := auth.UserIDFromContext(r.Context())

	sources, err := h.service.ListSources(userID)
	if err != nil {
		log.Printf("list public sources for user %d: %v", userID, err)
		http.Error(w, "failed to list sources", http.StatusInternalServerError)
		return
	}
	if sources == nil {
		sources = []PublicSource{}
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(sources)
}
