package storage

import (
	"go-microservice/models"
	"sort"
	"sync"
)

type UserStorage struct {
	mu     sync.RWMutex
	users  map[int]models.User
	nextID int
}

func NewUserStorage() *UserStorage {
	return &UserStorage{
		users:  make(map[int]models.User),
		nextID: 1,
	}
}

func (s *UserStorage) List() []models.User {
	s.mu.RLock()

	users := make([]models.User, 0, len(s.users))

	for _, u := range s.users {
		users = append(users, u)
	}

	s.mu.RUnlock()

	sort.Slice(users, func(i, j int) bool {
		return users[i].ID < users[j].ID
	})

	return users
}

func (s *UserStorage) Get(id int) (models.User, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	u, ok := s.users[id]

	return u, ok
}

func (s *UserStorage) Create(u models.User) models.User {
	s.mu.Lock()
	defer s.mu.Unlock()

	u.ID = s.nextID
	s.nextID++

	s.users[u.ID] = u

	return u
}

func (s *UserStorage) Update(id int, u models.User) (models.User, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, ok := s.users[id]; !ok {
		return models.User{}, false
	}

	u.ID = id
	s.users[id] = u

	return u, true
}

func (s *UserStorage) Delete(id int) bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, ok := s.users[id]; !ok {
		return false
	}

	delete(s.users, id)

	return true
}
