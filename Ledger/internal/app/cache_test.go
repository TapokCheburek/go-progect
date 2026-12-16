package app

import (
	"context"
	"expvar"
	"os"
	"runtime"
	"strings"
	"testing"
	"time"

	"Ledger/internal/cache"
	"Ledger/internal/domain"
	"Ledger/internal/identity"

	"github.com/google/uuid"
	"github.com/pressly/goose/v3"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/postgres"
	tcredis "github.com/testcontainers/testcontainers-go/modules/redis"
)

func TestCache(t *testing.T) {
	app, client, container := startCacheApp(t)
	day := time.Date(2026, 12, 16, 0, 0, 0, 0, time.UTC)
	expense := domain.Transaction{Category: "Еда", Amount: 40, Date: day.Format(time.DateOnly)}
	reportKey := "report:summary:v1:" + expense.Date + ":" + expense.Date

	seedUser := func(t *testing.T, amount float64) context.Context {
		t.Helper()
		ctx := identity.WithUserID(t.Context(), uuid.NewString())
		if err := app.SetBudget(ctx, domain.Budget{Category: "Еда", Limit: 1000}); err != nil {
			t.Fatal(err)
		}
		tx := expense
		tx.Amount = amount
		if _, err := app.AddTransaction(ctx, tx); err != nil {
			t.Fatal(err)
		}
		return ctx
	}

	checkReport := func(t *testing.T, ctx context.Context, want float64, result cache.ReadResult) {
		t.Helper()
		before := reportReads(result)
		ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
		defer cancel()
		start := time.Now()
		got, err := app.GetReportSummary(ctx, day, day)
		if err != nil {
			t.Fatal(err)
		}
		if result == cache.RedisError {
			elapsed := time.Since(start)
			t.Logf("Отчёт из PostgreSQL получен за %s", elapsed)
			assert.Less(t, elapsed, 2*time.Second)
		}
		assert.Equal(t, map[string]float64{"Еда": want}, got)
		assert.Equal(t, before+1, reportReads(result), "ожидалось чтение кеша %s", result)
	}

	t.Run("miss", func(t *testing.T) {
		ctx := seedUser(t, 40)
		checkReport(t, ctx, 40, cache.Miss)
		var saved map[string]float64
		result, err := app.cache.Get(ctx, reportKey, &saved)
		if err != nil {
			t.Fatal(err)
		}
		assert.Equal(t, cache.Hit, result)
		assert.Equal(t, map[string]float64{"Еда": 40}, saved)
	})

	t.Run("hit", func(t *testing.T) {
		ctx := seedUser(t, 40)
		// Отличаем ответ из кеша от повторного расчёта по базе.
		app.cache.Set(ctx, reportKey, map[string]float64{"Еда": 75}, 30*time.Second)
		checkReport(t, ctx, 75, cache.Hit)
	})

	t.Run("ttl", func(t *testing.T) {
		ctx := seedUser(t, 40)
		checkReport(t, ctx, 40, cache.Miss)
		key := "user:" + identity.UserID(ctx) + ":" + reportKey
		ttl, err := client.PTTL(ctx, key).Result()
		if err != nil {
			t.Fatal(err)
		}
		assert.Greater(t, ttl, 25*time.Second)
		assert.LessOrEqual(t, ttl, 30*time.Second)

		// Сокращаем TTL только у этого ключа, чтобы не ждать полминуты.
		if err := client.PExpire(ctx, key, 150*time.Millisecond).Err(); err != nil {
			t.Fatal(err)
		}
		assert.Eventually(t, func() bool {
			n, err := client.Exists(ctx, key).Result()
			return err == nil && n == 0
		}, 2*time.Second, 25*time.Millisecond)
		checkReport(t, ctx, 40, cache.Miss)
		checkReport(t, ctx, 40, cache.Hit)
	})

	t.Run("user_isolation", func(t *testing.T) {
		first := seedUser(t, 40)
		second := seedUser(t, 80)
		checkReport(t, first, 40, cache.Miss)
		checkReport(t, second, 80, cache.Miss)
		checkReport(t, first, 40, cache.Hit)
		checkReport(t, second, 80, cache.Hit)
		if _, err := app.AddTransaction(first, expense); err != nil {
			t.Fatal(err)
		}
		checkReport(t, second, 80, cache.Hit)
	})

	t.Run("invalidation", func(t *testing.T) {
		ctx := seedUser(t, 40)
		checkReport(t, ctx, 40, cache.Miss)
		checkReport(t, ctx, 40, cache.Hit)

		// Запись на другом экземпляре Ledger должна сразу обновить отчёт.
		other, err := Open(ctx)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(other.Reset)
		if _, err := other.AddTransaction(ctx, expense); err != nil {
			t.Fatal(err)
		}
		checkReport(t, ctx, 80, cache.Miss)
		checkReport(t, ctx, 80, cache.Hit)
	})

	t.Run("budgets_late_set", func(t *testing.T) {
		ctx := seedUser(t, 40)
		other, err := Open(ctx)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(other.Reset)

		old, err := app.ListBudgets(ctx)
		if err != nil {
			t.Fatal(err)
		}
		assert.Equal(t, []domain.Budget{{Category: "Еда", Limit: 1000}}, old)
		updated := domain.Budget{Category: "Еда", Limit: 1200}
		if err := other.SetBudget(ctx, updated); err != nil {
			t.Fatal(err)
		}
		// Старый запрос заканчивает запись в Redis уже после обновления в PostgreSQL.
		app.cache.Set(ctx, "budgets:all:v1", old, 15*time.Second)
		got, err := app.ListBudgets(ctx)
		if err != nil {
			t.Fatal(err)
		}
		assert.Equal(t, []domain.Budget{updated}, got)
		var cached []domain.Budget
		result, err := app.cache.Get(ctx, "budgets:all:v2", &cached)
		if err != nil {
			t.Fatal(err)
		}
		assert.Equal(t, cache.Hit, result)
		assert.Equal(t, []domain.Budget{updated}, cached)

		if err := other.LoadBudgets(ctx, strings.NewReader(`[{"category":"Еда","limit":1500}]`)); err != nil {
			t.Fatal(err)
		}
		got, err = app.ListBudgets(ctx)
		if err != nil {
			t.Fatal(err)
		}
		assert.Equal(t, []domain.Budget{{Category: "Еда", Limit: 1500}}, got)
	})

	t.Run("get_error_no_set", func(t *testing.T) {
		ctx := seedUser(t, 40)
		prefix := "user:" + identity.UserID(ctx) + ":"
		// GET для списка Redis вернёт WRONGTYPE. Любой SET заменил бы список строкой.
		if err := client.RPush(ctx, prefix+reportKey, "old").Err(); err != nil {
			t.Fatal(err)
		}
		checkReport(t, ctx, 40, cache.RedisError)
		kind, err := client.Type(ctx, prefix+reportKey).Result()
		if err != nil {
			t.Fatal(err)
		}
		assert.Equal(t, "list", kind)

		key := prefix + "budgets:all:v1"
		if err := client.Set(ctx, key, "{", 15*time.Second).Err(); err != nil {
			t.Fatal(err)
		}
		budgets, err := app.ListBudgets(ctx)
		if err != nil {
			t.Fatal(err)
		}
		assert.Equal(t, []domain.Budget{{Category: "Еда", Limit: 1000}}, budgets)
		raw, err := client.Get(ctx, key).Result()
		if err != nil {
			t.Fatal(err)
		}
		assert.Equal(t, "{", raw)
	})

	t.Run("redis_paused", func(t *testing.T) {
		ctx := seedUser(t, 40)
		checkReport(t, ctx, 40, cache.Miss)
		if err := client.Do(ctx, "CLIENT", "PAUSE", 3000, "ALL").Err(); err != nil {
			t.Fatal(err)
		}
		defer func() {
			if err := client.Do(ctx, "CLIENT", "UNPAUSE").Err(); err != nil {
				t.Error(err)
			}
		}()
		checkReport(t, ctx, 40, cache.RedisError)
	})

	t.Run("redis_unavailable", func(t *testing.T) {
		ctx := seedUser(t, 40)
		checkReport(t, ctx, 40, cache.Miss)
		if err := container.Stop(ctx, nil); err != nil {
			t.Fatal(err)
		}
		checkReport(t, ctx, 40, cache.RedisError)
	})
}

func reportReads(result cache.ReadResult) int64 {
	counter, _ := cacheReads.Get("report." + string(result)).(*expvar.Int)
	if counter == nil {
		return 0
	}
	return counter.Value()
}

func startCacheApp(t *testing.T) (*App, *redis.Client, *tcredis.RedisContainer) {
	t.Helper()
	// В Docker Desktop служебному Linux-контейнеру Ryuk нужен Unix-сокет.
	if runtime.GOOS == "windows" && os.Getenv("TESTCONTAINERS_DOCKER_SOCKET_OVERRIDE") == "" {
		t.Setenv("TESTCONTAINERS_DOCKER_SOCKET_OVERRIDE", "/var/run/docker.sock")
	}
	ctx := t.Context()
	db, err := postgres.Run(ctx, "postgres:16-alpine", postgres.BasicWaitStrategies())
	testcontainers.CleanupContainer(t, db)
	if err != nil {
		t.Fatal(err)
	}
	dsn, err := db.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		t.Fatal(err)
	}
	container, err := tcredis.Run(ctx, "redis:7-alpine")
	testcontainers.CleanupContainer(t, container)
	if err != nil {
		t.Fatal(err)
	}
	addr, err := container.Endpoint(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("DATABASE_URL", dsn)
	t.Setenv("REDIS_ADDR", addr)
	t.Setenv("REDIS_DB", "0")
	t.Setenv("REDIS_PASSWORD", "")
	t.Setenv("REDIS_KEY_PREFIX", "")

	app, err := Open(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(app.Reset)
	migrations, err := goose.NewProvider(goose.DialectPostgres, app.DB, os.DirFS("../../migrations"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := migrations.Up(ctx); err != nil {
		t.Fatal(err)
	}
	client := redis.NewClient(&redis.Options{Addr: addr})
	t.Cleanup(func() { client.Close() })
	return app, client, container
}
