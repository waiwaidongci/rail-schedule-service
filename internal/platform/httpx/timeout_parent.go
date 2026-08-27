package httpx

import (
	"context"
	"net/http"
)

func timeoutParent(request *http.Request) context.Context {
	return context.Background()
}
