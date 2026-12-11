package internal

import (
	"encoding/json"
	"io"
)

type Budget struct {
	category string
	limit    float64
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

func SetBudget(b Budget) {
	//err := b.Validate()
	//if err != nil {
	//	return err
	//}
	allBudget[b.category] = b
	//return nil
}

func ListBudgets() map[string]Budget {
	return allBudget
}

func LoadBudgets(r io.Reader) error {
	var items []struct {
		Category string  `json:"category"`
		Limit    float64 `json:"limit"`
	}

	if err := json.NewDecoder(r).Decode(&items); err != nil {
		return ErrReadJSON
	}

	for _, it := range items {
		SetBudget(NewBudget(it.Category, it.Limit))
	}
	return nil
}
