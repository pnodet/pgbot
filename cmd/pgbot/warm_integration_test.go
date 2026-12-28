package main

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/pgrundev/pgbot/internal/conn"
)

// The hold must keep a session open and active on the server; the pool is lazy,
// so sleeping alone leaves none.
func TestIntegration_holdOpenKeepsASession(t *testing.T) {
	d := os.Getenv("PGBOT_TEST_DSN")
	if d == "" {
		t.Skip("set PGBOT_TEST_DSN to run integration tests")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	target, err := conn.Connect(ctx, d)
	if err != nil {
		t.Fatal(err)
	}
	defer target.Close()
	observer, err := pgx.Connect(ctx, d)
	if err != nil {
		t.Fatal(err)
	}
	defer observer.Close(ctx)

	done := make(chan error, 1)
	go func() { done <- holdOpen(ctx, target, 1500*time.Millisecond, 200*time.Millisecond) }()
	time.Sleep(time.Second)
	var recent int
	if err := observer.QueryRow(ctx, `SELECT count(*) FROM pg_stat_activity
		WHERE application_name = 'pgbot' AND pid <> pg_backend_pid()
		  AND clock_timestamp() - query_start < interval '800 ms'`).Scan(&recent); err != nil {
		t.Fatal(err)
	}
	if recent == 0 {
		t.Error("no recently active pgbot session during the hold")
	}
	if err := <-done; err != nil {
		t.Fatalf("hold: %v", err)
	}
}
