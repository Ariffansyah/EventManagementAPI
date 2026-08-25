package models

import "time"

type Ticket struct {
	ID          string
	EventID     string
	UserID      string
	TicketCode  string
	Status      string
	QRToken     string
	CheckedInAt *time.Time
	CreatedAt   time.Time
}
