package studio

import "slices"

// An Aspect is the shape of the frame of a video: chosen when the video is made and applied to
// everything made for it (the pictures, and the clips of the models that can be told a shape).
// Models that cannot (Kling, Fabric, OmniHuman) follow the starting picture, so the pictures are cut to
// the exact shape: then every clip of the video lands on the same shape, whichever model made it.
type Aspect struct {
	Key  string // "9:16"
	W, H int
	// Label is what the screen shows.
	Label string
}

// DefaultAspect is the shape of a video made without choosing one (vertical, for Shorts and Reels), and of
// every picture made outside a video.
const DefaultAspect = "9:16"

var aspects = []Aspect{
	{"9:16", 9, 16, "แนวตั้ง 9:16 (Shorts, Reels, TikTok)"},
	{"16:9", 16, 9, "แนวนอน 16:9 (YouTube)"},
	{"1:1", 1, 1, "จัตุรัส 1:1"},
	{"3:4", 3, 4, "แนวตั้ง 3:4"},
	{"4:3", 4, 3, "แนวนอน 4:3"},
}

// Aspects lists the shapes a video can have, in display order. The slice is a copy.
func Aspects() []Aspect { return append([]Aspect(nil), aspects...) }

// AspectFor finds a shape by key.
func AspectFor(key string) (Aspect, bool) {
	for _, a := range aspects {
		if a.Key == key {
			return a, true
		}
	}
	return Aspect{}, false
}

// ValidAspect reports whether key names a shape a video can have.
func ValidAspect(key string) bool {
	_, ok := AspectFor(key)
	return ok
}

// TakesAspect reports whether the model can make a clip of this shape. A model with no list of its own
// follows the starting picture, so it takes any (the pictures are made in the shape); one with a list (Veo:
// 9:16 and 16:9) takes only those.
func (m VideoModel) TakesAspect(key string) bool {
	return len(m.AspectRatios) == 0 || slices.Contains(m.AspectRatios, key)
}

// AspectFor returns the shape to ask this model for: the video's when the model takes it, else its first.
// "" when the model has no list (it follows the picture).
func (m VideoModel) AspectFor(key string) string {
	switch {
	case len(m.AspectRatios) == 0:
		return ""
	case m.TakesAspect(key):
		return key
	}
	return m.AspectRatios[0]
}
