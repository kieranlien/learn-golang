package main

import (
	"errors"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
	"golang.org/x/sync/singleflight"
	"sync/atomic"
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
