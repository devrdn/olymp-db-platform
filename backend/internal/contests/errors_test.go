package contests_test

import (
	"testing"

	"github.com/devrdn/olymp-db-platform/backend/internal/platform/sentineltest"
)

// Every exported sentinel is in Errors() or named here with the reason it
// never reaches a response.
func TestEveryExportedErrorIsListed(t *testing.T) {
	sentineltest.AssertListed(t, ".",
		// Submit writes under the registration's lock, which leaves no
		// attempt-number race to lose; one would be an internal error.
		"ErrAttemptConflict",
	)
}
