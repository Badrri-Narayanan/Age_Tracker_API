package main

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"os"
	"time"

	"main/auth"
	"main/db"
	"main/server"
	"main/store"

	_ "github.com/lib/pq"
)

func main() {
	port := os.Getenv("PORT")
	if len(port) == 0 {
		port = "8000"
	}

	connStr := os.Getenv("DATABASE_URL")
	if len(connStr) == 0 {
		connStr = "postgres://badrri:secret123@localhost:5432/test_db?sslmode=disable"
	}

	tokenTTL := 24 * time.Hour
	if raw := os.Getenv("JWT_TTL"); raw != "" {
		parsed, err := time.ParseDuration(raw)
		if err != nil {
			log.Fatalf("JWT_TTL %q is not a duration such as 1h or 30m: %v", raw, err)
		}
		tokenTTL = parsed
	}

	tokens, err := auth.NewTokenManager(os.Getenv("JWT_SECRET"), tokenTTL)
	if err != nil {
		log.Fatalf("JWT_SECRET: %v", err)
	}

	conn, err := sql.Open("postgres", connStr)
	if err != nil {
		log.Fatalf("Error connecting to DB: %v", err)
	}

	// A suspended Neon database can take several seconds to wake on the first connection.
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	if err := conn.PingContext(ctx); err != nil {
		log.Fatalf("Cannot reach the database: %v", err)
	}
	if err := db.Migrate(ctx, conn); err != nil {
		log.Fatalf("Database migration failed, not starting: %v", err)
	}

	router := server.NewRouter(store.NewPostgres(conn), tokens, port)
	if err := router.Run(fmt.Sprintf(":%v", port)); err != nil {
		log.Fatalf("Server stopped: %v", err)
	}
}
