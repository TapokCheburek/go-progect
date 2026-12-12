package domain

type Budget struct {
	Category string  `json:"category"`
	Limit    float64 `json:"limit"`
}

func (b Budget) Validate() error {
	if b.Limit <= 0 {
		return ErrNegativeLimit
	}
	if b.Category == "" {
		return ErrNullCategory
	}
	return nil
}
