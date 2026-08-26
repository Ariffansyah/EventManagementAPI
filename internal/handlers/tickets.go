package handlers

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"

	"github.com/Ariffansyah/EventManagementAPI/internal/models"
	"github.com/Ariffansyah/EventManagementAPI/internal/rbac"
)

type createTicketRequest struct {
	EventID string `json:"event_id" binding:"required,uuid"`
}

func randomToken(nBytes int) (string, error) {
	b := make([]byte, nBytes)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func scanTickets(rows pgx.Rows) ([]models.Ticket, error) {
	tickets := []models.Ticket{}
	for rows.Next() {
		var t models.Ticket
		if err := rows.Scan(&t.ID, &t.EventID, &t.UserID, &t.TicketCode, &t.Status, &t.QRToken, &t.CheckedInAt, &t.CreatedAt); err != nil {
			return nil, err
		}
		tickets = append(tickets, t)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return tickets, nil
}

func (h *Handlers) CreateTicket(c *gin.Context) {
	var body createTicketRequest
	if !bindJSON(c, &body) {
		return
	}

	ticketCode, err := randomToken(6)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal server error"})
		return
	}
	qrToken, err := randomToken(16)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal server error"})
		return
	}

	ctx := c.Request.Context()
	tx, err := h.Pool.Begin(ctx)
	if err != nil {
		handleDBError(c, err)
		return
	}
	defer tx.Rollback(ctx)

	tag, err := tx.Exec(ctx,
		`UPDATE events SET registered_count = registered_count + 1
		 WHERE id = $1 AND status = 'PUBLISHED' AND registered_count < quota`, body.EventID)
	if err != nil {
		handleDBError(c, err)
		return
	}
	if tag.RowsAffected() == 0 {
		var exists bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM events WHERE id = $1)`, body.EventID).Scan(&exists); err != nil {
			handleDBError(c, err)
			return
		}
		if !exists {
			c.JSON(http.StatusNotFound, gin.H{"error": "event not found"})
			return
		}
		c.JSON(http.StatusConflict, gin.H{"error": "event is not open for registration or is fully booked"})
		return
	}

	var t models.Ticket
	err = tx.QueryRow(ctx,
		`INSERT INTO tickets (event_id, user_id, ticket_code, qr_token)
		 VALUES ($1, $2, $3, $4)
		 RETURNING id, event_id, user_id, ticket_code, status, qr_token, checked_in_at, created_at`,
		body.EventID, currentUserID(c), "TCK-"+ticketCode, qrToken,
	).Scan(&t.ID, &t.EventID, &t.UserID, &t.TicketCode, &t.Status, &t.QRToken, &t.CheckedInAt, &t.CreatedAt)
	if err != nil {
		handleDBError(c, err)
		return
	}

	if err := tx.Commit(ctx); err != nil {
		handleDBError(c, err)
		return
	}

	h.EventCache.Clear()
	c.JSON(http.StatusCreated, t)
}

func (h *Handlers) ListTickets(c *gin.Context) {
	limit, offset, page := paginate(c)
	rows, err := h.Pool.Query(c.Request.Context(),
		`SELECT id, event_id, user_id, ticket_code, status, qr_token, checked_in_at, created_at
		 FROM tickets ORDER BY created_at DESC LIMIT $1 OFFSET $2`, limit, offset)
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

func (h *Handlers) GetTicket(c *gin.Context) {
	var t models.Ticket
	err := h.Pool.QueryRow(c.Request.Context(),
		`SELECT id, event_id, user_id, ticket_code, status, qr_token, checked_in_at, created_at
		 FROM tickets WHERE id = $1`, c.Param("id"),
	).Scan(&t.ID, &t.EventID, &t.UserID, &t.TicketCode, &t.Status, &t.QRToken, &t.CheckedInAt, &t.CreatedAt)
	if err != nil {
		handleDBError(c, err)
		return
	}

	if t.UserID != currentUserID(c) && !rbac.HasPermission(currentRole(c), rbac.PermissionManageTickets) {
		c.JSON(http.StatusForbidden, gin.H{"error": "insufficient permissions"})
		return
	}

	c.JSON(http.StatusOK, t)
}

func (h *Handlers) CheckInTicket(c *gin.Context) {
	var t models.Ticket
	err := h.Pool.QueryRow(c.Request.Context(),
		`UPDATE tickets SET status = 'ATTENDED', checked_in_at = now()
		 WHERE id = $1 AND status = 'CONFIRMED'
		 RETURNING id, event_id, user_id, ticket_code, status, qr_token, checked_in_at, created_at`,
		c.Param("id"),
	).Scan(&t.ID, &t.EventID, &t.UserID, &t.TicketCode, &t.Status, &t.QRToken, &t.CheckedInAt, &t.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		var exists bool
		if err := h.Pool.QueryRow(c.Request.Context(), `SELECT EXISTS (SELECT 1 FROM tickets WHERE id = $1)`, c.Param("id")).Scan(&exists); err != nil {
			handleDBError(c, err)
			return
		}
		if !exists {
			c.JSON(http.StatusNotFound, gin.H{"error": "resource not found"})
			return
		}
		c.JSON(http.StatusConflict, gin.H{"error": "ticket is not eligible for check-in"})
		return
	}
	if err != nil {
		handleDBError(c, err)
		return
	}

	c.JSON(http.StatusOK, t)
}

func (h *Handlers) CancelTicket(c *gin.Context) {
	ctx := c.Request.Context()

	var ownerID string
	if err := h.Pool.QueryRow(ctx, `SELECT user_id FROM tickets WHERE id = $1`, c.Param("id")).Scan(&ownerID); err != nil {
		handleDBError(c, err)
		return
	}
	if ownerID != currentUserID(c) && !rbac.HasPermission(currentRole(c), rbac.PermissionManageTickets) {
		c.JSON(http.StatusForbidden, gin.H{"error": "insufficient permissions"})
		return
	}

	tx, err := h.Pool.Begin(ctx)
	if err != nil {
		handleDBError(c, err)
		return
	}
	defer tx.Rollback(ctx)

	var eventID string
	err = tx.QueryRow(ctx,
		`UPDATE tickets SET status = 'CANCELLED' WHERE id = $1 AND status != 'CANCELLED'
		 RETURNING event_id`, c.Param("id"),
	).Scan(&eventID)
	if errors.Is(err, pgx.ErrNoRows) {
		c.JSON(http.StatusConflict, gin.H{"error": "ticket already cancelled"})
		return
	}
	if err != nil {
		handleDBError(c, err)
		return
	}

	if _, err := tx.Exec(ctx, `UPDATE events SET registered_count = registered_count - 1 WHERE id = $1`, eventID); err != nil {
		handleDBError(c, err)
		return
	}

	if err := tx.Commit(ctx); err != nil {
		handleDBError(c, err)
		return
	}

	h.EventCache.Clear()
	c.Status(http.StatusNoContent)
}
