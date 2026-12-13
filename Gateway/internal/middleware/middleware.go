package middleware

import (
	"bytes"
	"context"
	"encoding/json"
	"log"
	"maps"
	"net/http"
	"time"
)

const requestTimeout = 2 * time.Second

func Logging(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		next.ServeHTTP(w, r)

		log.Printf("%s %s %s", r.Method, r.URL.Path, time.Since(start))
	})
}

// Timeout возвращает 504 при отмене запроса или истечении срока обработки.
func Timeout(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), requestTimeout)
		defer cancel()
		if ctx.Err() != nil {
			WriteTimeout(w)
			return
		}

		// Только middleware пишет клиенту. Поздний ответ обработчика останется в буфере.
		req := r.WithContext(ctx)
		response := &responseBuffer{header: make(http.Header)}
		done := make(chan any, 1)
		go func() {
			// Передаём панику обратно в горутину HTTP-сервера.
			defer func() { done <- recover() }()
			next.ServeHTTP(response, req)
		}()

		select {
		case p := <-done:
			if p != nil {
				panic(p)
			}
		case <-ctx.Done():
			// Отмена контекста сама по себе не прерывает чтение тела запроса.
			if r.Body != http.NoBody {
				_ = http.NewResponseController(w).SetReadDeadline(time.Now())
			}
		}
		if ctx.Err() != nil {
			WriteTimeout(w)
			return
		}

		maps.Copy(w.Header(), response.header)
		if response.status != 0 {
			w.WriteHeader(response.status)
		}
		w.Write(response.body.Bytes())
	})
}

func WriteTimeout(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusGatewayTimeout)
	json.NewEncoder(w).Encode(map[string]string{"error": "gateway timeout"})
}

type responseBuffer struct {
	header http.Header
	status int
	body   bytes.Buffer
}

func (b *responseBuffer) Header() http.Header {
	return b.header
}

func (b *responseBuffer) WriteHeader(status int) {
	if b.status == 0 {
		b.status = status
	}
}

func (b *responseBuffer) Write(data []byte) (int, error) {
	b.WriteHeader(http.StatusOK)
	return b.body.Write(data)
}
