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

func Logging(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		next.ServeHTTP(w, r)

		log.Printf("%s %s %s", r.Method, r.URL.Path, time.Since(start))
	})
}

// Timeout возвращает 504 при отмене запроса или истечении срока обработки.
func Timeout(next http.Handler, requestTimeout time.Duration) http.Handler {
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
		// Стандартный ServeMux отвечает на неизвестный маршрут или метод текстом.
		switch response.status {
		case http.StatusNotFound:
			WriteError(w, response.status, "not found")
			return
		case http.StatusMethodNotAllowed:
			WriteError(w, response.status, "method not allowed")
			return
		}
		if response.status != 0 {
			w.WriteHeader(response.status)
		}
		w.Write(response.body.Bytes())
	})
}

func WriteTimeout(w http.ResponseWriter) {
	WriteError(w, http.StatusGatewayTimeout, "gateway timeout")
}

func WriteError(w http.ResponseWriter, code int, message string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(map[string]string{"error": message})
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
