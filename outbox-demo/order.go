package outbox

import (
	"context"

	"github.com/google/uuid"

	"github.com/jackc/pgx/v5"
)

// CreateOrder 在同一个事务里保存订单和待发送的事件。
func CreateOrder(ctx context.Context, db *pgx.Conn, orderID int64, eventID uuid.UUID) error {
	return pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, "INSERT INTO orders (id) VALUES ($1)", orderID)
		if err != nil {
			return err
		}

		// TODO 用 tx.Exec 执行下面的 SQL，传入 eventID 和 orderID，返回执行错误。
		_, err = tx.Exec(ctx, `INSERT INTO outbox_events (event_id, routing_key, payload) VALUES ($1, 'order.created', jsonb_build_object('order_id', $2::bigint))`, eventID, orderID)
		// INSERT INTO outbox_events (event_id, routing_key, payload)
		// VALUES ($1, 'order.created', jsonb_build_object('order_id', $2::bigint))
		return err
	})

}
