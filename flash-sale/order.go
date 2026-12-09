package main

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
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
