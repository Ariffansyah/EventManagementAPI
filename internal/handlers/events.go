package handlers

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"

	"github.com/Ariffansyah/EventManagementAPI/internal/models"
)

var eventStatuses = map[string]bool{
	"DRAFT":     true,
	"PUBLISHED": true,
	"CANCELLED": true,
	"COMPLETED": true,
}

type createEventRequest struct {
	Title       string    `json:"title" binding:"required,min=3,max=200"`
	Description string    `json:"description" binding:"max=2000"`
	Quota       int       `json:"quota" binding:"gte=0"`
	EventDate   time.Time `json:"event_date" binding:"required"`
	Status      string    `json:"status"`
}

type updateEventRequest struct {
	Title       string    `json:"title" binding:"required,min=3,max=200"`
	Description string    `json:"description" binding:"max=2000"`
	Quota       int       `json:"quota" binding:"gte=0"`
	EventDate   time.Time `json:"event_date" binding:"required"`
	Status      string    `json:"status" binding:"required"`
}

func (h *Handlers) CreateEvent(c *gin.Context) {
	var body createEventRequest
	if !bindJSON(c, &body) {
		return
	}

	if body.EventDate.Before(time.Now()) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "event_date must be in the future"})
		return
	}

	if body.Status == "" {
		body.Status = "DRAFT"
	}
	if !eventStatuses[body.Status] {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid status"})
		return
	}

	var e models.Event
	err := h.Pool.QueryRow(c.Request.Context(),
		`INSERT INTO events (title, description, quota, event_date, status)
		 VALUES ($1, $2, $3, $4, $5)
		 RETURNING id, title, description, quota, registered_count, event_date, status, created_at`,
		body.Title, body.Description, body.Quota, body.EventDate, body.Status,
	).Scan(&e.ID, &e.Title, &e.Description, &e.Quota, &e.RegisteredCount, &e.EventDate, &e.Status, &e.CreatedAt)
	if err != nil {
		handleDBError(c, err)
		return
	}

	h.EventCache.Clear()
	c.JSON(http.StatusCreated, e)
}

func (h *Handlers) ListEvents(c *gin.Context) {
	status := c.Query("status")
	if status != "" && !eventStatuses[status] {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid status filter"})
		return
	}

	limit, offset, page := paginate(c)
	cacheKey := "list:" + status + ":" + c.Query("page") + ":" + c.Query("limit")
	if cached, ok := h.EventCache.Get(cacheKey); ok {
		c.Data(http.StatusOK, "application/json; charset=utf-8", cached)
		return
	}
	cacheVersion := h.EventCache.Version()

	var rows pgx.Rows
	var err error
	if status != "" {
		rows, err = h.Pool.Query(c.Request.Context(),
			`SELECT id, title, description, quota, registered_count, event_date, status, created_at
			 FROM events WHERE status = $1 ORDER BY event_date LIMIT $2 OFFSET $3`, status, limit, offset)
	} else {
		rows, err = h.Pool.Query(c.Request.Context(),
			`SELECT id, title, description, quota, registered_count, event_date, status, created_at
			 FROM events ORDER BY event_date LIMIT $1 OFFSET $2`, limit, offset)
	}
	if err != nil {
		handleDBError(c, err)
		return
	}
	defer rows.Close()

	events := []models.Event{}
	for rows.Next() {
		var e models.Event
		if err := rows.Scan(&e.ID, &e.Title, &e.Description, &e.Quota, &e.RegisteredCount, &e.EventDate, &e.Status, &e.CreatedAt); err != nil {
			handleDBError(c, err)
			return
		}
		events = append(events, e)
	}
	if err := rows.Err(); err != nil {
		handleDBError(c, err)
		return
	}

	body, err := json.Marshal(gin.H{"data": events, "page": page, "limit": limit})
	if err != nil {
		handleDBError(c, err)
		return
	}
	h.EventCache.Set(cacheKey, body, cacheVersion)
	c.Data(http.StatusOK, "application/json; charset=utf-8", body)
}

func (h *Handlers) GetEvent(c *gin.Context) {
	cacheKey := "get:" + c.Param("id")
	if cached, ok := h.EventCache.Get(cacheKey); ok {
		c.Data(http.StatusOK, "application/json; charset=utf-8", cached)
		return
	}
	cacheVersion := h.EventCache.Version()

	var e models.Event
	err := h.Pool.QueryRow(c.Request.Context(),
		`SELECT id, title, description, quota, registered_count, event_date, status, created_at
		 FROM events WHERE id = $1`, c.Param("id"),
	).Scan(&e.ID, &e.Title, &e.Description, &e.Quota, &e.RegisteredCount, &e.EventDate, &e.Status, &e.CreatedAt)
	if err != nil {
		handleDBError(c, err)
		return
	}

	body, err := json.Marshal(e)
	if err != nil {
		handleDBError(c, err)
		return
	}
	h.EventCache.Set(cacheKey, body, cacheVersion)
	c.Data(http.StatusOK, "application/json; charset=utf-8", body)
}

func (h *Handlers) UpdateEvent(c *gin.Context) {
	var body updateEventRequest
	if !bindJSON(c, &body) {
		return
	}

	if !eventStatuses[body.Status] {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid status"})
		return
	}

	var e models.Event
	err := h.Pool.QueryRow(c.Request.Context(),
		`UPDATE events SET title = $1, description = $2, quota = $3, event_date = $4, status = $5
		 WHERE id = $6
		 RETURNING id, title, description, quota, registered_count, event_date, status, created_at`,
		body.Title, body.Description, body.Quota, body.EventDate, body.Status, c.Param("id"),
	).Scan(&e.ID, &e.Title, &e.Description, &e.Quota, &e.RegisteredCount, &e.EventDate, &e.Status, &e.CreatedAt)
	if err != nil {
		handleDBError(c, err)
		return
	}

	h.EventCache.Clear()
	c.JSON(http.StatusOK, e)
}

func (h *Handlers) DeleteEvent(c *gin.Context) {
	tag, err := h.Pool.Exec(c.Request.Context(), `DELETE FROM events WHERE id = $1`, c.Param("id"))
	if err != nil {
		handleDBError(c, err)
		return
	}
	if tag.RowsAffected() == 0 {
		c.JSON(http.StatusNotFound, gin.H{"error": "resource not found"})
		return
	}

	h.EventCache.Clear()
	c.Status(http.StatusNoContent)
}

func (h *Handlers) ListEventTickets(c *gin.Context) {
	limit, offset, page := paginate(c)
	rows, err := h.Pool.Query(c.Request.Context(),
		`SELECT id, event_id, user_id, ticket_code, status, qr_token, checked_in_at, created_at
		 FROM tickets WHERE event_id = $1 ORDER BY created_at DESC LIMIT $2 OFFSET $3`, c.Param("id"), limit, offset)
	if err != nil {
		handleDBError(c, err)
		return
	}
	defer rows.Close()

	tickets, err := scanTickets(rows)
	if err != nil {
		handleDBError(c, err)
		return
	}

	paginatedResponse(c, tickets, limit, page)
}
