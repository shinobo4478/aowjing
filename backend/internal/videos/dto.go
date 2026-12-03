package videos

import (
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/shinobo4478/aowjing/backend/internal/clipstore"
	"github.com/shinobo4478/aowjing/backend/internal/database/sqlc"
	"github.com/shinobo4478/aowjing/backend/internal/pgconv"
	"github.com/shinobo4478/aowjing/backend/internal/studio"
)

// videoDTO is the API JSON shape for one video. ShotCount and TotalSeconds are
// filled in the list; the detail response carries the shots themselves.
type videoDTO struct {
	ID           string `json:"id"`
	ProfileID    string `json:"profileId"`
	Title        string `json:"title"`
	ShotCount    int    `json:"shotCount"`
	TotalSeconds int    `json:"totalSeconds"`
	// Scene (English) and SceneTh: the place every shot happens in, put in front of the
	// picture prompt of each shot when its picture is made. "" on older videos.
	Scene   string `json:"scene"`
	SceneTh string `json:"sceneTh"`
	// SceneSound / SceneSoundTh: the sound of that place (Gemini Omni clips), "" = the default. Music: the clip may
	// have music (a one-clip video only).
	SceneSound   string `json:"sceneSound"`
	SceneSoundTh string `json:"sceneSoundTh"`
	Music        bool   `json:"music"`
	// VideoModel (a studio.ModelKey) and VideoAudio: the model this video's clips are made
	// with and whether they have sound. Chosen when the video is made; the profile's own
	// setting is only the default offered then.
	VideoModel string `json:"videoModel"`
	VideoAudio bool   `json:"videoAudio"`
	// Aspect is the frame shape of the video ("9:16"...): its pictures are cut to it and the clips of
	// the models that can be told a shape are made in it.
	Aspect string `json:"aspect"`
	// Camera is how the camera behaves in its clips ("gentle" or "static"): it decides the camera sentence the
	// script helper writes for each shot.
	Camera string `json:"camera"`
	// Topic is what the owner typed when the AI drafted the video ("" for a video made by hand): shown
	// on the video page, read-only.
	Topic string `json:"topic"`
	// Mode: the format the draft was written in ("" for a video made by hand).
	Mode string `json:"mode"`
	// Voiceover: the narration is read by an unseen narrator inside the clip (an explainer on Gemini Omni).
	Voiceover bool `json:"voiceover"`
	// ProductID is the catalog product the video is about ("" = none): its pictures go along as references to a
	// model that takes them (Gemini Omni), and a review draft is written about it.
	ProductID string `json:"productId"`
	// ThumbImageID is the starting picture of shot 1 (GET /images/{id}), "" when it has none
	// (or only a pasted link). Filled in the list only.
	ThumbImageID string `json:"thumbImageId"`
	CreatedAt    string `json:"createdAt"`
	UpdatedAt    string `json:"updatedAt"`
}

// attemptDTO is the newest attempt at a shot (a row of generations).
type attemptDTO struct {
	ID        string `json:"id"`
	Status    string `json:"status"` // pending | succeeded | failed
	Output    string `json:"output"` // the clip URL once succeeded
	Error     string `json:"error"`
	Seconds   int    `json:"seconds"`
	CreatedAt string `json:"createdAt"`
	// Talking: this clip was made by a lip-sync model, so it carries the voice-over IN SYNC with the
	// mouth and must be played with its own sound (never with the shot's separate voice-over).
	Talking bool `json:"talking"`

	// The stored copy (see clipstore): the route that serves it while it exists, when it expires, and
	// whether it already has. The screen plays StoredURL first, else Output.
	StoredURL     string `json:"storedUrl"`
	StoredUntil   string `json:"storedUntil"`
	StoredExpired bool   `json:"storedExpired"`
}

type shotDTO struct {
	ID       string `json:"id"`
	VideoID  string `json:"videoId"`
	Position int    `json:"position"`
	Prompt   string `json:"prompt"`
	// PicturePrompt is what the starting picture should show (for Make with AI).
	PicturePrompt string `json:"picturePrompt"`
	// EndPicturePrompt: what changes by the end picture (only a pose or position).
	EndPicturePrompt string `json:"endPicturePrompt"`
	// The Thai versions of the three prompts: what the owner reads and edits. The
	// English ones above are what the models receive.
	PromptTh           string `json:"promptTh"`
	PicturePromptTh    string `json:"picturePromptTh"`
	EndPicturePromptTh string `json:"endPicturePromptTh"`
	// NarrationTh is what the narrator says over the shot, in Thai; Voice is the
	// voice-over made from it (nil when none has been made).
	NarrationTh string    `json:"narrationTh"`
	Voice       *voiceDTO `json:"voice"`
	Seconds     int       `json:"seconds"`
	ImageURL    string    `json:"imageUrl"`
	ImageID     string    `json:"imageId"`
	// EndImageID is the picture the clip should end on, "" if none.
	EndImageID string `json:"endImageId"`
	// Approved: the owner OKed this plan on the storyboard, so it may be made in
	// bulk. Changing the plan clears it.
	Approved bool `json:"approved"`
	// SceneID is the place this shot happens in (a video_scenes id); "" = the video's own scene.
	SceneID string `json:"sceneId"`
	// LipsyncModel: "" for an ordinary clip; a lip-sync model key (studio/lipsync.go) for a
	// TALKING shot, made from its picture and voice-over, as long as the voice-over.
	LipsyncModel string `json:"lipsyncModel"`
	// CastIDs: who is in the shot (ids of the video's cast); null = the whole cast, [] = nobody.
	CastIDs []string `json:"castIds"`
	// ClipRefs: what an Omni clip is given besides its first frame: auto | frame | refs.
	ClipRefs string `json:"clipRefs"`
	// Beats: the shot told as ordered beats (a cut between them, Kling 4.0); [] for an ordinary shot.
	// While it has beats, Seconds and Prompt are the beats added up and joined.
	Beats []beat `json:"beats"`
	// Latest is the newest attempt, nil if the shot has never been generated;
	// Attempts counts all of them (each was paid for).
	Latest   *attemptDTO `json:"latest"`
	Attempts int         `json:"attempts"`
	// Take is the clip to USE for this shot: the attempt the owner chose, else the
	// newest successful one; nil while none has succeeded. TakeChosen says which.
	Take       *attemptDTO `json:"take"`
	TakeChosen bool        `json:"takeChosen"`
}

func toVideoDTO(v sqlc.Video, shotCount, totalSeconds int) videoDTO {
	return videoDTO{
		ID:           pgconv.UUIDString(v.ID),
		ProfileID:    pgconv.UUIDString(v.ProfileID),
		Title:        v.Title,
		Scene:        v.Scene,
		SceneTh:      v.SceneTh,
		SceneSound:   v.SceneSound,
		SceneSoundTh: v.SceneSoundTh,
		Music:        v.Music,
		VideoModel:   v.VideoModel,
		VideoAudio:   v.VideoAudio,
		Aspect:       v.Aspect,
		Camera:       v.Camera,
		Topic:        v.Topic,
		Mode:         v.Mode,
		Voiceover:    v.Voiceover,
		ProductID:    optUUIDString(v.ProductID),
		ShotCount:    shotCount,
		TotalSeconds: totalSeconds,
		CreatedAt:    pgconv.TimeString(v.CreatedAt),
		UpdatedAt:    pgconv.TimeString(v.UpdatedAt),
	}
}

func toShotDTO(s sqlc.VideoShot, latest *sqlc.ListShotLatestGenerationsRow, take *sqlc.ListShotTakesRow, audio *sqlc.ListShotAudioMetaRow) shotDTO {
	d := shotDTO{
		ID:                 pgconv.UUIDString(s.ID),
		VideoID:            pgconv.UUIDString(s.VideoID),
		Position:           int(s.Position),
		Prompt:             s.Prompt,
		PicturePrompt:      s.PicturePrompt,
		EndPicturePrompt:   s.EndPicturePrompt,
		PromptTh:           s.PromptTh,
		PicturePromptTh:    s.PicturePromptTh,
		EndPicturePromptTh: s.EndPicturePromptTh,
		NarrationTh:        s.NarrationTh,
		Voice:              toVoiceDTO(s, audio),
		Seconds:            int(s.Seconds),
		ImageURL:           s.ImageUrl,
		ImageID:            pgconv.UUIDString(s.ImageID),
		EndImageID:         pgconv.UUIDString(s.EndImageID),
		Approved:           s.Approved,
		LipsyncModel:       s.LipsyncModel,
		CastIDs:            castIDStrings(s.CastIds),
		ClipRefs:           s.ClipRefs,
		Beats:              beatsOrEmpty(s.Beats),
		SceneID:            sceneIDString(s.SceneID),
	}
	if latest != nil {
		d.Attempts = int(latest.Attempts)
		d.Latest = &attemptDTO{
			ID:        pgconv.UUIDString(latest.ID),
			Status:    latest.Status,
			Output:    latest.Output,
			Error:     latest.Error,
			Seconds:   int(latest.Seconds),
			CreatedAt: pgconv.TimeString(latest.CreatedAt),
			Talking:   playsOwnSound(latest.VideoModel),
		}
		d.Latest.StoredURL, d.Latest.StoredUntil, d.Latest.StoredExpired = clipstore.Info(d.Latest.ID, latest.StoredPath, latest.StoredUntil)
	}
	if take != nil {
		d.TakeChosen = take.Chosen
		d.Take = &attemptDTO{
			ID:        pgconv.UUIDString(take.ID),
			Status:    take.Status,
			Output:    take.Output,
			Error:     take.Error,
			Seconds:   int(take.Seconds),
			CreatedAt: pgconv.TimeString(take.CreatedAt),
			Talking:   playsOwnSound(take.VideoModel),
		}
		d.Take.StoredURL, d.Take.StoredUntil, d.Take.StoredExpired = clipstore.Info(d.Take.ID, take.StoredPath, take.StoredUntil)
	}
	return d
}

// sceneIDString is a shot's scene id as text, "" for none.
func sceneIDString(id pgtype.UUID) string {
	if !id.Valid {
		return ""
	}
	return pgconv.UUIDString(id)
}

// beatsOrEmpty is the shot's beats for the screen: always a list ([] when it has none).
func beatsOrEmpty(raw []byte) []beat {
	if bs := parseBeats(raw); bs != nil {
		return bs
	}
	return []beat{}
}

// playsOwnSound: the clip carries its own speech in sync with the mouth (a lip-sync model, or a model that
// speaks lines itself such as Gemini Omni), so it is played with its own sound and never with a separate voice-over.
func playsOwnSound(videoModel string) bool {
	return studio.ValidLipsync(videoModel) || studio.ModelFor(videoModel).SpokenLines
}

// optUUIDString is a UUID as text, "" when it is NULL.
func optUUIDString(id pgtype.UUID) string {
	if !id.Valid {
		return ""
	}
	return pgconv.UUIDString(id)
}

// castIDStrings: nil stays nil (JSON null = the whole cast), a list becomes strings ([] stays []).
func castIDStrings(ids []pgtype.UUID) []string {
	if ids == nil {
		return nil
	}
	out := make([]string, len(ids))
	for i, id := range ids {
		out[i] = pgconv.UUIDString(id)
	}
	return out
}
