package publicsource

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strconv"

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

func (h *Handler) RegisterProtectedRoutes(r chi.Router) {
	r.Post("/public/sources", h.Create)
	r.Post("/public/sources/{id}/publish", h.Publish)
	r.Post("/public/sources/{id}/unpublish", h.Unpublish)
	r.Get("/notes/{id}/sources", h.GetNoteSources)
	r.Put("/notes/{id}/sources", h.PutNoteSources)
	r.Get("/me/permissions", h.Permissions)
	r.Delete("/public/sources/{id}", h.Delete)
}

// caller returns the signed-in user's id, or writes 401. The router also
// requires auth for these routes; this keeps the handler safe on its own.
func caller(w http.ResponseWriter, r *http.Request) (int, bool) {
	id, ok := auth.UserIDFromContext(r.Context())
	if !ok || id == 0 {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return 0, false
	}
	return id, true
}

func pathID(w http.ResponseWriter, r *http.Request) (int, bool) {
	id, err := strconv.Atoi(chi.URLParam(r, "id"))
	if err != nil || id <= 0 {
		http.Error(w, "invalid id", http.StatusBadRequest)
		return 0, false
	}
	return id, true
}

func decodeBody(w http.ResponseWriter, r *http.Request, dst any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	if err := json.NewDecoder(r.Body).Decode(dst); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return false
	}
	return true
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

// fail maps domain errors to status codes; anything else is a 500.
func fail(w http.ResponseWriter, what string, err error) {
	switch {
	case errors.Is(err, ErrNotFound):
		http.Error(w, "not found", http.StatusNotFound)
	case errors.Is(err, ErrForbidden):
		http.Error(w, "forbidden", http.StatusForbidden)
	case errors.Is(err, ErrInvalidName):
		http.Error(w, "name must be 1 to 100 characters", http.StatusBadRequest)
	default:
		log.Printf("%s: %v", what, err)
		http.Error(w, "internal error", http.StatusInternalServerError)
	}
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

func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	userID, ok := caller(w, r)
	if !ok {
		return
	}
	var body struct {
		Name string `json:"name"`
	}
	if !decodeBody(w, r, &body) {
		return
	}
	src, err := h.service.CreateSource(userID, body.Name)
	if err != nil {
		fail(w, "create source", err)
		return
	}
	writeJSON(w, http.StatusCreated, src)
}

func (h *Handler) Publish(w http.ResponseWriter, r *http.Request) {
	userID, ok := caller(w, r)
	if !ok {
		return
	}
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	n, err := h.service.Publish(userID, id)
	if err != nil {
		fail(w, "publish source", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]int{"published": n})
}

func (h *Handler) Unpublish(w http.ResponseWriter, r *http.Request) {
	userID, ok := caller(w, r)
	if !ok {
		return
	}
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if err := h.service.Unpublish(userID, id); err != nil {
		fail(w, "unpublish source", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) GetNoteSources(w http.ResponseWriter, r *http.Request) {
	userID, ok := caller(w, r)
	if !ok {
		return
	}
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	list, err := h.service.NoteSources(userID, id)
	if err != nil {
		fail(w, "list note sources", err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (h *Handler) PutNoteSources(w http.ResponseWriter, r *http.Request) {
	userID, ok := caller(w, r)
	if !ok {
		return
	}
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	// a pointer tells a missing field apart from an explicit empty list
	var body struct {
		SourceIDs *[]int `json:"sourceIds"`
	}
	if !decodeBody(w, r, &body) {
		return
	}
	if body.SourceIDs == nil {
		http.Error(w, "sourceIds is required", http.StatusBadRequest)
		return
	}
	if err := h.service.SetNoteSources(userID, id, *body.SourceIDs); err != nil {
		fail(w, "set note sources", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// Permissions tells the frontend what the signed-in user may do, so it can
// hide controls they can't use. The server still enforces every rule.
func (h *Handler) Permissions(w http.ResponseWriter, r *http.Request) {
	userID, ok := caller(w, r)
	if !ok {
		return
	}
	can, err := h.service.CanPublish(userID)
	if err != nil {
		fail(w, "check permissions", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"canPublish": can})
}

func (h *Handler) Delete(w http.ResponseWriter, r *http.Request) {
	userID, ok := caller(w, r)
	if !ok {
		return
	}
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if err := h.service.DeleteSource(userID, id); err != nil {
		fail(w, "delete source", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
