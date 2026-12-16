package cache

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log"
	"os"
	"strconv"
	"time"

	"Ledger/internal/identity"

	"github.com/redis/go-redis/v9"
)

type Client struct {
	redis  *redis.Client
	prefix string
}

func Open(ctx context.Context) *Client {
	addr := os.Getenv("REDIS_ADDR")
	if addr == "" {
		addr = "localhost:6379"
	}
	var db int
	if value := os.Getenv("REDIS_DB"); value != "" {
		n, err := strconv.Atoi(value)
		if err != nil || n < 0 {
			log.Print("Ledger: некорректный REDIS_DB, кеш отключён")
			return nil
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
	if err := c.Ping(ctx).Err(); err != nil {
		log.Printf("Ledger: Redis недоступен, используем PostgreSQL: %v", err)
	} else {
		log.Printf("Ledger: подключение к Redis установлено (%s, DB %d)", addr, db)
	}
	return &Client{redis: c, prefix: os.Getenv("REDIS_KEY_PREFIX")}
}

func (c *Client) Close() {
	if c != nil {
		c.redis.Close()
	}
}

func (c *Client) userKey(ctx context.Context, key string) string {
	return c.prefix + "user:" + identity.UserID(ctx) + ":" + key
}

type ReadResult string

const (
	Hit         ReadResult = "hit"
	Miss        ReadResult = "miss"
	RedisError  ReadResult = "redis_error"
	DecodeError ReadResult = "decode_error"
	Disabled    ReadResult = "disabled"
	Canceled    ReadResult = "canceled"
)

// Get возвращает Miss только для отсутствующего ключа. dest можно использовать только при Hit.
func (c *Client) Get(ctx context.Context, key string, dest any) (ReadResult, error) {
	if err := ctx.Err(); err != nil {
		return Canceled, err
	}
	if c == nil {
		return Disabled, nil
	}
	data, err := c.redis.Get(ctx, c.userKey(ctx, key)).Bytes()
	if ctx.Err() != nil {
		return Canceled, ctx.Err()
	}
	if errors.Is(err, redis.Nil) {
		return Miss, nil
	}
	if err != nil {
		return RedisError, err
	}
	// Пустые отчёты и списки хранятся как {} и []. JSON null для них недопустим.
	if bytes.Equal(bytes.TrimSpace(data), []byte("null")) {
		return DecodeError, errors.New("ожидался объект или массив, получен null")
	}
	if err := json.Unmarshal(data, dest); err != nil {
		return DecodeError, err
	}
	return Hit, nil
}

func (c *Client) Set(ctx context.Context, key string, value any, ttl time.Duration) {
	if c == nil {
		return
	}
	data, err := json.Marshal(value)
	if err != nil {
		return
	}
	if err := c.redis.Set(ctx, c.userKey(ctx, key), data, ttl).Err(); err != nil {
		log.Printf("Ledger: не удалось записать кеш Redis: %v", err)
	}
}
