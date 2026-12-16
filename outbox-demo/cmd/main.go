package main

import (
	"context"

	"github.com/jackc/pgx/v5"
)

func main() {
	ctx := context.Background()

	db, err := pgx.Connect(ctx, "postgres://outbox:outbox123@127.0.0.1:55432/outbox_demo?sslmode=disable")

	if err != nil {
		panic(err)
	}

	defer db.Close(context.Background())
}