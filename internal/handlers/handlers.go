package handlers

import (
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Ariffansyah/EventManagementAPI/internal/cache"
	"github.com/Ariffansyah/EventManagementAPI/internal/rbac"
)

const (
	defaultPageLimit = 20
	maxPageLimit     = 100
)

type Handlers struct {
	Pool       *pgxpool.Pool
	EventCache *cache.Cache
}

func New(pool *pgxpool.Pool) *Handlers {
	return &Handlers{
		Pool:       pool,
		EventCache: cache.New(30 * time.Second),
	}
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

func paginate(c *gin.Context) (limit, offset, page int) {
	limit = defaultPageLimit
	if v, err := strconv.Atoi(c.Query("limit")); err == nil && v > 0 {
		limit = v
	}
	if limit > maxPageLimit {
		limit = maxPageLimit
	}

	page = 1
	if v, err := strconv.Atoi(c.Query("page")); err == nil && v > 0 {
		page = v
	}

	offset = (page - 1) * limit
	return limit, offset, page
}

func paginatedResponse(c *gin.Context, data any, limit, page int) {
	c.JSON(http.StatusOK, gin.H{"data": data, "page": page, "limit": limit})
}
