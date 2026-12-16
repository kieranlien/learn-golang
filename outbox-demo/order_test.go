package outbox

import (
	_ "embed"
	"os"
	"testing"
)

//go:embed schema.sql
var schema string

func TestCreateOrder(t *testing.T) {
	dsn := os.Getenv("OUTBOX_TEST_DSN")
	if dsn == "" {
		t.Skip("请运行 ./check.sh，使用一次性 PostgreSQL 数据库")
	}
}
