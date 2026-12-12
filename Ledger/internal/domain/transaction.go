package domain

import "time"

type Transaction struct {
	ID          int
	Amount      float64
	Category    string
	Description string
	Date        string
}

func (t Transaction) Validate() error {
	if t.Amount <= 0 {
		return ErrNegativeAmount
	}
	if t.Category == "" {
		return ErrNullCategory
	}
	return nil
}

func (t Transaction) ParsedDate() (time.Time, error) {
	if t.Date == "" {
		return time.Now(), nil
	}
	for _, layout := range []string{time.DateOnly, "02.01.2006"} {
		if date, err := time.Parse(layout, t.Date); err == nil {
			return date, nil
		}
	}
	return time.Time{}, ErrInvalidDate
}
