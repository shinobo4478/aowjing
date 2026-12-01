package generate

import (
	"strings"
	"testing"
)

func TestOmniFailedReadsTheErrorsList(t *testing.T) {
	raw := []byte(`{"status":"failed","steps":[{"content":[{"type":"image","data":"` + strings.Repeat("A", 5000) + `"}]}],"errors":[{"message":"There was a problem.","code":"INVALID_ARGUMENT"}]}`)
	if got := shortBody(raw); strings.Contains(got, "AAAA") || !strings.Contains(got, "INVALID_ARGUMENT") {
		t.Errorf("shortBody must drop picture data and keep the errors: %s", got)
	}
}
