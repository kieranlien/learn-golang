package outbox

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

func RunRelay(ctx context.Context, db *pgx.Conn) {
	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			fmt.Println("开始扫描待发送的消息")
		case <-ctx.Done():
			fmt.Println("Relay Worker 正在退出")
			return
		}
	}

}
