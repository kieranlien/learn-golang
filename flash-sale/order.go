package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/redis/go-redis/v9"
)

var (
	ErrSoldOut         = errors.New("商品已售罄")
	ErrDuplicateOrder  = errors.New("每人限购一单，请勿重复下单")
	ErrTooManyRequests = errors.New("操作太频繁，请稍后重试")
)

var unlockScript = redis.NewScript(`
if redis.call("GET", KEYS[1]) == ARGV[1] then
    return redis.call("DEL", KEYS[1])
else
    return 0
end
`)

func newLockToken() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// PlaceOrder 核心抢购下单：Redis 分布式锁 -> PG 原子事务(扣库存+插订单) -> 删除热点缓存
func (s *FlashSaleService) PlaceOrder(ctx context.Context, userID, productID int64) (int64, error) {
	// 第 1 道防线：按 (userID, productID) 加 Redis 分布式锁，挡住同一用户瞬间连点
	lockKey := fmt.Sprintf("lock:flash:u:%d:p:%d", userID, productID)
	token := newLockToken()

	locked, err := s.rdb.SetNX(ctx, lockKey, token, 5*time.Second).Result()
	if err != nil {
		// Redis 锁故障时打告警，依然可放行由 PostgreSQL 唯一约束做终极兜底
		log.Printf("[告警] Redis 加锁异常，降级交由 DB 兜底: %v", err)
	} else if !locked {
		return 0, ErrTooManyRequests
	} else {
		defer func() {
			unlockCtx, cancel := context.WithTimeout(context.Background(), 1*time.Second)
			defer cancel()
			_, _ = unlockScript.Run(unlockCtx, s.rdb, []string{lockKey}, token).Int()
		}()
	}

	// 第 2 道防线：PostgreSQL 原子事务（原子扣库存 + 唯一约束插订单，全成功或全回滚）
	txCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()

	var orderID int64
	err = pgx.BeginFunc(txCtx, s.pool, func(tx pgx.Tx) error {
		// 2A. 原子条件扣库存，并用 RETURNING 顺手拿到下单时刻的单价快照
		var priceCents int64
		qErr := tx.QueryRow(txCtx, `
			UPDATE flash_products
			SET stock = stock - 1, updated_at = now()
			WHERE id = $1 AND stock >= 1
			RETURNING price_cents
		`, productID).Scan(&priceCents)

		if qErr != nil {
			if errors.Is(qErr, pgx.ErrNoRows) {
				return ErrSoldOut
			}
			return qErr
		}

		// 2B. 插入订单记录（触发 uq_flash_orders_user_product 时返回 23505，事务自动回滚刚才扣掉的库存！）
		qErr = tx.QueryRow(txCtx, `
			INSERT INTO flash_orders (user_id, product_id, price_cents, status)
			VALUES ($1, $2, $3, 'created')
			RETURNING id
		`, userID, productID, priceCents).Scan(&orderID)

		if qErr != nil {
			var pgErr *pgconn.PgError
			if errors.As(qErr, &pgErr) && pgErr.Code == "23505" {
				return ErrDuplicateOrder
			}
			return qErr
		}

		return nil
	})
	if err != nil {
		return 0, err
	}

	// 第 3 道防线：Cache-Aside 标准写路径 -> 事务提交成功后，删除 Redis 商品缓存（带短重试）
	cacheKey := productCacheKey(productID)
	for attempt := 1; attempt <= 3; attempt++ {
		if delErr := s.rdb.Del(ctx, cacheKey).Err(); delErr == nil {
			break
		}
		time.Sleep(time.Duration(attempt*30) * time.Millisecond)
	}

	return orderID, nil
}
