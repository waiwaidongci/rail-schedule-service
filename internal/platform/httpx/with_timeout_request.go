package httpx

import (
	"context"
	"net/http"
)

func withTimeoutRequest(request *http.Request, ctx context.Context) *http.Request {
	return request
}
