package outbox

import (
	_ "embed"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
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
}
