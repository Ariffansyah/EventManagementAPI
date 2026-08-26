package handlers

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Ariffansyah/EventManagementAPI/internal/rbac"
)

type Handlers struct {
	Pool *pgxpool.Pool
}

func New(pool *pgxpool.Pool) *Handlers {
	return &Handlers{Pool: pool}
}

func bindJSON(c *gin.Context, obj any) bool {
	if err := c.ShouldBindJSON(obj); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return false
	}
	return true
}

func handleDBError(c *gin.Context, err error) {
	if errors.Is(err, pgx.ErrNoRows) {
		c.JSON(http.StatusNotFound, gin.H{"error": "resource not found"})
		return
	}

	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch pgErr.Code {
		case "23505":
			c.JSON(http.StatusConflict, gin.H{"error": "resource already exists"})
			return
		case "23503":
			c.JSON(http.StatusBadRequest, gin.H{"error": "referenced resource does not exist"})
			return
		case "23514":
			c.JSON(http.StatusBadRequest, gin.H{"error": "value violates a constraint: " + pgErr.ConstraintName})
			return
		case "22P02":
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid identifier format"})
			return
		}
	}

	c.JSON(http.StatusInternalServerError, gin.H{"error": "internal server error"})
}

func currentUserID(c *gin.Context) string {
	v, _ := c.Get("user_id")
	id, _ := v.(string)
	return id
}

func currentRole(c *gin.Context) rbac.Role {
	v, _ := c.Get("role")
	role, _ := v.(rbac.Role)
	return role
}
