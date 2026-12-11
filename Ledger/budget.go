package ledger

import (
	"context"
	"encoding/json"
	"io"
	"time"

	"Ledger/internal/cache"
)

const budgetsKey = "budgets:all"

const upsertBudget = `
	INSERT INTO budgets (category, limit_amount)
	VALUES ($1, $2)
	ON CONFLICT (category) DO UPDATE SET limit_amount = EXCLUDED.limit_amount`

type Budget struct {
	category string

	limit float64
}

// Поля Budget закрыты, поэтому для кеша и импорта используем один формат JSON.
type budgetJSON struct {
	Category string  `json:"category"`
	Limit    float64 `json:"limit"`
}

func NewBudget(category string, limit float64) Budget {
	return Budget{category, limit}
}

func (b Budget) Category() string {
	return b.category
}

func (b Budget) Limit() float64 {
	return b.limit
}

func (b Budget) Validate() error {
	if b.limit <= 0 {
		return ErrNegativeLimit
	} else if b.category == "" {
		return ErrNullCategory
	}
	return nil
}

func SetBudget(b Budget) error {
	if err := b.Validate(); err != nil {
		return err
	}
	conn, err := database()
	if err != nil {
		return err
	}
	if _, err := conn.Exec(upsertBudget, b.category, b.limit); err != nil {
		return err
	}
	cache.Delete(context.Background(), budgetsKey)
	return nil
}

func ListBudgets() ([]Budget, error) {
	ctx := context.Background()
	var items []budgetJSON
	if !cache.Get(ctx, budgetsKey, &items) || items == nil {
		var err error
		items, err = readBudgets(ctx)
		if err != nil {
			return nil, err
		}
		cache.Set(ctx, budgetsKey, items, 15*time.Second)
	}

	budgets := make([]Budget, len(items))
	for i, item := range items {
		budgets[i] = NewBudget(item.Category, item.Limit)
	}
	return budgets, nil
}

func readBudgets(ctx context.Context) ([]budgetJSON, error) {
	conn, err := database()
	if err != nil {
		return nil, err
	}
	rows, err := conn.QueryContext(ctx, "SELECT category, limit_amount FROM budgets ORDER BY category")
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	budgets := []budgetJSON{}
	for rows.Next() {
		var b budgetJSON
		if err := rows.Scan(&b.Category, &b.Limit); err != nil {
			return nil, err
		}
		budgets = append(budgets, b)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return budgets, nil
}

func LoadBudgets(r io.Reader) error {
	var items []budgetJSON

	if err := json.NewDecoder(r).Decode(&items); err != nil {
		return ErrReadJSON
	}

	conn, err := database()
	if err != nil {
		return err
	}
	tx, err := conn.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, it := range items {
		b := NewBudget(it.Category, it.Limit)
		if err := b.Validate(); err != nil {
			return err
		}
		if _, err := tx.Exec(upsertBudget, b.category, b.limit); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	cache.Delete(context.Background(), budgetsKey)
	return nil
}
