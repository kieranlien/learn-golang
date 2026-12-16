package outbox

import (
	"context"

	"github.com/jackc/pgx/v5"
)

func CreateOrder(ctx context.Context, db *pgx.Conn, orderID int64) error {
	return pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, "INSERT INTO orders (id) VALUES ($1)", orderID)
		if err != nil {
			return err
		}

		// INSERT INTO outbox_events (event_id, routing_key, payload)
		// VALUES ($1, 'order.created', jsonb_build_object('order_id', $2::bigint))
		return nil
	})

}
