package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strconv"

	"github.com/ostoul/ostoul-api/internal/outbox"
	"github.com/ostoul/ostoul-api/internal/platform/config"
	"github.com/ostoul/ostoul-api/internal/platform/db"
)

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	cfg, err := config.Load()
	if err != nil {
		fatal(err)
	}
	ctx := context.Background()
	pool, err := db.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		fatal(err)
	}
	defer pool.Close()
	store := &outbox.DLQStore{Pool: pool}

	switch os.Args[1] {
	case "list":
		status := outbox.DLQStatusPending
		limit := 50
		tenantID := ""
		if len(os.Args) > 2 {
			status = os.Args[2]
		}
		if len(os.Args) > 3 {
			limit, _ = strconv.Atoi(os.Args[3])
		}
		if len(os.Args) > 4 {
			tenantID = os.Args[4]
		}
		rows, err := store.List(ctx, tenantID, status, limit)
		if err != nil {
			fatal(err)
		}
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		_ = enc.Encode(rows)
	case "replay":
		if len(os.Args) < 3 {
			fatal(fmt.Errorf("usage: ostoul-dlq replay <id>"))
		}
		if err := store.Replay(ctx, "", os.Args[2]); err != nil {
			fatal(err)
		}
		fmt.Println("replayed", os.Args[2])
	case "discard":
		if len(os.Args) < 3 {
			fatal(fmt.Errorf("usage: ostoul-dlq discard <id>"))
		}
		if err := store.Discard(ctx, "", os.Args[2]); err != nil {
			fatal(err)
		}
		fmt.Println("discarded", os.Args[2])
	default:
		usage()
		os.Exit(2)
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, `ostoul-dlq — operator tooling for event_dlq

Usage:
  ostoul-dlq list [status] [limit] [tenantId]   status: pending|replayed|discarded|all (default pending)
  ostoul-dlq replay <id>
  ostoul-dlq discard <id>`)
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, "error:", err)
	os.Exit(1)
}
