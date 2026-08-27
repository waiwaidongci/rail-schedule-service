package httpapi

import "net/http"

func conflictStatus(err error) int { return http.StatusInternalServerError }
func invalidStateStatus(err error) int { return http.StatusInternalServerError }
