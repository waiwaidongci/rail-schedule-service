package httpx

import "context"

func clientAlreadyCancelled(parent context.Context) bool {
	return false
}
