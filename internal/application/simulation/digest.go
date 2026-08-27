package simulation

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"

	domain "github.com/example/rail-schedule-service/internal/domain/simulation"
)

func digest(conflicts []domain.Conflict) string {
	normalized := conflicts
	domain.SortConflicts(normalized)
	payload, _ := json.Marshal(normalized)
	sum := sha256.Sum256(payload)
	return hex.EncodeToString(sum[:])
}
