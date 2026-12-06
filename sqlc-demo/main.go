package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"time"

	"github.com/kieranlien/learn-golang/sqlc-demo/internal/db"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func main() {
	dsn := "postgres://postgres:your_password@localhost:5432/postgres?sslmode=disable"

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		log.Fatalf("连接池初始化失败: %v", err)
	}
	defer pool.Close()

	// 确保演示表存在
	_, err = pool.Exec(ctx, `
		CREATE TABLE IF NOT EXISTS orders_demo (
			id BIGSERIAL PRIMARY KEY,
			status TEXT NOT NULL,
			amount INT NOT NULL
		)
	`)
	if err != nil {
		log.Fatalf("建表失败: %v", err)
	}

	// 核心入口：直接把 *pgxpool.Pool 传给 sqlc 生成的 db.New(...)
	queries := db.New(pool)

	// 1. 插入一条订单（:one + RETURNING -> 返回强类型 db.OrdersDemo）
	created, err := queries.CreateOrder(ctx, db.CreateOrderParams{
		Status: "pending",
		Amount: 199,
	})
	if err != nil {
		log.Fatalf("CreateOrder 失败: %v", err)
	}
	fmt.Printf("1. 创建成功: %+v\n", created)

	// 2. 按 ID 查单条（只有 1 个参数时，sqlc 直接展开成函数参数 id）
	got, err := queries.GetOrder(ctx, created.ID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			fmt.Println("订单不存在")
			return
		}
		log.Fatalf("GetOrder 失败: %v", err)
	}
	fmt.Printf("2. 单条查询: %+v\n", got)

	// 3. 更新状态（:exec -> 只返回 error）
	err = queries.UpdateOrderStatus(ctx, db.UpdateOrderStatusParams{
		ID:     created.ID,
		Status: "paid",
	})
	if err != nil {
		log.Fatalf("UpdateOrderStatus 失败: %v", err)
	}
	fmt.Println("3. 状态已更新为 paid")

	// 4. 按状态查多条（:many -> 返回 []db.OrdersDemo 切片）
	list, err := queries.ListOrdersByStatus(ctx, db.ListOrdersByStatusParams{
		Status: "paid",
		Limit:  10,
	})
	if err != nil {
		log.Fatalf("ListOrdersByStatus 失败: %v", err)
	}
	fmt.Printf("4. 查询 paid 订单共 %d 条: %+v\n", len(list), list)
}
