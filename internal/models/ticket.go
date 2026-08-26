package models

import "time"

type Ticket struct {
	ID          string     `json:"id"`
	EventID     string     `json:"event_id"`
	UserID      string     `json:"user_id"`
	TicketCode  string     `json:"ticket_code"`
	Status      string     `json:"status"`
	QRToken     string     `json:"qr_token"`
	CheckedInAt *time.Time `json:"checked_in_at"`
	CreatedAt   time.Time  `json:"created_at"`
}
