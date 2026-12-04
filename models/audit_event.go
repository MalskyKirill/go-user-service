package models

import "time"

type AuditEvent struct {
	Action    string    `json:"action"`
	UserID    int       `json:"user_id"`
	Timestamp time.Time `json:"timestamp"`
	Status    string    `json:"status"`
}
