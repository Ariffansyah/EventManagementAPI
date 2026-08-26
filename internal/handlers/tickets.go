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

type checkInRequest struct {
	EventID string `json:"event_id" binding:"required,uuid"`
	QRToken string `json:"qr_token" binding:"required,len=32,hexadecimal"`
}

// CheckInTicketByQR checks in a ticket from a scanned QR token. The token, not
// the ticket ID, is what proves the holder actually has the ticket, and the
// check-in is scoped to the event being scanned for so a token cannot be
// redeemed at the wrong gate.
func (h *Handlers) CheckInTicketByQR(c *gin.Context) {
	var body checkInRequest
	if !bindJSON(c, &body) {
		return
	}

	var t models.Ticket
	err := h.Pool.QueryRow(c.Request.Context(),
		`UPDATE tickets t SET status = 'ATTENDED', checked_in_at = now()
		 FROM events e
		 WHERE t.qr_token = $1 AND t.event_id = $2 AND t.status = 'CONFIRMED'
		   AND e.id = t.event_id AND e.status <> 'CANCELLED'
		 RETURNING t.id, t.event_id, t.user_id, t.ticket_code, t.status, t.qr_token, t.checked_in_at, t.created_at`,
		body.QRToken, body.EventID,
	).Scan(&t.ID, &t.EventID, &t.UserID, &t.TicketCode, &t.Status, &t.QRToken, &t.CheckedInAt, &t.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		h.explainCheckInFailure(c, body.EventID, body.QRToken)
		return
	}
	if err != nil {
		handleDBError(c, err)
		return
	}

	c.JSON(http.StatusOK, t)
}

// explainCheckInFailure turns a check-in that matched no row into a specific
// message for the person holding the scanner. The UPDATE is the authoritative
// guard; this only runs once it has already declined, so a scan that lost a
// race is correctly reported as an existing check-in.
func (h *Handlers) explainCheckInFailure(c *gin.Context, eventID, qrToken string) {
	var t models.Ticket
	var eventStatus string
	err := h.Pool.QueryRow(c.Request.Context(),
		`SELECT t.event_id, t.status, t.checked_in_at, e.status
		 FROM tickets t JOIN events e ON e.id = t.event_id
		 WHERE t.qr_token = $1`, qrToken,
	).Scan(&t.EventID, &t.Status, &t.CheckedInAt, &eventStatus)
	if errors.Is(err, pgx.ErrNoRows) {
		c.JSON(http.StatusNotFound, gin.H{"error": "ticket not found"})
		return
	}
	if err != nil {
		handleDBError(c, err)
		return
	}

	switch {
	case t.EventID != eventID:
		c.JSON(http.StatusConflict, gin.H{"error": "ticket is for a different event"})
	case eventStatus == "CANCELLED":
		c.JSON(http.StatusConflict, gin.H{"error": "event is cancelled"})
	case t.Status == "ATTENDED":
		c.JSON(http.StatusConflict, gin.H{"error": "ticket has already been checked in", "checked_in_at": t.CheckedInAt})
	case t.Status == "CANCELLED":
		c.JSON(http.StatusConflict, gin.H{"error": "ticket has been cancelled"})
	default:
		c.JSON(http.StatusConflict, gin.H{"error": "ticket is not eligible for check-in"})
	}
}

func (h *Handlers) CancelTicket(c *gin.Context) {
	ctx := c.Request.Context()

	var ownerID, status string
	if err := h.Pool.QueryRow(ctx, `SELECT user_id, status FROM tickets WHERE id = $1`, c.Param("id")).Scan(&ownerID, &status); err != nil {
		handleDBError(c, err)
		return
	}
	if ownerID != currentUserID(c) && !rbac.HasPermission(currentRole(c), rbac.PermissionManageTickets) {
		c.JSON(http.StatusForbidden, gin.H{"error": "insufficient permissions"})
		return
	}
	if status != "CONFIRMED" {
		c.JSON(http.StatusConflict, gin.H{"error": "ticket is not eligible for cancellation"})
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
		`UPDATE tickets SET status = 'CANCELLED' WHERE id = $1 AND status = 'CONFIRMED'
		 RETURNING event_id`, c.Param("id"),
	).Scan(&eventID)
	if errors.Is(err, pgx.ErrNoRows) {
		c.JSON(http.StatusConflict, gin.H{"error": "ticket is not eligible for cancellation"})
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
