package outbox

import (
	_ "embed"
	"errors"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

//go:embed schema.sql
var schema string

func TestCreateOrder(t *testing.T) {
	dsn := os.Getenv("OUTBOX_TEST_DSN")
	if dsn == "" {
		t.Skip("请运行 ./check.sh，使用一次性 PostgreSQL 数据库")
	}
	ctx := t.Context()
	db, err := pgx.Connect(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close(ctx)
	if _, err := db.Exec(ctx, schema); err != nil {
		t.Fatal(err)
	}

	eventID := uuid.New()
	if err := CreateOrder(ctx, db, 1001, eventID); err != nil {
		t.Fatal(err)
	}
	var orders, events int
	if err := db.QueryRow(ctx, `
		SELECT (SELECT count(*) FROM orders WHERE id = 1001),
		       (SELECT count(*) FROM outbox_events WHERE event_id = $1
		          AND status = 'PENDING' AND routing_key = 'order.created'
		          AND payload = '{"order_id":1001}'::jsonb)`, eventID).Scan(&orders, &events); err != nil {
		t.Fatal(err)
	}
	t.Logf("第一次下单：订单 1001 有 %d 条，匹配的 PENDING 事件有 %d 条", orders, events)
	if orders != 1 || events != 1 {
		t.Error("订单和对应的待发事件应该各有 1 条")
	}

	// 故意让新订单复用同一个事件 ID，触发第二条 INSERT 的唯一约束。
	err = CreateOrder(ctx, db, 1002, eventID)
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "23505" || pgErr.ConstraintName != "outbox_events_event_id_key" {
		t.Errorf("预期 event_id 唯一约束冲突，实际返回 %v", err)
	}
	var exists bool
	if err := db.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM orders WHERE id = 1002)").Scan(&exists); err != nil {
		t.Fatal(err)
	}
	t.Logf("重复使用 event_id 后，订单 1002 还在吗？%t", exists)
	if exists {
		t.Error("第二次下单应整体回滚")
	}
}
