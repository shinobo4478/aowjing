package generations

import (
	"bytes"
	"context"
	"fmt"
	"log"
	"strings"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/shinobo4478/aowjing/backend/internal/database/sqlc"
	"github.com/shinobo4478/aowjing/backend/internal/generate"
	"github.com/shinobo4478/aowjing/backend/internal/pgconv"
	"github.com/shinobo4478/aowjing/backend/internal/studio"
)

// omniPerMember is how many pictures of one cast member go along (fal's and Google's docs: up to 3 per character).
const omniPerMember = 3

// omniProductPictures is how many pictures of the video's product go along (the first ones, in their order).
const omniProductPictures = 2

// openingText is what the first frame would have shown, in words: the shot's place and its picture prompt.
func (rn *Runner) openingText(ctx context.Context, shot sqlc.VideoShot) string {
	place := ""
	if shot.SceneID.Valid {
		if sc, err := rn.q.GetSceneRow(ctx, shot.SceneID); err == nil {
			place = strings.TrimSpace(sc.Scene)
		}
	}
	if place == "" {
		if v, err := rn.q.GetVideo(ctx, shot.VideoID); err == nil {
			place = strings.TrimSpace(v.Scene)
		}
	}
	return strings.TrimSpace(place + " " + strings.TrimSpace(shot.PicturePrompt))
}

// shotSound is what the shot's clip should sound like: the sound of the shot's own place (video_scenes.sound) when it
// happens in a place of its own, else the sound of the video's place (videos.scene_sound; never the other way
// round: that is another place); and whether the video lets the clip have music (videos.music). "" = the default
// sentence (generate.OmniSound).
func (rn *Runner) shotSound(ctx context.Context, row sqlc.GetGenerationRow) (sound string, music bool) {
	if !row.ShotID.Valid {
		return "", false
	}
	shot, err := rn.q.GetShot(ctx, row.ShotID)
	if err != nil {
		return "", false
	}
	if shot.SceneID.Valid {
		if sc, err := rn.q.GetSceneRow(ctx, shot.SceneID); err == nil {
			sound = strings.TrimSpace(sc.Sound)
		}
	}
	if v, err := rn.q.GetVideo(ctx, shot.VideoID); err == nil {
		if !shot.SceneID.Valid {
			sound = strings.TrimSpace(v.SceneSound)
		}
		music = v.Music
	}
	return sound, music
}

// omniReferences collects the pictures that go with an Omni clip besides its first frame: the pictures of the
// video's cast (the lead first, then the others, then props) up to the model's limit. The style frame is for
// pictures, not clips, so it is left out. Only the members the shot names (video_shots.cast_ids) go along;
// a shot with no list gets the whole cast, most important first.
func (rn *Runner) omniReferences(ctx context.Context, row sqlc.GetGenerationRow, limit int) ([]generate.Reference, error) {
	if !row.ShotID.Valid || limit <= 0 {
		return nil, nil
	}
	shot, err := rn.q.GetShot(ctx, row.ShotID)
	if err != nil {
		return nil, err
	}
	// The shot's own choice: "refonly" = the references always go (no first frame is sent with them, see the runner);
	// "auto" = references up to 10 s, the first frame alone above that (Google refuses a longer clip that carries
	// reference pictures next to a first frame).
	switch shot.ClipRefs {
	case "refonly":
	default:
		if int(row.Seconds) > generate.OmniMaxSecondsWithReferences {
			log.Printf("omni: shot %s is %d s: sent with its first frame alone (references are only for clips up to %d s)", pgconv.UUIDString(shot.ID), row.Seconds, generate.OmniMaxSecondsWithReferences)
			return nil, nil
		}
	}
	video, err := rn.q.GetVideo(ctx, shot.VideoID)
	if err != nil {
		return nil, err
	}
	members, err := rn.q.ListVideoCastMembers(ctx, shot.VideoID)
	if err != nil {
		return nil, err
	}
	pics, err := rn.q.ListVideoCastPictures(ctx, shot.VideoID)
	if err != nil {
		return nil, err
	}
	byMember := map[pgtype.UUID][]pgtype.UUID{}
	for _, p := range pics {
		byMember[p.CastID] = append(byMember[p.CastID], p.ImageID)
	}
	rank := func(role string) int {
		switch studio.CastRole(role) {
		case studio.RoleHero:
			return 0
		case studio.RoleCostar:
			return 1
		case studio.RoleProp:
			return 2
		}
		return 3
	}
	var refs []generate.Reference
	// The video's product (its real pictures) goes right after the lead character: it is what the clip is about.
	addProduct := func() error {
		if !video.ProductID.Valid {
			return nil
		}
		prod, err := rn.q.GetProduct(ctx, video.ProductID)
		if err != nil {
			return nil // a product deleted since: nothing to add
		}
		pics, err := rn.q.ListProductPictures(ctx, video.ProductID)
		if err != nil {
			return err
		}
		label := fmt.Sprintf("%q, %s", strings.TrimSpace(prod.Name), studio.RolePhrase(studio.RoleProduct))
		for i, p := range pics {
			if i >= omniProductPictures || len(refs) >= limit {
				break
			}
			img, err := rn.q.GetImage(ctx, p.ImageID)
			if err != nil {
				return err
			}
			refs = append(refs, generate.Reference{Data: img.Data, Mime: img.ContentType, Label: label})
		}
		return nil
	}
	for want := 0; want <= 2; want++ {
		if want == 1 {
			if err := addProduct(); err != nil {
				return nil, err
			}
		}
		for _, m := range members {
			if rank(m.Role) != want || !inShot(shot.CastIds, m.ID) {
				continue
			}
			label := omniLabel(m)
			for i, imgID := range byMember[m.ID] {
				if i >= omniPerMember || len(refs) >= limit {
					break
				}
				img, err := rn.q.GetImage(ctx, imgID)
				if err != nil {
					return nil, err
				}
				refs = append(refs, generate.Reference{Data: img.Data, Mime: img.ContentType, Label: label})
			}
		}
	}
	return refs, nil
}

// inShot: a shot with no list (nil) has the whole cast; otherwise only the members it names.
func inShot(ids []pgtype.UUID, id pgtype.UUID) bool {
	if ids == nil {
		return true
	}
	for _, x := range ids {
		if x == id {
			return true
		}
	}
	return false
}

// omniLabel says who a picture shows, with the role words the rest of the app uses.
func omniLabel(m sqlc.CastMember) string {
	s := fmt.Sprintf("%q, %s", strings.TrimSpace(m.Name), studio.MemberPhrase(studio.CastRole(m.Role), m.CallName))
	if note := strings.TrimSpace(m.Note); note != "" {
		s += " (" + note + ")"
	}
	return s
}

// shotLine is the line a person says in a clip that is not told as beats: the shot's narration, which on a
// model that speaks (Omni) is spoken by the person in the clip, not by a separate voice.
func (rn *Runner) shotLine(ctx context.Context, row sqlc.GetGenerationRow) (line string, voiceover bool) {
	if !row.ShotID.Valid {
		return "", false
	}
	shot, err := rn.q.GetShot(ctx, row.ShotID)
	if err != nil {
		return "", false
	}
	// An explainer is spoken by an unseen narrator, not by a person on screen.
	if video, err := rn.q.GetVideo(ctx, shot.VideoID); err == nil {
		voiceover = video.Voiceover
	}
	return strings.TrimSpace(shot.NarrationTh), voiceover
}

// finishInline records a clip that came back as bytes (Gemini Omni): the bytes go to the clip store (there is no
// link to fetch later), the row's output becomes the route that serves them, and the cost the provider's usage
// implies is saved. If the bytes cannot be kept the clip is a failure (the money is spent; the log says so).
func (rn *Runner) finishInline(ctx context.Context, id pgtype.UUID, res generate.Result, finish *sqlc.FinishGenerationParams) (after func(context.Context)) {
	if rn.store == nil {
		finish.Status, finish.Error = "failed", "The clip was made but there is no clip store to keep it in."
		return nil
	}
	path, err := rn.store.Put(ctx, pgconv.UUIDString(id), bytes.NewReader(res.Data))
	if err != nil {
		log.Printf("omni clip %s: could not keep %d bytes after paying: %v", pgconv.UUIDString(id), len(res.Data), err)
		finish.Status, finish.Error = "failed", "The clip was made but could not be saved: "+err.Error()
		return nil
	}
	finish.Output = "/generations/" + pgconv.UUIDString(id) + "/video"
	return func(ctx context.Context) {
		rn.recordStored(ctx, id, path)
		if res.CostUSD > 0 {
			c := res.CostUSD
			if err := rn.q.SetGenerationCost(ctx, sqlc.SetGenerationCostParams{ID: id, CostUsd: &c}); err != nil {
				log.Printf("omni clip %s: save cost: %v", pgconv.UUIDString(id), err)
			}
		}
	}
}
