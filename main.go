package main

import (
	"context"
	"log"
	"os"

	"github.com/joho/godotenv"

	"github.com/Ariffansyah/EventManagementAPI/internal/database"
	"github.com/Ariffansyah/EventManagementAPI/internal/routes"
)

func main() {
	_ = godotenv.Load()

	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		log.Fatal("DATABASE_URL is not set")
	}

	if os.Getenv("JWT_SECRET") == "" {
		log.Fatal("JWT_SECRET is not set")
	}

	pool, err := database.Connect(context.Background(), dsn)
	if err != nil {
		log.Fatalf("database connection failed: %v", err)
	}
	defer pool.Close()

	r := routes.NewRouter(pool)

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	if err := r.Run(":" + port); err != nil {
		log.Fatalf("server error: %v", err)
	}
}
