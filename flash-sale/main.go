package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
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

	// =========================================================
	// 测试 3：200 并发抢购压测（50 个用户，每人连点 4 次）
	// =========================================================
	runFlashSaleBenchmark(ctx, pool, rdb, svc)
}

func runFlashSaleBenchmark(ctx context.Context, pool *pgxpool.Pool, rdb *redis.Client, svc *FlashSaleService) {
	// 重置干净环境：商品 id=1 库存 20，清空历史测试订单与缓存
	_, err := pool.Exec(ctx, `
		TRUNCATE TABLE flash_orders RESTART IDENTITY;
		UPDATE flash_products SET stock = 20 WHERE id = 1;
	`)
	if err != nil {
		log.Fatalf("重置测试数据失败: %v", err)
	}
	rdb.Del(ctx, productCacheKey(1))

	// 先预热一次商品缓存，模拟秒杀开始前大家都在刷商品详情页
	_, _ = svc.GetProduct(ctx, 1)

	const (
		totalRequests = 200 // 50 个用户 × 每人连点 4 次
		uniqueUsers   = 50
		productID     = int64(1)
	)

	var (
		wg          sync.WaitGroup
		successCnt  atomic.Int64
		soldOutCnt  atomic.Int64
		dupCnt      atomic.Int64
		busyCnt     atomic.Int64
		otherErrCnt atomic.Int64
		start       = make(chan struct{})
	)

	for i := 0; i < totalRequests; i++ {
		userID := int64(i%uniqueUsers + 1) // 故意制造每个用户 4 次并发重复抢购
		wg.Add(1)
		go func(uid int64) {
			defer wg.Done()
			<-start

			_, err := svc.PlaceOrder(ctx, uid, productID)
			switch {
			case err == nil:
				successCnt.Add(1)
			case errors.Is(err, ErrSoldOut):
				soldOutCnt.Add(1)
			case errors.Is(err, ErrDuplicateOrder):
				dupCnt.Add(1)
			case errors.Is(err, ErrTooManyRequests):
				busyCnt.Add(1)
			default:
				otherErrCnt.Add(1)
				log.Printf("[意外错误] uid=%d: %v", uid, err)
			}
		}(userID)
	}

	begin := time.Now()
	close(start) // 200 个请求同一毫秒齐发！
	wg.Wait()
	cost := time.Since(begin).Round(time.Millisecond)

	// 核对数据库与缓存最终状态
	var dbStock, totalOrders, distinctUsers int
	_ = pool.QueryRow(ctx, "SELECT stock FROM flash_products WHERE id = 1").Scan(&dbStock)
	_ = pool.QueryRow(ctx, "SELECT COUNT(*), COUNT(DISTINCT user_id) FROM flash_orders WHERE product_id = 1").Scan(&totalOrders, &distinctUsers)
	cachedProduct, _ := svc.GetProduct(ctx, 1)

	fmt.Printf("\n================ 200 并发抢购压测验收报告（耗时 %v）================\n", cost)
	fmt.Printf("请求分布 -> 抢购成功: %d | 售罄拦截: %d | 锁拦截连点: %d | 唯一键拦截重复单: %d | 异常: %d\n",
		successCnt.Load(), soldOutCnt.Load(), busyCnt.Load(), dupCnt.Load(), otherErrCnt.Load())
	fmt.Printf("终极核对 -> DB剩余库存: %d (应=0) | DB总订单数: %d (应=20) | 去重用户数: %d (应=20)\n",
		dbStock, totalOrders, distinctUsers)
	fmt.Printf("缓存核对 -> 重新 GetProduct 拿到库存: %d (应=0) | PG 连接池使用中: %d (应=0)\n",
		cachedProduct.Stock, pool.Stat().AcquiredConns())
}
