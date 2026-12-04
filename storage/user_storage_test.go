package storage

import (
	"sync"
	"testing"

	"go-microservice/models"
)

func TestUserStorageCRUD(t *testing.T) {
	s := NewUserStorage()
	if users := s.List(); users == nil || len(users) != 0 {
		t.Fatalf("empty List() = %#v; want a non-nil empty slice", users)
	}
	if _, ok := s.Get(1); ok {
		t.Fatal("Get found a nonexistent user")
	}
	if _, ok := s.Update(1, models.User{}); ok {
		t.Fatal("Update created a nonexistent user")
	}
	if s.Delete(1) {
		t.Fatal("Delete succeeded for a nonexistent user")
	}
	first := s.Create(models.User{ID: 999, Name: "Alice", Email: "alice@example.com"})
	second := s.Create(models.User{Name: "Bob", Email: "bob@example.com"})
	if first.ID != 1 || second.ID != 2 {
		t.Fatalf("assigned IDs = %d, %d; want 1, 2", first.ID, second.ID)
	}
	users := s.List()
	if len(users) != 2 || users[0] != first || users[1] != second {
		t.Fatalf("List() = %+v; want users sorted by ID", users)
	}
	users[0].Name = "changed copy"
	if got, ok := s.Get(first.ID); !ok || got != first {
		t.Fatalf("List exposed mutable storage: Get() = %+v, %v", got, ok)
	}
	want := models.User{ID: first.ID, Name: "Updated", Email: "updated@example.com"}
	got, ok := s.Update(first.ID, models.User{ID: 999, Name: want.Name, Email: want.Email})
	if !ok || got != want {
		t.Fatalf("Update() = %+v, %v; want %+v, true", got, ok, want)
	}
	if got, ok = s.Get(first.ID); !ok || got != want {
		t.Fatalf("Get after Update() = %+v, %v", got, ok)
	}
	if !s.Delete(first.ID) || s.Delete(first.ID) {
		t.Fatal("Delete must succeed exactly once")
	}
	if _, ok := s.Get(first.ID); ok {
		t.Fatal("deleted user is still accessible")
	}
	if next := s.Create(models.User{}); next.ID != 3 {
		t.Fatalf("ID reused after deletion: %d", next.ID)
	}
}

func TestUserStorageConcurrentCRUD(t *testing.T) {
	s := NewUserStorage()
	const workers, perWorker = 16, 20
	ids := make(chan int, workers*perWorker)
	var wg sync.WaitGroup
	for range workers {
		wg.Go(func() {
			for range perWorker {
				u := s.Create(models.User{Name: "Alice", Email: "alice@example.com"})
				ids <- u.ID
				u.Name = "Updated"
				if got, ok := s.Update(u.ID, u); !ok || got != u {
					t.Errorf("concurrent Update(%d) = %+v, %v", u.ID, got, ok)
				}
				if got, ok := s.Get(u.ID); !ok || got != u {
					t.Errorf("concurrent Get(%d) = %+v, %v", u.ID, got, ok)
				}
				_ = s.List()
				if u.ID%2 == 0 && !s.Delete(u.ID) {
					t.Errorf("concurrent Delete(%d) failed", u.ID)
				}
			}
		})
	}
	wg.Wait()
	close(ids)
	seen := make(map[int]bool)
	for id := range ids {
		if id <= 0 || seen[id] {
			t.Errorf("invalid or duplicate ID: %d", id)
		}
		seen[id] = true
	}
	if len(seen) != workers*perWorker {
		t.Fatalf("unique IDs = %d; want %d", len(seen), workers*perWorker)
	}
	users := s.List()
	if len(users) != workers*perWorker/2 {
		t.Fatalf("remaining users = %d; want %d", len(users), workers*perWorker/2)
	}
	for i, u := range users {
		if u.ID != 2*i+1 || u.Name != "Updated" {
			t.Errorf("List()[%d] = %+v; want updated user %d", i, u, 2*i+1)
		}
	}
}
