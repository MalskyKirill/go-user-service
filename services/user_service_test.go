package services

import (
	"errors"
	"reflect"
	"testing"
	"time"

	"go-microservice/models"
	"go-microservice/storage"
)

type recordingPublisher struct {
	events []models.AuditEvent
}

func (p *recordingPublisher) Publish(event models.AuditEvent) {
	p.events = append(p.events, event)
}

func TestUserServiceCRUDAndAudit(t *testing.T) {
	audit := &recordingPublisher{}
	s := NewUserService(storage.NewUserStorage(), audit)
	before := time.Now()
	u, err := s.Create(models.User{ID: 999, Name: " Alice ", Email: " alice@example.com "})
	want := models.User{ID: 1, Name: "Alice", Email: "alice@example.com"}
	if err != nil || u != want {
		t.Fatalf("Create() = %+v, %v; want %+v", u, err, want)
	}
	if got, err := s.Get(u.ID); err != nil || got != want {
		t.Fatalf("Get() = %+v, %v", got, err)
	}
	if got := s.List(); !reflect.DeepEqual(got, []models.User{want}) {
		t.Fatalf("List() = %+v", got)
	}
	want.Name, want.Email = "Bob", "bob@example.com"
	u, err = s.Update(u.ID, models.User{ID: 999, Name: " Bob ", Email: " bob@example.com "})
	if err != nil || u != want {
		t.Fatalf("Update() = %+v, %v; want %+v", u, err, want)
	}
	if err := s.Delete(u.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Get(u.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Get after Delete() error = %v", err)
	}
	if len(audit.events) != 3 {
		t.Fatalf("audit events = %+v; want CREATE, UPDATE, DELETE only", audit.events)
	}
	for i, action := range []string{"CREATE", "UPDATE", "DELETE"} {
		event := audit.events[i]
		if event.Action != action || event.UserID != u.ID || event.Status != "success" {
			t.Errorf("audit event %d = %+v", i, event)
		}
		if event.Timestamp.Before(before) || event.Timestamp.After(time.Now()) || event.Timestamp.Location() != time.UTC {
			t.Errorf("invalid audit timestamp: %v", event.Timestamp)
		}
	}
}

func TestUserServiceErrorsDoNotMutateOrPublish(t *testing.T) {
	audit := &recordingPublisher{}
	s := NewUserService(storage.NewUserStorage(), audit)
	u, err := s.Create(models.User{Name: "Alice", Email: "alice@example.com"})
	if err != nil {
		t.Fatal(err)
	}
	audit.events = nil
	for _, invalid := range []models.User{
		{}, {Name: " \t", Email: "alice@example.com"},
		{Name: "Alice"}, {Name: "Alice", Email: "bad"},
	} {
		if _, err := s.Create(invalid); !errors.Is(err, ErrInvalidUser) {
			t.Errorf("Create(%+v) error = %v", invalid, err)
		}
		if _, err := s.Update(u.ID, invalid); !errors.Is(err, ErrInvalidUser) {
			t.Errorf("Update(%+v) error = %v", invalid, err)
		}
	}
	if _, err := s.Get(999); !errors.Is(err, ErrNotFound) {
		t.Errorf("Get missing user error = %v", err)
	}
	if _, err := s.Update(999, u); !errors.Is(err, ErrNotFound) {
		t.Errorf("Update missing user error = %v", err)
	}
	if err := s.Delete(999); !errors.Is(err, ErrNotFound) {
		t.Errorf("Delete missing user error = %v", err)
	}
	if got := s.List(); !reflect.DeepEqual(got, []models.User{u}) {
		t.Fatalf("failed operations changed users: %+v", got)
	}
	if len(audit.events) != 0 {
		t.Fatalf("failed operations published events: %+v", audit.events)
	}
}

func TestUserServiceWithoutAudit(t *testing.T) {
	s := NewUserService(storage.NewUserStorage(), nil)
	u, err := s.Create(models.User{Name: "Alice", Email: "alice@example.com"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Update(u.ID, u); err != nil {
		t.Fatal(err)
	}
	if err := s.Delete(u.ID); err != nil {
		t.Fatal(err)
	}
}
