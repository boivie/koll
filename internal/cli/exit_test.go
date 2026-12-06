package cli

import (
	"testing"

	"github.com/boivie/koll/internal/domain"
)

// Every error code the server can send has an exit code, plus the API's own
// internal.
func TestEveryCodeHasAnExitCode(t *testing.T) {
	for _, c := range domain.Codes() {
		if _, ok := exitFor[string(c)]; !ok {
			t.Errorf("%s has no exit code", c)
		}
	}
	if _, ok := exitFor["internal"]; !ok {
		t.Error("internal has no exit code")
	}
}
