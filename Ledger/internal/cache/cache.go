package cache

import (
	"context"
	"encoding/json"
	"log"
	"os"
	"strconv"
	"sync/atomic"
	"time"

	"github.com/redis/go-redis/v9"
)

var client atomic.Pointer[redis.Client]

func Open() {
	addr := os.Getenv("REDIS_ADDR")
	if addr == "" {
		addr = "localhost:6379"
	}
	var db int
	if value := os.Getenv("REDIS_DB"); value != "" {
		n, err := strconv.Atoi(value)
		if err != nil || n < 0 {
			Close()
			log.Print("Ledger: некорректный REDIS_DB, кеш отключён")
			return
		}
		db = n
	}

	c := redis.NewClient(&redis.Options{
		Addr:                  addr,
		DB:                    db,
		Password:              os.Getenv("REDIS_PASSWORD"),
		DialTimeout:           500 * time.Millisecond,
		ReadTimeout:           500 * time.Millisecond,
		WriteTimeout:          500 * time.Millisecond,
		ContextTimeoutEnabled: true,
		DialerRetries:         1,
		MaxRetries:            -1,
	})
	if previous := client.Swap(c); previous != nil {
		previous.Close()
	}
	if err := c.Ping(context.Background()).Err(); err != nil {
		log.Printf("Ledger: Redis недоступен, используем PostgreSQL: %v", err)
		return
	}
	log.Printf("Ledger: подключение к Redis установлено (%s, DB %d)", addr, db)
}

func Close() {
	if c := client.Swap(nil); c != nil {
		c.Close()
	}
}

func cacheKey(key string) string {
	return os.Getenv("REDIS_KEY_PREFIX") + key
}

// Get считает отсутствие ключа, сбой Redis и повреждённый JSON промахом кеша.
func Get(ctx context.Context, key string, dest any) bool {
	c := client.Load()
	if c == nil {
		return false
	}
	data, err := c.Get(ctx, cacheKey(key)).Bytes()
	return err == nil && json.Unmarshal(data, dest) == nil
}

func Set(ctx context.Context, key string, value any, ttl time.Duration) {
	c := client.Load()
	if c == nil {
		return
	}
	data, err := json.Marshal(value)
	if err != nil {
		return
	}
	if err := c.Set(ctx, cacheKey(key), data, ttl).Err(); err != nil {
		log.Printf("Ledger: не удалось записать кеш Redis: %v", err)
	}
}

func Delete(ctx context.Context, key string) {
	if c := client.Load(); c != nil {
		if err := c.Del(ctx, cacheKey(key)).Err(); err != nil {
			log.Printf("Ledger: не удалось сбросить кеш Redis: %v", err)
		}
	}
}
