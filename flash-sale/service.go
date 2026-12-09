package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math/rand/v2"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
	"golang.org/x/sync/singleflight"
)

const nullCachePlaceholder = "__NULL__"

var ErrProductNotFound = errors.New("商品不存在")

type FlashProduct struct {
	ID         int64  `json:"id"`
	Name       string `json:"name"`
	PriceCents int64  `json:"price_cents"`
	Stock      int    `json:"stock"`
}

type FlashSaleService struct {
	pool    *pgxpool.Pool
	rdb     *redis.Client
	sfGroup singleflight.Group

	// 统计真实打到 PostgreSQL 的读次数（方便压测验收 singleflight 和空值缓存效果）
	DBReadCount atomic.Int64
}

func NewFlashSaleService(pool *pgxpool.Pool, rdb *redis.Client) *FlashSaleService {
	return &FlashSaleService{pool: pool, rdb: rdb}
}

func productCacheKey(productID int64) string {
	return fmt.Sprintf("flash:product:%d", productID)
}

// GetProduct：Cache-Aside + 空值防穿透 + singleflight 防击穿 + 随机 TTL 防雪崩
func (s *FlashSaleService) GetProduct(ctx context.Context, productID int64) (*FlashProduct, error) {
	// 1. 入口参数拦截（最廉价的第一道防穿透防线）
	if productID <= 0 {
		return nil, ErrProductNotFound
	}

	key := productCacheKey(productID)

	// 2. 先查 Redis 缓存
	raw, err := s.rdb.Get(ctx, key).Result()
	if err == nil {
		// 命中“空值占位符” -> 直接拦截，不再穿透打库
		if raw == nullCachePlaceholder {
			return nil, ErrProductNotFound
		}
		var p FlashProduct
		if uErr := json.Unmarshal([]byte(raw), &p); uErr == nil {
			return &p, nil
		}
	} else if !errors.Is(err, redis.Nil) {
		log.Printf("[告警] Redis 读取异常，降级回源 PG: %v", err)
	}

	// 3. 缓存未命中 -> 用 singleflight 合并同进程内对同一 key 的并发回源（防击穿）
	val, err, _ := s.sfGroup.Do(key, func() (any, error) {
		// 资深 Go 细节：脱离第一个调用方的 ctx 取消信号，避免它提前超时拖死其他 99 个搭便车的协程
		dbCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
		defer cancel()

		// 统计真正打到 PostgreSQL 的次数
		s.DBReadCount.Add(1)

		var p FlashProduct
		qErr := s.pool.QueryRow(dbCtx,
			"SELECT id, name, price_cents, stock FROM flash_products WHERE id = $1",
			productID,
		).Scan(&p.ID, &p.Name, &p.PriceCents, &p.Stock)

		if qErr != nil {
			if errors.Is(qErr, pgx.ErrNoRows) {
				// 查无此商品 -> 写入短 TTL 空值占位符，防后续请求穿透打库
				_ = s.rdb.Set(dbCtx, key, nullCachePlaceholder, 30*time.Second).Err()
				return nil, ErrProductNotFound
			}
			return nil, qErr
		}

		// 回填正常缓存：基础 5 分钟 + 随机 0~59 秒抖动（防雪崩）
		if data, mErr := json.Marshal(p); mErr == nil {
			ttl := 5*time.Minute + time.Duration(rand.IntN(60))*time.Second
			if sErr := s.rdb.Set(dbCtx, key, data, ttl).Err(); sErr != nil {
				log.Printf("[告警] 回填 Redis 失败: %v", sErr)
			}
		}

		return &p, nil
	})
	if err != nil {
		return nil, err
	}

	// 返回浅拷贝，防止外部调用方误改同一指针影响其他共享协程
	p := *val.(*FlashProduct)
	return &p, nil
}
