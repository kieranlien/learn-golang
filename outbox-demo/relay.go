package outbox

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func RunRelay(ctx context.Context, db *pgx.Conn) {
	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			fmt.Println("开始扫描待发送的消息")
			rows, err := db.Query(ctx, `SELECT id, event_id, routing_key FROM outbox_events WHERE status = 'PENDING' ORDER BY id ASC LIMIT 100;`)
			if err != nil {
				fmt.Println("查询待发送消息时出错:", err)
				continue
			}

			for rows.Next() {
				var (
					id         int64
					eventID    uuid.UUID
					routingKey string
				)

				err = rows.Scan(&id, &eventID, &routingKey)

				if err != nil {
					fmt.Println("扫描消息行时出错:", err)
					break
				}

				fmt.Printf("ID: %d, EventID: %s, RoutingKey: %s\n",
					id, eventID, routingKey)
			}
		case <-ctx.Done():
			fmt.Println("Relay Worker 正在退出")
			return
		}
	}

}
