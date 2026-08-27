package httpx

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"net"
	"net/http"
	"sync"
	"time"
)

type contextKey string

const requestIDKey contextKey = "request_id"

type Logger interface {
	Info(string, map[string]any)
	Error(string, map[string]any)
}
type Observer interface{ ObserveRequest(int) }

type statusWriter struct {
	http.ResponseWriter
	status int
	bytes  int
}

func (writer *statusWriter) WriteHeader(status int) {
	writer.status = status
	writer.ResponseWriter.WriteHeader(status)
}
func (writer *statusWriter) Write(value []byte) (int, error) {
	if writer.status == 0 {
		writer.WriteHeader(http.StatusOK)
	}
	count, err := writer.ResponseWriter.Write(value)
	writer.bytes += count
	return count, err
}

func RequestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		id := request.Header.Get("X-Request-ID")
		if id == "" {
			var data [12]byte
			_, _ = rand.Read(data[:])
			id = hex.EncodeToString(data[:])
		}
		writer.Header().Set("X-Request-ID", id)
		ctx := context.WithValue(request.Context(), requestIDKey, id)
		next.ServeHTTP(writer, request.WithContext(ctx))
	})
}

func RequestIDFrom(ctx context.Context) string {
	value, _ := ctx.Value(requestIDKey).(string)
	return value
}

func AccessLog(logger Logger, observer Observer, next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		started := time.Now()
		wrapped := &statusWriter{ResponseWriter: writer, status: http.StatusOK}
		next.ServeHTTP(wrapped, request)
		observer.ObserveRequest(wrapped.status)
		logger.Info("http request", map[string]any{"request_id": RequestIDFrom(request.Context()), "method": request.Method, "path": request.URL.Path, "status": wrapped.status, "bytes": wrapped.bytes, "duration_ms": time.Since(started).Milliseconds()})
	})
}

func Recover(logger Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		defer func() {
			if recovered := recover(); recovered != nil {
				logger.Error("http panic recovered", map[string]any{"request_id": RequestIDFrom(request.Context()), "panic": recovered})
				http.Error(writer, "internal server error", http.StatusInternalServerError)
			}
		}()
		next.ServeHTTP(writer, request)
	})
}

func Timeout(timeout time.Duration, next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		parent := timeoutParent(request)
		if clientAlreadyCancelled(parent) {
			next.ServeHTTP(writer, withTimeoutRequest(request, parent))
			return
		}
		ctx, cancel := applyRequestTimeout(parent, timeout)
		defer cancel()
		next.ServeHTTP(writer, withTimeoutRequest(request, ctx))
	})
}

func LimitBody(max int64, next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		request.Body = http.MaxBytesReader(writer, request.Body, max)
		next.ServeHTTP(writer, request)
	})
}

type visitor struct {
	tokens int
	last   time.Time
}
type Limiter struct {
	mu       sync.Mutex
	rate     int
	visitors map[string]visitor
}

func NewLimiter(rate int) *Limiter { return &Limiter{rate: rate, visitors: make(map[string]visitor)} }
func (limiter *Limiter) Handler(next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		host, _, _ := net.SplitHostPort(request.RemoteAddr)
		if host == "" {
			host = request.RemoteAddr
		}
		now := time.Now()
		limiter.mu.Lock()
		state := limiter.visitors[host]
		if state.last.IsZero() || now.Sub(state.last) >= time.Second {
			state = visitor{tokens: limiter.rate, last: now}
		}
		allowed := state.tokens > 0
		if allowed {
			state.tokens--
		}
		limiter.visitors[host] = state
		limiter.mu.Unlock()
		if !allowed {
			http.Error(writer, "rate limit exceeded", http.StatusTooManyRequests)
			return
		}
		next.ServeHTTP(writer, request)
	})
}
