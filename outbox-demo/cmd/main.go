package main

import (
	"context"
	"outbox-demo"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/jackc/pgx/v5"
)

func main() {
	ctx, cancel := context.WithCancel(context.Background())

	dsn := "postgres://outbox:outbox123@127.0.0.1:55432/outbox_demo?sslmode=disable"

	db, err := pgx.Connect(ctx, dsn)

	if err != nil {
		panic(err)
	}

	defer db.Close(context.Background())

	eventID := uuid.New()

	err = outbox.CreateOrder(ctx, db, 1001, eventID)

	if err != nil {
		panic(err)
	}

	var wg sync.WaitGroup
	wg.Add(1)

	go func() {
		defer wg.Done()
		outbox.RunRelay(ctx, db)
	}()

	time.Sleep(5 * time.Second)
	cancel()

	wg.Wait()
}