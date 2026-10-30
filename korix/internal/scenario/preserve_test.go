package scenario

import (
	"strings"
	"testing"
)

func TestPreservationBindingValidation(t *testing.T) {
	// incidentInput intentionally incomplete; only inspect preservation errors.
	for _, ids := range [][]string{{"missing"}, {"up"}, {"other", "other"}} {
		s := incidentInput()
		s.Preserve = ids
		s.Checks = append(s.Checks, Check{ID: "other", Type: CheckHTTP, Path: "/other"})
		err := s.Validate()
		if err == nil || !strings.Contains(err.Error(), "preserve") {
			t.Fatalf("accepted %v %v", ids, err)
		}
	}
}
