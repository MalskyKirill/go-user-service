package handlers

import (
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"strconv"

	"go-microservice/models"
	"go-microservice/services"

	"github.com/gorilla/mux"
)

type UserHandler struct {
	service *services.UserService
}

func NewUserHandler(service *services.UserService) *UserHandler {
	return &UserHandler{
		service: service,
	}
}

func (h *UserHandler) Register(r *mux.Router) {
	r.HandleFunc("/api/users", h.List).
		Methods(http.MethodGet)

	r.HandleFunc("/api/users", h.Create).
		Methods(http.MethodPost)

	r.HandleFunc("/api/users/{id}", h.Get).
		Methods(http.MethodGet)

	r.HandleFunc("/api/users/{id}", h.Update).
		Methods(http.MethodPut)

	r.HandleFunc("/api/users/{id}", h.Delete).
		Methods(http.MethodDelete)
}

func respond(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)

	if err := json.NewEncoder(w).Encode(data); err != nil {
		log.Printf("response encoding failed: %v", err)
	}
}

func failure(w http.ResponseWriter, status int, message string) {
	respond(w, status, map[string]string{
		"error": message,
	})
}

func serviceError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, services.ErrNotFound):
		failure(w, 404, "user not found")

	case errors.Is(err, services.ErrInvalidUser):
		failure(w, 400, err.Error())

	default:
		log.Printf("service error: %v", err)
		failure(w, 500, "internal server error")
	}
}

func parseID(w http.ResponseWriter, r *http.Request) (int, bool) {
	id, err := strconv.Atoi(mux.Vars(r)["id"])

	if err != nil || id <= 0 {
		failure(w, 400, "invalid user id")
		return 0, false
	}

	return id, true
}

func decodeUser(
	w http.ResponseWriter,
	r *http.Request,
) (models.User, bool) {

	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)

	var u *models.User

	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()

	if err := dec.Decode(&u); err != nil || u == nil {
		failure(w, 400, "invalid JSON user")
		return models.User{}, false
	}

	if err := dec.Decode(new(any)); err != io.EOF {
		failure(w, 400, "expected a single JSON object")
		return models.User{}, false
	}

	return *u, true
}

func (h *UserHandler) List(
	w http.ResponseWriter,
	r *http.Request,
) {
	respond(w, 200, h.service.List())
}

func (h *UserHandler) Get(
	w http.ResponseWriter,
	r *http.Request,
) {
	id, ok := parseID(w, r)

	if !ok {
		return
	}

	u, err := h.service.Get(id)

	if err != nil {
		serviceError(w, err)
		return
	}

	respond(w, 200, u)
}

func (h *UserHandler) Create(
	w http.ResponseWriter,
	r *http.Request,
) {
	u, ok := decodeUser(w, r)

	if !ok {
		return
	}

	saved, err := h.service.Create(u)

	if err != nil {
		serviceError(w, err)
		return
	}

	w.Header().Set(
		"Location",
		"/api/users/"+strconv.Itoa(saved.ID),
	)

	respond(w, 201, saved)
}

func (h *UserHandler) Update(
	w http.ResponseWriter,
	r *http.Request,
) {
	id, ok := parseID(w, r)

	if !ok {
		return
	}

	u, ok := decodeUser(w, r)

	if !ok {
		return
	}

	saved, err := h.service.Update(id, u)

	if err != nil {
		serviceError(w, err)
		return
	}

	respond(w, 200, saved)
}

func (h *UserHandler) Delete(
	w http.ResponseWriter,
	r *http.Request,
) {
	id, ok := parseID(w, r)

	if !ok {
		return
	}

	if err := h.service.Delete(id); err != nil {
		serviceError(w, err)
		return
	}

	w.WriteHeader(204)
}
