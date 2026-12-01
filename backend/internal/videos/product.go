package videos

import (
	"errors"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/shinobo4478/aowjing/backend/internal/database/sqlc"
	"github.com/shinobo4478/aowjing/backend/internal/pgconv"
)

// setProduct links a catalog product to the video (or, with an empty productId, removes the link). The product's
// pictures then go along as references to a model that takes them (Gemini Omni), so the real product is in the clip
// without being added to the cast by hand.
func (h *Handler) setProduct(w http.ResponseWriter, r *http.Request) {
	v, ok := h.loadVideo(w, r)
	if !ok {
		return
	}
	var body struct {
		ProductID string `json:"productId"`
	}
	if !decode(w, r, &body) {
		return
	}
	var pid pgtype.UUID
	if id := strings.TrimSpace(body.ProductID); id != "" {
		parsed, err := pgconv.ParseUUID(id)
		if err != nil {
			writeFieldError(w, "productId", "Choose a product from the list.")
			return
		}
		if _, err := h.q.GetProduct(r.Context(), parsed); errors.Is(err, pgx.ErrNoRows) {
			writeFieldError(w, "productId", "That product no longer exists.")
			return
		} else if err != nil {
			writeError(w, http.StatusInternalServerError, "Failed to load the product.")
			return
		}
		pid = parsed
	}
	updated, err := h.q.SetVideoProduct(r.Context(), sqlc.SetVideoProductParams{ID: v.ID, ProductID: pid})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to save the product.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"video": toVideoDTO(updated, 0, 0)})
}
