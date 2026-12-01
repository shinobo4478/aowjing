package server

import (
	"context"
	"encoding/json"
	"math"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/shinobo4478/aowjing/backend/internal/generate"
	"github.com/shinobo4478/aowjing/backend/internal/studio"
)

// pricingModel is one video model as the screen needs it: which lengths it
// takes and what a second costs. A price that is not known is left out (null),
// and the screen says so rather than guessing; the screen multiplies by the
// clip's length.
type pricingModel struct {
	Key            string `json:"key"`
	Label          string `json:"label"`
	Seconds        []int  `json:"seconds"`
	DefaultSeconds int    `json:"defaultSeconds"`
	// USD per second of a silent clip / a clip with sound; null = not known.
	USDPerSecond      *float64 `json:"usdPerSecond"`
	USDPerSecondAudio *float64 `json:"usdPerSecondAudio"`
	// ConfirmedSilent / ConfirmedAudio: a real bill matched that price.
	// Otherwise it is fal's list price.
	ConfirmedSilent bool `json:"confirmedSilent"`
	ConfirmedAudio  bool `json:"confirmedAudio"`
	// LiveUSDPerSecond is what fal's pricing API lists for the model right now:
	// ONE number per endpoint, the top of its range (the price with sound), so it
	// is a ceiling for a silent clip. null = fal could not be asked (no key, or
	// it did not answer).
	LiveUSDPerSecond *float64 `json:"liveUsdPerSecond"`
	// PriceChanged: the live price differs from the one in our table (the one
	// with sound, which is what the live number is). The estimate on screen may
	// then be wrong, and the screen says so.
	PriceChanged bool `json:"priceChanged"`
	// SupportsText: a clip can be made from a prompt alone. EndPicture: a clip
	// can be given an end picture.
	SupportsText bool `json:"supportsText"`
	EndPicture   bool `json:"endPicture"`
	// Resolution is the one the app asks for ("" = the model has no such field).
	Resolution string `json:"resolution"`
	// SoundFixedOn: the model always makes sound and cannot be told not to (Kling 4.0); the screen
	// shows the sound as on and says it cannot be switched off.
	SoundFixedOn bool `json:"soundFixedOn"`
	// MultiPrompt: a clip can hold several beats with a cut between them (Kling 4.0).
	MultiPrompt bool `json:"multiPrompt"`
	// MaxBeats and MinBeatSeconds: how many beats a clip may hold and how short a beat may be (0 = cannot cut).
	MaxBeats       int `json:"maxBeats"`
	MinBeatSeconds int `json:"minBeatSeconds"`
	// AspectRatios: the frame shapes the model can be told to make (best first); empty: it follows the
	// starting picture's shape.
	AspectRatios []string `json:"aspectRatios"`
	// Provider: who makes it (fal or google). ReferenceImages: pictures of the
	// characters and product it can be given besides the first frame. SpokenLines: a beat may carry a line the
	// person says.
	Provider        string `json:"provider"`
	ReferenceImages int  `json:"referenceImages"`
	SpokenLines     bool `json:"spokenLines"`
}

func known(v float64) *float64 {
	if v > 0 {
		return &v
	}
	return nil
}

// livePrices asks fal what each model costs and remembers the answer, so the
// screen's price check does not call fal on every page load.
type livePrices struct {
	mu     sync.Mutex
	at     time.Time
	ok     bool
	prices map[string]float64 // fal endpoint id -> USD per second
	key    string             // the API key it was fetched with
}

const (
	livePricesFor     = 10 * time.Minute
	livePricesRetry   = 1 * time.Minute // after a failure, do not hammer fal
	livePricesWaitFor = 6 * time.Second
)

// modelEndpoints lists every fal endpoint a model uses.
func modelEndpoints(m studio.VideoModel) []string {
	if m.MadeBy() != studio.ProviderFal {
		return nil // not a fal endpoint: nothing to ask fal's pricing API
	}
	var out []string
	for _, id := range []string{m.TextModel, m.ImageModel, m.FirstLastModel} {
		if id != "" {
			out = append(out, id)
		}
	}
	return out
}

func (s *Server) livePrices(ctx context.Context) map[string]float64 {
	key, err := s.q.GetSetting(ctx, "falApiKey")
	key = strings.TrimSpace(key)
	if err != nil || key == "" {
		return nil
	}
	lp := &s.live
	lp.mu.Lock()
	defer lp.mu.Unlock()
	age := time.Since(lp.at)
	if lp.key == key && ((lp.ok && age < livePricesFor) || (!lp.ok && age < livePricesRetry)) {
		return lp.prices
	}

	var ids []string
	for _, m := range studio.Models() {
		ids = append(ids, modelEndpoints(m)...)
	}
	ctx, cancel := context.WithTimeout(ctx, livePricesWaitFor)
	defer cancel()
	prices, err := generate.NewFalAccount(key).ModelPrices(ctx, ids)
	lp.at, lp.key, lp.ok = time.Now(), key, err == nil
	if err != nil {
		lp.prices = nil
	} else {
		lp.prices = prices
	}
	return lp.prices
}

// liveFor is the top live price among a model's endpoints (0 = not known).
func liveFor(m studio.VideoModel, prices map[string]float64) float64 {
	top := 0.0
	for _, id := range modelEndpoints(m) {
		top = math.Max(top, prices[id])
	}
	return top
}

// changed reports whether fal's live price differs from ours by more than
// rounding. Our table holds the price with sound, which is what fal lists.
func changed(m studio.VideoModel, live float64) bool {
	return live > 0 && m.USDPerSecondAudio > 0 && math.Abs(live-m.USDPerSecondAudio) > 0.0005
}

// handleStudioPricing tells the screen what each video model takes and costs,
// so the confirmation before spending shows a number from one place (the model
// registry) instead of a copy in the frontend. It also asks fal what the models
// cost today, so a price rise shows up before a clip is paid for, not after.
func (s *Server) handleStudioPricing(w http.ResponseWriter, r *http.Request) {
	live := s.livePrices(r.Context())
	out := []pricingModel{}
	for _, m := range studio.Models() {
		lv := liveFor(m, live)
		if m.NoLiveCompare {
			lv = 0 // fal's one live number is not comparable for this model (see VideoModel.NoLiveCompare)
		}
		out = append(out, pricingModel{
			Key: string(m.Key), Label: m.Label,
			Seconds: m.Seconds, DefaultSeconds: m.DefaultSeconds,
			USDPerSecond: known(m.USDPerSecond), USDPerSecondAudio: known(m.USDPerSecondAudio),
			ConfirmedSilent: m.ConfirmedSilent, ConfirmedAudio: m.ConfirmedAudio,
			LiveUSDPerSecond: known(lv), PriceChanged: changed(m, lv),
			SupportsText: m.SupportsText(), EndPicture: m.EndPicture,
			Resolution: m.Resolution, SoundFixedOn: m.SoundFixedOn, MultiPrompt: m.MultiPrompt, AspectRatios: nonNil(m.AspectRatios),
			Provider: m.MadeBy(), ReferenceImages: m.ReferenceImages, SpokenLines: m.SpokenLines,
		})
		out[len(out)-1].MaxBeats, out[len(out)-1].MinBeatSeconds = m.BeatLimits()
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"models": out, "lipsync": lipsyncPricing(), "aspects": aspectList()})
}

// pricingLipsync is one lip-sync (talking shot) model as the screen needs it. The clip is as
// long as the shot's voice-over, so the screen multiplies the price per second by the audio.
type pricingLipsync struct {
	Key        string  `json:"key"`
	Label      string  `json:"label"`
	Resolution string  `json:"resolution"`
	USDPerSec  float64 `json:"usdPerSecond"`
	// TakesPrompt: the model accepts a text prompt (the shot's motion prompt is sent).
	TakesPrompt bool `json:"takesPrompt"`
	// LeadInMs is the silence put before the voice-over (the clip is longer by about this much, and so is
	// its price); MaxSeconds the longest clip a talking shot takes.
	LeadInMs int `json:"leadInMs"`
	// MaxSeconds is the longest voice-over a talking shot takes.
	MaxSeconds int `json:"maxSeconds"`
}

func lipsyncPricing() []pricingLipsync {
	out := []pricingLipsync{}
	for _, m := range studio.LipsyncModels() {
		out = append(out, pricingLipsync{
			Key: string(m.Key), Label: m.Label, Resolution: m.Resolution,
			USDPerSec: m.USDPerSecond, TakesPrompt: m.TakesPrompt, MaxSeconds: studio.LipsyncMaxSeconds,
			LeadInMs: studio.LipsyncLeadInMs,
		})
	}
	return out
}

// nonNil makes a nil list an empty JSON array ([]), not null, for the screen.
func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

// aspectList is the frame shapes a video can have, for the screen's choice.
func aspectList() []map[string]any {
	out := []map[string]any{}
	for _, a := range studio.Aspects() {
		out = append(out, map[string]any{"key": a.Key, "label": a.Label, "w": a.W, "h": a.H})
	}
	return out
}
