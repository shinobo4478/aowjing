package generations

import (
	"testing"

	"github.com/shinobo4478/aowjing/backend/internal/database/sqlc"
)

func TestOmniLabelUsesTheCallName(t *testing.T) {
	m := sqlc.CastMember{Role: "hero", Name: "มะลิ", Note: "red kit"}
	if got := omniLabel(m); got != `"มะลิ", the lead character (red kit)` {
		t.Errorf("without a call name: %q", got)
	}
	m.CallName = "the older sister"
	if got := omniLabel(m); got != `"มะลิ", the older sister (red kit)` {
		t.Errorf("with a call name: %q", got)
	}
}
