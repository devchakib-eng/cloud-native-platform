package main

import (
	"context"
	"fmt"
	"net"
	"net/url"
	"os"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func newDatabasePool(ctx context.Context) (*pgxpool.Pool, error) {
	host := os.Getenv("POSTGRESQL_HOST")
	port := os.Getenv("POSTGRESQL_PORT")
	user := os.Getenv("POSTGRESQL_USER")
	password := os.Getenv("POSTGRESQL_PASSWORD")
	database := os.Getenv("POSTGRESQL_DATABASE")

	if host == "" || port == "" || user == "" || password == "" || database == "" {
		return nil, fmt.Errorf("missing PostgreSQL environment variables")
	}

	portNumber, err := strconv.ParseUint(port, 10, 16)
	if err != nil || portNumber == 0 {
		return nil, fmt.Errorf("invalid PostgreSQL port: %q", port)
	}

	connectionURL := url.URL{
		Scheme: "postgres",
		User:   url.UserPassword(user, password),
		Host:   net.JoinHostPort(host, port),
		Path:   "/" + database,
	}

	pool, err := pgxpool.New(ctx, connectionURL.String())
	if err != nil {
		return nil, fmt.Errorf("create PostgreSQL connection pool: %w", err)
	}

	// Create a ticker that triggers a new connection attempt every 2 seconds.
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()

	for {
		err := pool.Ping(ctx)

		if err == nil {
			return pool, nil
		}

		select {
		case <-ctx.Done():
			pool.Close()
			return nil, fmt.Errorf(
				"connect to PostgreSQL: %w (last ping error: %v)",
				ctx.Err(),
				err,
			)

		case <-ticker.C:
			// The ticker has fired. The loop will try Ping again.
		}
	}
}
