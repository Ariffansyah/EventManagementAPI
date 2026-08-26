package handlers

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/Ariffansyah/EventManagementAPI/internal/models"
	"github.com/Ariffansyah/EventManagementAPI/internal/password"
	"github.com/Ariffansyah/EventManagementAPI/internal/rbac"
)

type registerUserRequest struct {
	Name     string `json:"name" binding:"required,min=2,max=100"`
	Email    string `json:"email" binding:"required,email"`
	Password string `json:"password" binding:"required,min=8,max=128"`
}

type updateUserRequest struct {
	Name  string `json:"name" binding:"required,min=2,max=100"`
	Email string `json:"email" binding:"required,email"`
	Role  string `json:"role" binding:"required,oneof=ADMIN PANITIA USER"`
}

func (h *Handlers) CreateUser(c *gin.Context) {
	var body registerUserRequest
	if !bindJSON(c, &body) {
		return
	}
	body.Email = strings.ToLower(strings.TrimSpace(body.Email))

	hash, err := password.Hash(body.Password)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal server error"})
		return
	}

	var u models.User
	err = h.Pool.QueryRow(c.Request.Context(),
		`INSERT INTO users (name, email, password_hash, role) VALUES ($1, $2, $3, 'USER')
		 RETURNING id, name, email, role, created_at`,
		body.Name, body.Email, hash,
	).Scan(&u.ID, &u.Name, &u.Email, &u.Role, &u.CreatedAt)
	if err != nil {
		handleDBError(c, err)
		return
	}

	c.JSON(http.StatusCreated, u)
}

func (h *Handlers) ListUsers(c *gin.Context) {
	limit, offset, page := paginate(c)
	rows, err := h.Pool.Query(c.Request.Context(),
		`SELECT id, name, email, role, created_at FROM users ORDER BY created_at DESC LIMIT $1 OFFSET $2`, limit, offset)
	if err != nil {
		handleDBError(c, err)
		return
	}
	defer rows.Close()

	users := []models.User{}
	for rows.Next() {
		var u models.User
		if err := rows.Scan(&u.ID, &u.Name, &u.Email, &u.Role, &u.CreatedAt); err != nil {
			handleDBError(c, err)
			return
		}
		users = append(users, u)
	}
	if err := rows.Err(); err != nil {
		handleDBError(c, err)
		return
	}

	paginatedResponse(c, users, limit, page)
}

func (h *Handlers) GetUser(c *gin.Context) {
	var u models.User
	err := h.Pool.QueryRow(c.Request.Context(),
		`SELECT id, name, email, role, created_at FROM users WHERE id = $1`, c.Param("id"),
	).Scan(&u.ID, &u.Name, &u.Email, &u.Role, &u.CreatedAt)
	if err != nil {
		handleDBError(c, err)
		return
	}

	c.JSON(http.StatusOK, u)
}

func (h *Handlers) UpdateUser(c *gin.Context) {
	var body updateUserRequest
	if !bindJSON(c, &body) {
		return
	}
	body.Email = strings.ToLower(strings.TrimSpace(body.Email))

	var u models.User
	err := h.Pool.QueryRow(c.Request.Context(),
		`UPDATE users SET name = $1, email = $2, role = $3 WHERE id = $4
		 RETURNING id, name, email, role, created_at`,
		body.Name, body.Email, body.Role, c.Param("id"),
	).Scan(&u.ID, &u.Name, &u.Email, &u.Role, &u.CreatedAt)
	if err != nil {
		handleDBError(c, err)
		return
	}

	c.JSON(http.StatusOK, u)
}

func (h *Handlers) DeleteUser(c *gin.Context) {
	tag, err := h.Pool.Exec(c.Request.Context(), `DELETE FROM users WHERE id = $1`, c.Param("id"))
	if err != nil {
		handleDBError(c, err)
		return
	}
	if tag.RowsAffected() == 0 {
		c.JSON(http.StatusNotFound, gin.H{"error": "resource not found"})
		return
	}

	c.Status(http.StatusNoContent)
}

func (h *Handlers) ListUserTickets(c *gin.Context) {
	id := c.Param("id")
	if id != currentUserID(c) && !rbac.HasPermission(currentRole(c), rbac.PermissionManageTickets) {
		c.JSON(http.StatusForbidden, gin.H{"error": "insufficient permissions"})
		return
	}

	limit, offset, page := paginate(c)
	rows, err := h.Pool.Query(c.Request.Context(),
		`SELECT id, event_id, user_id, ticket_code, status, qr_token, checked_in_at, created_at
		 FROM tickets WHERE user_id = $1 ORDER BY created_at DESC LIMIT $2 OFFSET $3`, id, limit, offset)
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
