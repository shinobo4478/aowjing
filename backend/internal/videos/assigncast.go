package videos

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/shinobo4478/aowjing/backend/internal/database/sqlc"
	"github.com/shinobo4478/aowjing/backend/internal/pgconv"
	"github.com/shinobo4478/aowjing/backend/internal/scriptwriter"
)

// castAssigner is what the script helper offers to say who of the cast is in each shot (a separate
// interface so a stand-in drafter in a test need not implement it).
type castAssigner interface {
	AssignCast(ctx context.Context, r scriptwriter.AssignCastRequest) (scriptwriter.CastAssignment, error)
}

// assignCast asks the script model who of the video's cast is in each shot and SAVES it as the shots'
// `cast_ids` (the same list "ใครอยู่ในช็อต N" edits). By default only shots nobody has set yet (NULL)
// are filled, so what the owner ticked by hand is never overwritten; `{"all": true}` redoes every
// shot. It makes no picture and no clip; the only cost is the model's reply, returned to the screen.
func (h *Handler) assignCast(w http.ResponseWriter, r *http.Request) {
	v, ok := h.loadVideo(w, r)
	if !ok {
		return
	}
	var body struct {
		All bool `json:"all"`
	}
	if r.ContentLength != 0 {
		dec := json.NewDecoder(r.Body)
		dec.DisallowUnknownFields()
		if err := dec.Decode(&body); err != nil {
			writeError(w, http.StatusBadRequest, "Invalid JSON body.")
			return
		}
	}
	assigner, ok := h.drafter.(castAssigner)
	if !ok {
		writeError(w, http.StatusNotImplemented, "The script helper cannot assign the cast here.")
		return
	}
	members, err := h.q.ListVideoCastMembers(r.Context(), v.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to load the cast.")
		return
	}
	if len(members) == 0 {
		writeError(w, http.StatusUnprocessableEntity, "This video has no cast yet. Add who appears in it first.")
		return
	}
	shots, err := h.q.ListShots(r.Context(), v.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to load the shots.")
		return
	}
	if len(shots) == 0 {
		writeError(w, http.StatusUnprocessableEntity, "This video has no shots.")
		return
	}
	notes := make([]scriptwriter.CastNote, len(members))
	byName := map[string]pgtype.UUID{}
	for i, m := range members {
		notes[i] = scriptwriter.CastNote{Role: m.Role, Name: m.Name, Note: m.Note, Call: m.CallName}
		if _, dup := byName[m.Name]; !dup {
			byName[m.Name] = m.ID
		}
	}
	req := scriptwriter.AssignCastRequest{Idea: v.Topic, Cast: notes}
	for _, s := range shots {
		req.Shots = append(req.Shots, scriptwriter.AssignShot{PicturePrompt: s.PicturePrompt, MotionPrompt: s.Prompt, NarrationTh: s.NarrationTh})
	}

	ctx, cancel := context.WithTimeout(r.Context(), reviewTimeout)
	defer cancel()
	res, err := assigner.AssignCast(ctx, req)
	if err != nil {
		writeError(w, http.StatusBadGateway, "The cast could not be assigned: "+err.Error())
		return
	}

	type shotDTO struct {
		ShotID  string   `json:"shotId"`
		CastIDs []string `json:"castIds"`
		Saved   bool     `json:"saved"`
	}
	out := make([]shotDTO, 0, len(shots))
	for i, s := range shots {
		d := shotDTO{ShotID: pgconv.UUIDString(s.ID)}
		if s.CastIds != nil && !body.All {
			d.CastIDs = castIDStrings(s.CastIds) // set by hand: left as it is
			out = append(out, d)
			continue
		}
		ids := []pgtype.UUID{}
		for _, name := range res.Shots[i] {
			if id, ok := byName[name]; ok {
				ids = append(ids, id)
			}
		}
		if _, err := h.q.SetShotCast(r.Context(), sqlc.SetShotCastParams{ID: s.ID, CastIds: ids}); err != nil {
			writeError(w, http.StatusInternalServerError, "Failed to save who is in the shots.")
			return
		}
		d.CastIDs, d.Saved = castIDStrings(ids), true
		out = append(out, d)
	}
	writeJSON(w, http.StatusOK, map[string]any{"shots": out, "costUsd": res.CostUSD, "model": res.Model})
}
