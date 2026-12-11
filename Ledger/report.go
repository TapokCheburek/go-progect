package ledger

import (
	"context"
	"errors"
	"time"

	"Ledger/internal/cache"
)

// GetReportSummary суммирует расходы по категориям за период от from до to включительно.
func GetReportSummary(ctx context.Context, from, to time.Time) (map[string]float64, error) {
	start, end := from.Format(time.DateOnly), to.Format(time.DateOnly)
	if start > end {
		return nil, errors.New("начало отчётного периода позже окончания")
	}
	key := "report:summary:" + start + ":" + end
	var summary map[string]float64
	if cache.Get(ctx, key, &summary) && summary != nil {
		return summary, nil
	}

	conn, err := database()
	if err != nil {
		return nil, err
	}
	rows, err := conn.QueryContext(ctx, `
		SELECT category, SUM(amount)
		FROM expenses WHERE date BETWEEN $1 AND $2
		GROUP BY category`, start, end)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	summary = make(map[string]float64)
	for rows.Next() {
		var category string
		var amount float64
		if err := rows.Scan(&category, &amount); err != nil {
			return nil, err
		}
		summary[category] = amount
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	cache.Set(ctx, key, summary, 30*time.Second)
	return summary, nil
}
