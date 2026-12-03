package profiles

import (
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/shinobo4478/aowjing/backend/internal/database/sqlc"
	"github.com/shinobo4478/aowjing/backend/internal/pgconv"
)

// profileDTO is the JSON shape the API exposes. It is deliberately decoupled
// from sqlc.Profile: camelCase keys, plain strings for the id and timestamps,
// so the frontend's Profile type maps 1:1.
type profileDTO struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	Niche         string `json:"niche"`
	Description   string `json:"description"`
	Provider      string `json:"provider"`
	VideoStyle    string `json:"videoStyle"`
	VideoModel    string `json:"videoModel"`
	VideoAudio    bool   `json:"videoAudio"`
	LookNotes     string `json:"lookNotes"`
	NarratorVoice string `json:"narratorVoice"`
	// DefaultFormat is the kind of film the profile mostly makes (a scriptwriter mode); the Draft and
	// Workflow boxes start on it.
	DefaultFormat string `json:"defaultFormat"`
	// DefaultCamera is how the camera behaves in the clips of its videos ("gentle" or "static"): where the
	// Draft, New video and Workflow boxes start; each video chooses its own.
	DefaultCamera string `json:"defaultCamera"`
	// StoryTone and StoryPacing: how the channel tells a story (read by the script helper).
	StoryTone   string `json:"storyTone"`
	StoryPacing string `json:"storyPacing"`
	// PictureText: pictures may hold short text the prompt asks for in quotation marks (Thai allowed).
	PictureText bool `json:"pictureText"`
	// CoverImageID is the stored cover picture (GET /images/{id}), "" when none.
	CoverImageID string `json:"coverImageId"`
	// AutoCoverImageID is shown as the cover when none was uploaded: the starting picture of shot 1
	// of the profile's latest video that has one. "" when there is none (and only filled in the list).
	AutoCoverImageID string `json:"autoCoverImageId"`
	// VideoCount is how many videos the profile has (only filled in the list).
	VideoCount int    `json:"videoCount"`
	CreatedAt  string `json:"createdAt"`
	UpdatedAt  string `json:"updatedAt"`
}

func toDTO(p sqlc.Profile) profileDTO {
	return profileDTO{
		ID:            pgconv.UUIDString(p.ID),
		Name:          p.Name,
		Niche:         p.Niche,
		Description:   p.Description,
		Provider:      p.Provider,
		VideoStyle:    p.VideoStyle,
		VideoModel:    p.VideoModel,
		VideoAudio:    p.VideoAudio,
		LookNotes:     p.LookNotes,
		NarratorVoice: p.NarratorVoice,
		DefaultFormat: p.DefaultFormat,
		DefaultCamera: p.DefaultCamera,
		StoryTone:     p.StoryTone,
		PictureText:   p.PictureText,
		StoryPacing:   p.StoryPacing,
		CoverImageID:  coverID(p.CoverImageID),
		CreatedAt:     pgconv.TimeString(p.CreatedAt),
		UpdatedAt:     pgconv.TimeString(p.UpdatedAt),
	}
}

func toDTOs(ps []sqlc.Profile) []profileDTO {
	out := make([]profileDTO, len(ps))
	for i, p := range ps {
		out[i] = toDTO(p)
	}
	return out
}

// coverID is the string form of the optional cover picture id, "" when none.
func coverID(id pgtype.UUID) string {
	if !id.Valid {
		return ""
	}
	return pgconv.UUIDString(id)
}
