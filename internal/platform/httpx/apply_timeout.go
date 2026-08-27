package httpx

import (
	"context"
	"time"
)

func applyRequestTimeout(parent context.Context, timeout time.Duration) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), timeout)
}
