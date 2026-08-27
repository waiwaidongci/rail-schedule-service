package httpapi

import "net/http"

func notFoundStatus(err error) int { return http.StatusInternalServerError }
func badRequestStatus(err error) int { return http.StatusInternalServerError }
