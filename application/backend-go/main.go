package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// Database définit les opérations PostgreSQL
// dont nos handlers ont besoin.
type Database interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	Ping(ctx context.Context) error
}

type APIInfo struct {
	Name    string `json:"name"`
	Version string `json:"version"`
	Status  string `json:"status"`
}

type GreetingRequest struct {
	Name string `json:"name"`
}

type GreetingResponse struct {
	Message string `json:"message"`
}

type Visitor struct {
	ID        int64     `json:"id"`
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"created_at"`
}

type CreateVisitorRequest struct {
	Name string `json:"name"`
}

func newRouter(pool Database) *http.ServeMux {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintln(w, "Cloud Native Platform API")
	})

	mux.HandleFunc("GET /api/v1/health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")

		response := struct {
			Status string `json:"status"`
		}{
			Status: "ok",
		}

		if err := json.NewEncoder(w).Encode(response); err != nil {
			log.Printf("JSON encoding error: %v", err)
			return
		}
	})

	mux.HandleFunc("GET /api/v1/ready", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()

		if err := pool.Ping(ctx); err != nil {
			log.Printf("Readiness check failed: %v", err)
			http.Error(w, "Database unavailable", http.StatusServiceUnavailable)
			return
		}

		w.Header().Set("Content-Type", "application/json; charset=utf-8")

		response := struct {
			Status string `json:"status"`
		}{
			Status: "ready",
		}

		if err := json.NewEncoder(w).Encode(response); err != nil {
			log.Printf("JSON encoding error: %v", err)
			return
		}
	})

	mux.HandleFunc("GET /api/v1/info", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")

		info := APIInfo{
			Name:    "Cloud Native Platform",
			Version: "1.0.0",
			Status:  "running",
		}

		if err := json.NewEncoder(w).Encode(info); err != nil {
			log.Printf("JSON encoding error: %v", err)
			return
		}
	})

	mux.HandleFunc("POST /api/v1/greet", func(w http.ResponseWriter, r *http.Request) {
		var input GreetingRequest

		if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
			http.Error(w, "Invalid JSON", http.StatusBadRequest)
			return
		}

		if strings.TrimSpace(input.Name) == "" {
			http.Error(w, "Name is required", http.StatusBadRequest)
			return
		}

		response := GreetingResponse{
			Message: "Hello " + input.Name + "!",
		}

		w.Header().Set("Content-Type", "application/json; charset=utf-8")

		if err := json.NewEncoder(w).Encode(response); err != nil {
			log.Printf("JSON encoding error: %v", err)
			return
		}
	})

	mux.HandleFunc("POST /api/v1/visitors", func(w http.ResponseWriter, r *http.Request) {
		var input CreateVisitorRequest

		if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
			http.Error(w, "Invalid JSON", http.StatusBadRequest)
			return
		}

		if strings.TrimSpace(input.Name) == "" {
			http.Error(w, "Name is required", http.StatusBadRequest)
			return
		}

		query := `
			INSERT INTO visitors (name)
			VALUES ($1)
			RETURNING id, name, created_at
		`

		var visitor Visitor

		err := pool.QueryRow(
			r.Context(),
			query,
			input.Name,
		).Scan(
			&visitor.ID,
			&visitor.Name,
			&visitor.CreatedAt,
		)

		if err != nil {
			log.Printf("Database insert error: %v", err)
			http.Error(w, "Failed to create visitor", http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusCreated)

		if err := json.NewEncoder(w).Encode(visitor); err != nil {
			log.Printf("JSON encoding error: %v", err)
			return
		}
	})

	mux.HandleFunc("GET /api/v1/visitors", func(w http.ResponseWriter, r *http.Request) {
		query := `
			SELECT id, name, created_at
			FROM visitors
			ORDER BY id
		`

		rows, err := pool.Query(r.Context(), query)

		if err != nil {
			log.Printf("Database query error: %v", err)
			http.Error(w, "Failed to retrieve visitors", http.StatusInternalServerError)
			return
		}

		defer rows.Close()

		visitors := make([]Visitor, 0)

		for rows.Next() {
			var visitor Visitor

			if err := rows.Scan(
				&visitor.ID,
				&visitor.Name,
				&visitor.CreatedAt,
			); err != nil {
				log.Printf("Database row scan error: %v", err)
				http.Error(w, "Failed to retrieve visitors", http.StatusInternalServerError)
				return
			}

			visitors = append(visitors, visitor)
		}

		if err := rows.Err(); err != nil {
			log.Printf("Database rows iteration error: %v", err)
			http.Error(w, "Failed to retrieve visitors", http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "application/json; charset=utf-8")

		if err := json.NewEncoder(w).Encode(visitors); err != nil {
			log.Printf("JSON encoding error: %v", err)
			return
		}
	})

	return mux
}

func run() error {
	ctx, cancel := context.WithTimeout(
		context.Background(),
		60*time.Second,
	)

	pool, err := newDatabasePool(ctx)

	cancel()

	if err != nil {
		return fmt.Errorf("database initialization failed: %w", err)
	}
	defer pool.Close()

	mux := newRouter(pool)

	log.Println("Server listening on :8080")

	if err := http.ListenAndServe(":8080", mux); err != nil {
		return fmt.Errorf("HTTP server failed: %w", err)
	}

	return nil
}

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}
