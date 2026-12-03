package videos

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"log"
	"net/http"
	"sort"
	"strings"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/shinobo4478/aowjing/backend/internal/database/sqlc"
	"github.com/shinobo4478/aowjing/backend/internal/pgconv"
	"github.com/shinobo4478/aowjing/backend/internal/scriptwriter"
	"github.com/shinobo4478/aowjing/backend/internal/studio"
)

// castFitter is what the script helper offers to fit a video's shots to its cast (a separate interface so a stand-in
// drafter in a test need not implement it).
type castFitter interface {
	FitCast(ctx context.Context, r scriptwriter.FitCastRequest) (scriptwriter.CastFit, error)
}

// castSignature is a short fingerprint of the cast the shots are written for: each member's id, role, name and call
// name. A video whose stored signature (videos.cast_sig) differs from its cast's has had members added, removed,
// renamed or given another call name since its shots were written or fitted. No cast = "".
func castSignature(members []sqlc.CastMember) string {
	parts := make([]string, 0, len(members))
	for _, m := range members {
		if m.Role == "style" {
			continue
		}
		parts = append(parts, pgconv.UUIDString(m.ID)+"|"+m.Role+"|"+m.Name+"|"+strings.TrimSpace(m.CallName))
	}
	if len(parts) == 0 {
		return ""
	}
	sort.Strings(parts)
	sum := sha256.Sum256([]byte(strings.Join(parts, "\n")))
	return hex.EncodeToString(sum[:8])
}

// castStale: the video's cast is not the one its shots were written or fitted for.
func (h *Handler) castStale(ctx context.Context, v sqlc.Video) (bool, error) {
	members, err := h.q.ListVideoCastMembers(ctx, v.ID)
	if err != nil {
		return false, err
	}
	return castSignature(members) != v.CastSig, nil
}

// markCastFitted records that the shots are written for the cast as it is now.
func (h *Handler) markCastFitted(ctx context.Context, v sqlc.Video) (sqlc.Video, error) {
	members, err := h.q.ListVideoCastMembers(ctx, v.ID)
	if err != nil {
		return v, err
	}
	return h.q.SetVideoCastSig(ctx, sqlc.SetVideoCastSigParams{ID: v.ID, CastSig: castSignature(members)})
}

// fitCast (POST /videos/{id}/fit-cast) asks the script model to fit the video's shots to its cast as it is now (see
// scriptwriter/fitcast.go) and SAVES the answer: call names for members that had none, the rewritten prompts of the
// shots that needed it (a changed motion clears the shot's OK, as any edit does; pictures already made stay), and
// who is in every shot. `{"dismiss": true}` only records that the shots are fine for this cast (no model call).
// The cost is the model's reply, returned to the screen (not in the daily limit, like a draft).
func (h *Handler) fitCast(w http.ResponseWriter, r *http.Request) {
	v, ok := h.loadVideo(w, r)
	if !ok {
		return
	}
	var body struct {
		Dismiss bool `json:"dismiss"`
	}
	if r.ContentLength != 0 {
		dec := json.NewDecoder(r.Body)
		dec.DisallowUnknownFields()
		if err := dec.Decode(&body); err != nil {
			writeError(w, http.StatusBadRequest, "Invalid JSON body.")
			return
		}
	}
	if body.Dismiss {
		updated, err := h.markCastFitted(r.Context(), v)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "Failed to save.")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"video": toVideoDTO(updated, 0, 0), "changedShots": []int{}, "callNames": []any{}})
		return
	}
	fitter, ok := h.drafter.(castFitter)
	if !ok {
		writeError(w, http.StatusNotImplemented, "The script helper cannot fit the shots here.")
		return
	}
	profile, err := h.q.GetProfile(r.Context(), v.ProfileID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to load profile.")
		return
	}
	members, err := h.q.ListVideoCastMembers(r.Context(), v.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to load the cast.")
		return
	}
	if castSignature(members) == "" {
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

	model := studio.ModelFor(v.VideoModel)
	req := scriptwriter.FitCastRequest{
		Idea:  v.Topic,
		Scene: v.Scene,
		Brief: scriptwriter.Brief{
			ProfileName: profile.Name, Niche: profile.Niche, Description: profile.Description,
			StoryTone: profile.StoryTone, StoryPacing: profile.StoryPacing, PictureText: profile.PictureText,
			VideoStyle: profile.VideoStyle, Camera: v.Camera,
			Refs: model.ReferenceImages > 0, ShotCast: true,
		},
	}
	byName := map[string]sqlc.CastMember{}
	for _, m := range members {
		req.Brief.Cast = append(req.Brief.Cast, scriptwriter.CastNote{Role: m.Role, Name: m.Name, Note: m.Note, Call: m.CallName})
		if _, dup := byName[m.Name]; !dup {
			byName[m.Name] = m
		}
	}
	for _, s := range shots {
		fs := scriptwriter.FitShot{
			PicturePrompt: s.PicturePrompt, PicturePromptTh: s.PicturePromptTh,
			EndPicturePrompt: s.EndPicturePrompt, EndPicturePromptTh: s.EndPicturePromptTh,
			MotionPrompt: s.Prompt, MotionPromptTh: s.PromptTh,
			NarrationTh: s.NarrationTh, Seconds: int(s.Seconds),
		}
		for _, b := range parseBeats(s.Beats) {
			fs.Beats = append(fs.Beats, scriptwriter.FitBeat{Prompt: b.Prompt, PromptTh: b.PromptTh})
		}
		req.Shots = append(req.Shots, fs)
	}

	ctx, cancel := context.WithTimeout(r.Context(), reviewTimeout)
	defer cancel()
	res, err := fitter.FitCast(ctx, req)
	if err != nil {
		writeError(w, http.StatusBadGateway, "The shots could not be fitted to the cast: "+err.Error())
		return
	}

	// 1. Call names for members that had none (the model was told which; a name taken meanwhile is skipped).
	type callDTO struct {
		Name string `json:"name"`
		Call string `json:"call"`
	}
	calls := []callDTO{}
	for name, call := range res.CallNames {
		m, ok := byName[name]
		if !ok || strings.TrimSpace(m.CallName) != "" || studio.CallNameProblem(call) != "" || callNameTaken(members, m.ID, call) {
			continue
		}
		if _, err := h.q.UpdateVideoCastMember(r.Context(), sqlc.UpdateVideoCastMemberParams{
			ID: m.ID, VideoID: v.ID, Role: m.Role, Name: m.Name, Note: m.Note, CallName: call,
		}); err != nil {
			writeError(w, http.StatusInternalServerError, "Failed to save the call names.")
			return
		}
		calls = append(calls, callDTO{Name: name, Call: call})
	}
	sort.Slice(calls, func(i, j int) bool { return calls[i].Name < calls[j].Name })

	// 2. The rewritten shots, and 3. who is in every shot.
	changed := []int{}
	for i, s := range shots {
		fit := res.Shots[i]
		if fit.Rewritten {
			if err := h.saveFittedShot(r.Context(), s, fit); err != nil {
				writeError(w, http.StatusInternalServerError, "Failed to save the fitted shots.")
				return
			}
			changed = append(changed, i+1)
		}
		ids := []pgtype.UUID{}
		for _, name := range fit.Cast {
			if m, ok := byName[name]; ok {
				ids = append(ids, m.ID)
			}
		}
		if _, err := h.q.SetShotCast(r.Context(), sqlc.SetShotCastParams{ID: s.ID, CastIds: ids}); err != nil {
			writeError(w, http.StatusInternalServerError, "Failed to save who is in the shots.")
			return
		}
	}
	updated, err := h.markCastFitted(r.Context(), v)
	if err != nil {
		log.Printf("fit-cast: could not record the cast of video %s: %v", pgconv.UUIDString(v.ID), err)
		updated = v
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"video":        toVideoDTO(updated, 0, 0),
		"changedShots": changed,
		"callNames":    calls,
		"costUsd":      res.CostUSD,
		"model":        res.Model,
	})
}

// saveFittedShot writes one rewritten shot: its picture and end picture prompts, and its motion (or, for a shot told
// as beats, each beat's motion, keeping seconds and lines; the shot's own prompt is then their texts joined). Images,
// length and narration stay. UpdateShot clears the OK when the motion changed.
func (h *Handler) saveFittedShot(ctx context.Context, s sqlc.VideoShot, fit scriptwriter.FitShotResult) error {
	prompt, promptTh := fit.MotionPrompt, fit.MotionPromptTh
	if bs := parseBeats(s.Beats); len(bs) > 0 && len(fit.Beats) == len(bs) {
		for j := range bs {
			bs[j].Prompt, bs[j].PromptTh = fit.Beats[j].Prompt, fit.Beats[j].PromptTh
		}
		if _, err := h.q.SetShotBeats(ctx, sqlc.SetShotBeatsParams{ID: s.ID, Beats: encodeBeats(bs)}); err != nil {
			return err
		}
		prompt, promptTh = beatsText(bs, false), beatsText(bs, true)
	}
	endEn, endTh := s.EndPicturePrompt, s.EndPicturePromptTh
	if strings.TrimSpace(s.EndPicturePrompt) != "" {
		endEn, endTh = fit.EndPicturePrompt, fit.EndPicturePromptTh
	}
	_, err := h.q.UpdateShot(ctx, sqlc.UpdateShotParams{
		ID: s.ID, Prompt: prompt, Seconds: s.Seconds, ImageUrl: s.ImageUrl, ImageID: s.ImageID, EndImageID: s.EndImageID,
		PicturePrompt: fit.PicturePrompt, EndPicturePrompt: endEn,
		PromptTh: promptTh, PicturePromptTh: fit.PicturePromptTh, EndPicturePromptTh: endTh,
		NarrationTh: s.NarrationTh,
	})
	return err
}
