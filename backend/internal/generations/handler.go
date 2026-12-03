// Package generations records each run of a prompt template through a provider.
// The HTTP handler only enqueues work and reads history; cmd/worker executes
// the run via Runner. Records are immutable except for the worker filling in
// the outcome.
package generations

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/shinobo4478/aowjing/backend/internal/clipstore"
	"github.com/shinobo4478/aowjing/backend/internal/database/sqlc"
	"github.com/shinobo4478/aowjing/backend/internal/pgconv"
	"github.com/shinobo4478/aowjing/backend/internal/products"
	"github.com/shinobo4478/aowjing/backend/internal/spendcap"
	"github.com/shinobo4478/aowjing/backend/internal/studio"
)

// Enqueuer hands a generation off to the worker. *queue.Client satisfies it.
type Enqueuer interface {
	EnqueueGenerationRun(ctx context.Context, generationID string) error
}

type Handler struct {
	q     *sqlc.Queries
	enq   Enqueuer
	store *clipstore.DiskStore
}

func NewHandler(q *sqlc.Queries, enq Enqueuer, store *clipstore.DiskStore) *Handler {
	return &Handler{q: q, enq: enq, store: store}
}

// Routes returns the router to mount at /generations.
func (h *Handler) Routes() http.Handler {
	r := chi.NewRouter()
	r.Get("/", h.list)
	r.Post("/", h.run)
	r.Get("/{id}", h.get)
	r.Delete("/{id}", h.delete)
	r.Get("/{id}/video", h.video)
	r.Post("/{id}/keep", h.keep)
	return r
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	profileID, err := pgconv.ParseUUID(r.URL.Query().Get("profileId"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "A valid profileId query parameter is required.")
		return
	}
	if ok, err := h.q.ProfileExists(r.Context(), profileID); err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to list generations.")
		return
	} else if !ok {
		writeError(w, http.StatusNotFound, "Profile not found.")
		return
	}

	rows, err := h.q.ListGenerationsByProfile(r.Context(), profileID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to list generations.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"generations": listRowDTOs(rows)})
}

// run creates a pending generation and hands it to the worker. Returns 202
// with the pending record; the client polls for the outcome.
func (h *Handler) run(w http.ResponseWriter, r *http.Request) {
	var body struct {
		PromptTemplateID string `json:"promptTemplateId"`
		// Products chosen for this clip (0–2, in pin order). They fill the
		// template's {{product.*}} variables and are pinned to the new clip.
		ProductIDs []string `json:"productIds"`
		// ImageURL makes this an image-to-video clip: a public image the video
		// starts from (a real product photo, for Shopee clips). Optional.
		ImageURL string `json:"imageUrl"`
		// ImageID is the same, for a picture uploaded through POST /images.
		// Give this or imageUrl, not both.
		ImageID string `json:"imageId"`
		// Seconds is the clip length (3-15) for a clip that starts from a
		// picture. Left out means the default.
		Seconds int `json:"seconds"`
	}
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid JSON body.")
		return
	}

	// The outer bound is checked now; the model's own lengths (Veo takes only 4,
	// 6 or 8) once the profile, and so the model, is known.
	if body.Seconds != 0 && !studio.ValidClipSeconds(body.Seconds) {
		writeFieldError(w, "seconds", "A clip is 3 to 30 seconds long (each model takes its own lengths).")
		return
	}

	templateID, err := pgconv.ParseUUID(body.PromptTemplateID)
	if err != nil {
		writeError(w, http.StatusBadRequest, "A valid promptTemplateId is required.")
		return
	}

	tmpl, err := h.q.GetPromptTemplate(r.Context(), templateID)
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "Prompt template not found.")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to load prompt template.")
		return
	}

	// The profile's provider is the intended generator; the worker reads it.
	profile, err := h.q.GetProfile(r.Context(), tmpl.ProfileID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to load profile.")
		return
	}

	imageURL, err := ValidateImageURL(body.ImageURL)
	if err != nil {
		writeFieldError(w, "imageUrl", err.Error())
		return
	}
	var imageID pgtype.UUID // invalid (NULL) unless an uploaded image is given
	if strings.TrimSpace(body.ImageID) != "" {
		if imageURL != "" {
			writeFieldError(w, "imageId", "Give an image link or an uploaded image, not both.")
			return
		}
		imageID, err = pgconv.ParseUUID(strings.TrimSpace(body.ImageID))
		if err != nil {
			writeFieldError(w, "imageId", "Invalid image id.")
			return
		}
		if ok, err := h.q.ImageExists(r.Context(), imageID); err != nil {
			writeError(w, http.StatusInternalServerError, "Failed to check the image.")
			return
		} else if !ok {
			writeFieldError(w, "imageId", "That uploaded image no longer exists. Upload it again.")
			return
		}
	}
	if (imageURL != "" || imageID.Valid) && profile.Provider != "fal" {
		writeFieldError(w, "imageUrl", "An image only works with the fal.ai video provider; this profile uses "+profile.Provider+".")
		return
	}

	if profile.Provider == "fal" {
		m := studio.ModelFor(profile.VideoModel)
		if body.Seconds == 0 {
			body.Seconds = m.DefaultSeconds
		}
		if !m.ValidSeconds(body.Seconds) {
			writeFieldError(w, "seconds", m.Label+" makes clips of "+m.SecondsList()+" seconds.")
			return
		}
		if imageURL == "" && !imageID.Valid && !m.SupportsText() {
			writeFieldError(w, "imageUrl", m.Label+" needs a starting picture; give the clip one.")
			return
		}
		// The daily spending limit (Settings), before anything is saved or queued.
		if over, err := spendcap.Check(r.Context(), h.q, spendcap.ClipUSD(m, body.Seconds, profile.VideoAudio), time.Now()); err != nil {
			log.Printf("spendcap: %v", err)
		} else if over != nil {
			writeError(w, http.StatusPaymentRequired, over.Error())
			return
		}
	} else if body.Seconds == 0 {
		body.Seconds = studio.DefaultClipSeconds
	}

	productIDs, err := products.ParseProductIDs(body.ProductIDs)
	if err != nil {
		writeFieldError(w, "productIds", err.Error())
		return
	}
	items := make([]products.Item, 0, len(productIDs))
	for _, id := range productIDs {
		p, err := h.q.GetProduct(r.Context(), id)
		if errors.Is(err, pgx.ErrNoRows) {
			writeFieldError(w, "productIds", "Product not found.")
			return
		}
		if err != nil {
			writeError(w, http.StatusInternalServerError, "Failed to load product.")
			return
		}
		items = append(items, products.Item{Name: p.Name, PriceTHB: int(p.PriceThb), Note: p.Note})
	}
	prompt, err := products.RenderTemplate(tmpl.Body, items)
	if err != nil {
		writeFieldError(w, "productIds", err.Error())
		return
	}

	// A video clip gets its style's wording added to the prompt. Done here, not
	// in the worker, so the stored prompt is exactly what fal receives.
	if profile.Provider == "fal" {
		prompt = studio.For(profile.VideoStyle).WithLook(profile.LookNotes).WithText(profile.PictureText).Compose(prompt, imageURL != "" || imageID.Valid)
	}

	row, err := h.q.CreateGeneration(r.Context(), sqlc.CreateGenerationParams{
		ProfileID:        tmpl.ProfileID,
		PromptTemplateID: templateID,
		InputPrompt:      prompt,
		ImageUrl:         imageURL,
		ImageID:          imageID,
		Status:           "pending",
		Provider:         profile.Provider,
		Seconds:          int16(body.Seconds),
		// A clip made from a template has no video: it takes the profile's default model
		// and keeps it, so a later change to the profile does not reprice or relabel it.
		VideoModel: string(studio.ModelFor(profile.VideoModel).Key),
		VideoAudio: profile.VideoAudio,
		Aspect:     studio.DefaultAspect,
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to save generation.")
		return
	}

	// Pin the chosen products to the new clip before it is queued, so they are
	// there by the time the result appears.
	for i, id := range productIDs {
		if err := h.q.AddPlacement(r.Context(), sqlc.AddPlacementParams{
			GenerationID: row.ID,
			ProductID:    id,
			Position:     int16(i + 1),
		}); err != nil {
			_ = h.q.FinishGeneration(r.Context(), sqlc.FinishGenerationParams{
				ID:       row.ID,
				Status:   "failed",
				Error:    "could not pin the chosen products",
				Provider: row.Provider,
			})
			writeError(w, http.StatusInternalServerError, "Could not pin the chosen products.")
			return
		}
	}

	genID := pgconv.UUIDString(row.ID)
	if err := h.enq.EnqueueGenerationRun(r.Context(), genID); err != nil {
		// The row exists but nothing will process it — mark it failed so the
		// user sees why rather than a stuck "pending".
		_ = h.q.FinishGeneration(r.Context(), sqlc.FinishGenerationParams{
			ID:       row.ID,
			Status:   "failed",
			Error:    "could not queue the job",
			Provider: row.Provider,
		})
		writeError(w, http.StatusInternalServerError, "Could not queue the generation.")
		return
	}

	writeJSON(w, http.StatusAccepted, map[string]any{
		"generation": modelDTO(row, tmpl.Name),
	})
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	id, err := pgconv.ParseUUID(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "Invalid generation id.")
		return
	}
	row, err := h.q.GetGeneration(r.Context(), id)
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "Generation not found.")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to load generation.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"generation": getRowDTO(row)})
}

func (h *Handler) delete(w http.ResponseWriter, r *http.Request) {
	id, err := pgconv.ParseUUID(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "Invalid generation id.")
		return
	}
	// Look first: we need to know which uploaded image (if any) it used.
	row, err := h.q.GetGeneration(r.Context(), id)
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "Generation not found.")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to delete generation.")
		return
	}
	n, err := h.q.DeleteGeneration(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to delete generation.")
		return
	}
	if n == 0 {
		writeError(w, http.StatusNotFound, "Generation not found.")
		return
	}
	// The stored copy goes with the row (a stray file is harmless, so a failure is only logged).
	if row.StoredPath != "" {
		if err := h.store.Delete(row.StoredPath); err != nil {
			log.Printf("delete stored clip %s: %v", row.StoredPath, err)
		}
	}
	// Drop the uploaded picture once no clip uses it. A failure here only
	// leaves a stray image behind, so it does not fail the delete.
	if row.ImageID.Valid {
		_ = h.q.DeleteImageIfUnused(r.Context(), row.ImageID)
	}
	w.WriteHeader(http.StatusNoContent)
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

// writeFieldError sends a 422 with a message for one input field, the shape
// the other handlers use for validation problems.
func writeFieldError(w http.ResponseWriter, field, msg string) {
	writeJSON(w, http.StatusUnprocessableEntity, map[string]any{
		"errors": map[string]string{field: msg},
	})
}

func writeError(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}
