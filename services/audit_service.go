package services

import (
	"context"
	"log"
	"sync"
	"time"

	"go-microservice/models"
)

type AuditWriter interface {
	WriteAudit(context.Context, models.AuditEvent) error
}

type AuditService struct {
	writer AuditWriter
	events chan models.AuditEvent
	wg     sync.WaitGroup
}

func NewAuditService(writer AuditWriter) *AuditService {
	a := &AuditService{
		writer: writer,
		events: make(chan models.AuditEvent, 256),
	}

	a.wg.Add(1)

	go a.run()

	return a
}

func (a *AuditService) Publish(event models.AuditEvent) {
	a.events <- event
}

func (a *AuditService) run() {
	defer a.wg.Done()

	for event := range a.events {

		ctx, cancel := context.WithTimeout(
			context.Background(),
			5*time.Second,
		)

		err := a.writer.WriteAudit(ctx, event)

		cancel()

		if err != nil {
			log.Printf(
				"audit write failed action=%s user_id=%d error=%v",
				event.Action,
				event.UserID,
				err,
			)
		} else {
			log.Printf(
				"audit stored action=%s user_id=%d",
				event.Action,
				event.UserID,
			)
		}

		log.Printf(
			"notification action=%s user_id=%d",
			event.Action,
			event.UserID,
		)
	}
}

func (a *AuditService) Close() {
	close(a.events)
	a.wg.Wait()
}
