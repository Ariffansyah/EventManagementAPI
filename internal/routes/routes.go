package routes

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Ariffansyah/EventManagementAPI/internal/handlers"
	"github.com/Ariffansyah/EventManagementAPI/internal/middleware"
	"github.com/Ariffansyah/EventManagementAPI/internal/rbac"
)

func NewRouter(pool *pgxpool.Pool) *gin.Engine {
	r := gin.New()
	r.Use(middleware.Recovery())
	r.Use(middleware.RequestID())
	r.Use(middleware.Logger())
	r.Use(middleware.CORS())

	r.GET("/", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"message": "Event Management API is running"})
	})

	r.GET("/health", func(c *gin.Context) {
		if err := pool.Ping(c.Request.Context()); err != nil {
			c.JSON(http.StatusServiceUnavailable, gin.H{"status": "down", "error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{"status": "ok", "database": "connected"})
	})

	r.StaticFile("/docs/openapi.json", "./docs/openapi.json")
	r.StaticFile("/docs", "./docs/swagger.html")

	h := handlers.New(pool)
	auth := middleware.RequireAuth(pool)

	v1 := r.Group("/api/v1")

	authGroup := v1.Group("/auth")
	authGroup.POST("/login", middleware.RateLimit(pool, "login", 5, time.Minute), h.Login)

	users := v1.Group("/users")
	users.POST("", middleware.RateLimit(pool, "register", 5, time.Minute), h.CreateUser)
	users.GET("", auth, middleware.RequirePermission(rbac.PermissionManageUsers), h.ListUsers)
	users.GET("/:id", auth, middleware.RequirePermission(rbac.PermissionManageUsers), h.GetUser)
	users.PUT("/:id", auth, middleware.RequirePermission(rbac.PermissionManageUsers), h.UpdateUser)
	users.DELETE("/:id", auth, middleware.RequirePermission(rbac.PermissionManageUsers), h.DeleteUser)
	users.GET("/:id/tickets", auth, h.ListUserTickets)

	events := v1.Group("/events")
	events.POST("", auth, middleware.RequirePermission(rbac.PermissionManageEvents), h.CreateEvent)
	events.GET("", h.ListEvents)
	events.GET("/:id", h.GetEvent)
	events.PUT("/:id", auth, middleware.RequirePermission(rbac.PermissionManageEvents), h.UpdateEvent)
	events.DELETE("/:id", auth, middleware.RequirePermission(rbac.PermissionManageEvents), h.DeleteEvent)
	events.GET("/:id/tickets", auth, middleware.RequirePermission(rbac.PermissionManageEvents), h.ListEventTickets)

	tickets := v1.Group("/tickets")
	tickets.POST("", auth, h.CreateTicket)
	tickets.GET("", auth, middleware.RequirePermission(rbac.PermissionManageTickets), h.ListTickets)
	tickets.GET("/:id", auth, h.GetTicket)
	tickets.POST("/checkin", auth, middleware.RequirePermission(rbac.PermissionCheckInTickets), h.CheckInTicketByQR)
	tickets.POST("/:id/checkin", auth, middleware.RequirePermission(rbac.PermissionCheckInTickets), h.CheckInTicket)
	tickets.DELETE("/:id", auth, h.CancelTicket)

	return r
}
