package services

import (
	"context"
	"errors"
	"reflect"
	"sync"
	"testing"
	"time"

	"go-microservice/models"
)

type auditWriterFunc func(context.Context, models.AuditEvent) error

func (f auditWriterFunc) WriteAudit(ctx context.Context, event models.AuditEvent) error {
	return f(ctx, event)
}

func TestAuditServiceAsyncAndDrain(t *testing.T) {
	entered, release := make(chan struct{}), make(chan struct{})
	var releaseOnce sync.Once
	unblock := func() { releaseOnce.Do(func() { close(release) }) }
	defer unblock()
	var got []models.AuditEvent
	a := NewAuditService(auditWriterFunc(func(ctx context.Context, event models.AuditEvent) error {
		if len(got) == 0 {
			close(entered)
			select {
			case <-release:
			case <-ctx.Done():
				return ctx.Err()
			}
		}
		got = append(got, event)
		return nil
	}))
	want := []models.AuditEvent{
		{Action: "CREATE", UserID: 1},
		{Action: "UPDATE", UserID: 1},
		{Action: "DELETE", UserID: 1},
	}
	published := make(chan struct{})
	go func() {
		a.Publish(want[0])
		close(published)
	}()
	select {
	case <-published:
	case <-time.After(3 * time.Second):
		t.Fatal("Publish blocked on the S3 writer")
	}
	select {
	case <-entered:
	case <-time.After(3 * time.Second):
		t.Fatal("audit worker did not start")
	}
	for _, event := range want[1:] {
		a.Publish(event)
	}
	closed := make(chan struct{})
	go func() { a.Close(); close(closed) }()
	select {
	case <-closed:
		t.Fatal("Close returned before the pending write completed")
	default:
	}
	unblock()
	select {
	case <-closed:
	case <-time.After(3 * time.Second):
		t.Fatal("Close did not drain pending events")
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("written events = %+v; want %+v", got, want)
	}
}

func TestAuditServiceContinuesAfterWriteError(t *testing.T) {
	var got []models.AuditEvent
	var contexts []context.Context
	a := NewAuditService(auditWriterFunc(func(ctx context.Context, event models.AuditEvent) error {
		deadline, ok := ctx.Deadline()
		if !ok || time.Until(deadline) <= 0 || time.Until(deadline) > 5*time.Second {
			t.Errorf("write context must have a deadline within 5 seconds: %v", deadline)
		}
		contexts = append(contexts, ctx)
		got = append(got, event)
		if event.UserID == 1 {
			return errors.New("S3 unavailable")
		}
		return nil
	}))
	// Exceed queue capacity to exercise producer/consumer coordination.
	const count = 300
	for id := 1; id <= count; id++ {
		a.Publish(models.AuditEvent{Action: "CREATE", UserID: id})
	}
	a.Close()
	if len(got) != count {
		t.Fatalf("writes = %d; want %d even after a write error", len(got), count)
	}
	for i, event := range got {
		if event.UserID != i+1 {
			t.Errorf("event %d has user ID %d", i, event.UserID)
		}
		if !errors.Is(contexts[i].Err(), context.Canceled) {
			t.Errorf("write context %d was not canceled: %v", i, contexts[i].Err())
		}
	}
}

func TestAuditServiceConcurrentPublish(t *testing.T) {
	seen := make(map[int]bool)
	a := NewAuditService(auditWriterFunc(func(_ context.Context, event models.AuditEvent) error {
		if seen[event.UserID] {
			t.Errorf("duplicate audit event for user %d", event.UserID)
		}
		seen[event.UserID] = true
		return nil
	}))
	var wg sync.WaitGroup
	for id := 1; id <= 32; id++ {
		wg.Go(func() { a.Publish(models.AuditEvent{Action: "CREATE", UserID: id}) })
	}
	wg.Wait()
	a.Close()
	if len(seen) != 32 {
		t.Fatalf("written events = %d; want 32", len(seen))
	}
}
