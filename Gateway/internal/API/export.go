package API

import (
	"encoding/csv"
	"log"
	"net/http"
	"strconv"
	"strings"

	"google.golang.org/protobuf/types/known/emptypb"
)

func (h handler) exportTransactions(w http.ResponseWriter, r *http.Request) {
	list, err := h.client.ListTransactions(r.Context(), &emptypb.Empty{})
	if err != nil {
		writeRPCError(w, err, "failed to list transactions")
		return
	}

	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="transactions.csv"`)
	w.Header().Set("Cache-Control", "no-store")
	writer := csv.NewWriter(w)
	err = writer.Write([]string{"id", "date", "category", "amount", "description"})
	for _, tx := range list.GetTransactions() {
		if err != nil || r.Context().Err() != nil {
			break
		}
		err = writer.Write([]string{
			strconv.FormatInt(tx.GetId(), 10),
			tx.GetDate(),
			csvText(tx.GetCategory()),
			strconv.FormatFloat(tx.GetAmount(), 'f', 2, 64),
			csvText(tx.GetDescription()),
		})
	}
	writer.Flush()
	if err := writer.Error(); err != nil {
		log.Printf("Gateway: ошибка записи CSV: %v", err)
	}
}

// В редакторе таблиц пользовательский текст не должен становиться формулой.
func csvText(value string) string {
	trimmed := strings.TrimSpace(value)
	if trimmed != "" && strings.ContainsAny(trimmed[:1], "=+-@") {
		return "'" + value
	}
	return value
}
