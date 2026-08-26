package models

import "time"

type Event struct {
	ID              string    `json:"id"`
	Title           string    `json:"title"`
	Description     *string   `json:"description"`
	Quota           int       `json:"quota"`
	RegisteredCount int       `json:"registered_count"`
	EventDate       time.Time `json:"event_date"`
	Status          string    `json:"status"`
	CreatedAt       time.Time `json:"created_at"`
}
