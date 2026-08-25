package models

import "time"

type Event struct {
	ID              string
	Title           string
	Description     *string
	Quota           int
	RegisteredCount int
	EventDate       time.Time
	Status          string
	CreatedAt       time.Time
}
