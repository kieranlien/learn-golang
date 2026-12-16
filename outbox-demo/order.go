package outbox

import (
	"context"

	"github.com/jackc/pgx/v5"
)

func CreateOrder(ctx context.Context, db *pgx.Conn, orderID int64) error {
	_, err := db.Exec(ctx, "INSERT INTO orders (id) VALUES ($1)", orderID)
	return err
}
