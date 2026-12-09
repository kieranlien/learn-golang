package main

import (
	"context"
	"errors"
	"fmt"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
	"log"
	"sync"
	"sync/atomic"
	"time"
)

func main() {
	pgDSN := "postgres://dev:devpass@localhost:5432/postgres?sslmode=disable"

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	pool, err := pgxpool.New(ctx, pgDSN)
	if err != nil {
		log.Fatalf("PostgreSQL 连接失败: %v", err)
	}
	defer pool.Close()

	rdb := redis.NewClient(&redis.Options{Addr: "localhost:6379"})
	defer rdb.Close()

	svc := NewFlashSaleService(pool, rdb)

	// =========================================================
	// 测试 1：防缓存击穿（100 并发同时查刚过期的热点商品 id=1）
	// =========================================================
	// 先清掉缓存，模拟热点 Key 刚好过期
	rdb.Del(ctx, productCacheKey(1))
	svc.DBReadCount.Store(0) // 计数器归零

	const workers = 100
	var (
		wg      sync.WaitGroup
		okCount atomic.Int64
		start   = make(chan struct{}) // 发令枪：保证 100 个协程同一毫秒齐发
	)

	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start

			p, err := svc.GetProduct(ctx, 1)
			if err == nil && p != nil {
				okCount.Add(1)
			}
		}()
	}

	close(start) // 开枪！
	wg.Wait()

	fmt.Printf("[测试1 - 防击穿] 并发请求=%d | 成功拿到商品=%d | 真实打到 PG 次数=%d\n",
		workers, okCount.Load(), svc.DBReadCount.Load())

	// =========================================================
	// 测试 2：防缓存穿透（连续 10 次查根本不存在的商品 id=999999）
	// =========================================================
	rdb.Del(ctx, productCacheKey(999999))
	svc.DBReadCount.Store(0) // 计数器归零

	notFoundCount := 0
	for i := 0; i < 10; i++ {
		_, err := svc.GetProduct(ctx, 999999)
		if errors.Is(err, ErrProductNotFound) {
			notFoundCount++
		}
	}

	fmt.Printf("[测试2 - 防穿透] 连续查询不存在商品=10次 | 返回不存在=%d次 | 真实打到 PG 次数=%d\n",
		notFoundCount, svc.DBReadCount.Load())

}
