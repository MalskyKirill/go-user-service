package services

import (
	"errors"
	"strings"
	"time"

	"go-microservice/models"
)

var ErrNotFound = errors.New("user not found")
var ErrInvalidUser = errors.New("invalid user")

type UserRepository interface {
	List() []models.User
	Get(int) (models.User, bool)
	Create(models.User) models.User
	Update(int, models.User) (models.User, bool)
	Delete(int) bool
}

type AuditPublisher interface {
	Publish(models.AuditEvent)
}

type UserService struct {
	repo  UserRepository
	audit AuditPublisher
}

func NewUserService(
	repo UserRepository,
	audit AuditPublisher,
) *UserService {

	return &UserService{
		repo:  repo,
		audit: audit,
	}
}

func (s *UserService) List() []models.User {
	return s.repo.List()
}

func (s *UserService) Get(id int) (models.User, error) {
	u, ok := s.repo.Get(id)

	if !ok {
		return models.User{}, ErrNotFound
	}

	return u, nil
}

func normalize(u models.User) (models.User, error) {
	u.Name = strings.TrimSpace(u.Name)
	u.Email = strings.TrimSpace(u.Email)

	if err := u.Validate(); err != nil {
		return models.User{}, errors.Join(
			ErrInvalidUser,
			err,
		)
	}

	return u, nil
}

func (s *UserService) emit(action string, id int) {
	if s.audit != nil {
		s.audit.Publish(models.AuditEvent{
			Action:    action,
			UserID:    id,
			Timestamp: time.Now().UTC(),
			Status:    "success",
		})
	}
}

func (s *UserService) Create(
	u models.User,
) (models.User, error) {

	u, err := normalize(u)

	if err != nil {
		return models.User{}, err
	}

	u = s.repo.Create(u)

	s.emit("CREATE", u.ID)

	return u, nil
}

func (s *UserService) Update(
	id int,
	u models.User,
) (models.User, error) {

	u, err := normalize(u)

	if err != nil {
		return models.User{}, err
	}

	u, ok := s.repo.Update(id, u)

	if !ok {
		return models.User{}, ErrNotFound
	}

	s.emit("UPDATE", u.ID)

	return u, nil
}

func (s *UserService) Delete(id int) error {
	if !s.repo.Delete(id) {
		return ErrNotFound
	}

	s.emit("DELETE", id)

	return nil
}
