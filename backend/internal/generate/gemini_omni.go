package generate

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"
	"time"
)

// GeminiOmniGenerator makes a clip on Google's Gemini API (model gemini-omni-1.2-flash, the
// Interactions endpoint). Shape tried by script on 2026-12-01 (see CLAUDE.md "PoC of Gemini Omni"):
//
//	POST {base}/v1beta/interactions   header x-goog-api-key
//	{model, background: true, input: [image parts..., text part],
//	 response_format: {type: "video", aspect_ratio, duration: "10s", resolution: "720p"}}
//
// The answer is {id, status: "in_progress"}; poll GET {base}/v1beta/interactions/{id} until
// "completed". The video is base64 inside steps[].content[] (type "video"), so there is no link: the
// bytes go back in Result.Data and the runner keeps them in the clip store. Images have no role field:
// the text says "image 1 is the first frame; images 2-4 are Soju".
type GeminiOmniGenerator struct {
	apiKey string
	spec   OmniSpec
	base   string // "" = Google's host; tests point it elsewhere
	http   *http.Client
	every  time.Duration
}

// OmniSpec is what the registry decides for one clip.
type OmniSpec struct {
	Model       string // "gemini-omni-1.2-flash"
	AspectRatio string // "9:16" or "16:9"
	Resolution  string // "720p"
	// BaseURL is Google's host; "" = the real one (tests point it at a fake).
	BaseURL string
}

const (
	omniBase     = "https://generativelanguage.googleapis.com"
	omniMaxWait  = 20 * time.Minute
	omniPollEach = 5 * time.Second
	// omniTokensPerSecond720 is the video output tokens Google counts per second of 720p (measured on the PoC).
	omniTokensPerSecond720 = 5792
	omniOutUSDPerMTok      = 12.0
	omniInUSDPerMTok       = 1.5
	// maxFetchedImage bounds a picture downloaded from a pasted link.
	maxFetchedImage = 20 << 20
)

var errNoGeminiKey = errors.New("the Google (Gemini) API key is not set — add it on the Settings screen")

func NewGeminiOmniGenerator(apiKey string, spec OmniSpec) *GeminiOmniGenerator {
	return &GeminiOmniGenerator{apiKey: strings.TrimSpace(apiKey), spec: spec, base: spec.BaseURL, http: &http.Client{Timeout: 3 * time.Minute}, every: omniPollEach}
}

// OmniMaxSecondsWithReferences is the longest clip sent together with reference pictures: a 14 s clip with one
// reference was refused, the same clip without it was made (see Generate).
const OmniMaxSecondsWithReferences = 10

func (g *GeminiOmniGenerator) Name() string { return "gemini" }

func (g *GeminiOmniGenerator) host() string {
	if g.base != "" {
		return g.base
	}
	return omniBase
}

// Generate sends the clip request and waits for it. A failure after the job was accepted still carries
// the request id (Google may bill it).
func (g *GeminiOmniGenerator) Generate(ctx context.Context, req Request) (Result, error) {
	if g.apiKey == "" {
		return Result{}, errNoGeminiKey
	}
	seconds := req.Seconds
	if seconds <= 0 {
		seconds = 10
	}
	// Seen on the owner's Voyager clip (2026-12-02): the same 14 s shot was refused with INVALID_ARGUMENT when one
	// reference picture went along with the first frame, and was made with the first frame alone. Google's docs say
	// two pictures over 10 s are refused as a first/last-frame pair and that the model guesses each picture's role
	// from the prompt, so a longer clip is not sent with references: say so before asking.
	// A forced mode (the "task" experiment) is the way to try longer clips with references, so it is not cut here.
	if len(req.References) > 0 && seconds > OmniMaxSecondsWithReferences && req.Task == "" {
		return Result{}, fmt.Errorf("Gemini Omni refuses a clip over %d s when the shot also has reference pictures (a cast member or the product): it answered INVALID_ARGUMENT. Shorten the shot to %d s, or set who is in the shot (ใครอยู่ในช็อต) to nobody", OmniMaxSecondsWithReferences, OmniMaxSecondsWithReferences)
	}
	var first Reference
	if req.NoFirstFrame {
		if len(req.References) == 0 {
			return Result{}, errors.New("The references-only mode needs at least one cast member (or the product) in the shot: nothing would be sent")
		}
	} else {
		var err error
		if first, err = g.firstFrame(ctx, req.ImageURL); err != nil {
			return Result{}, err
		}
	}
	body := omniRequestBody(g.spec, req, first, seconds)

	id, err := g.submit(ctx, body)
	if err != nil {
		return Result{}, err
	}
	res := Result{Provider: g.Name(), Model: g.spec.Model, Kind: "video", RequestID: id}

	deadline := time.Now().Add(omniMaxWait)
	for {
		select {
		case <-ctx.Done():
			return res, ctx.Err()
		case <-time.After(g.every):
		}
		done, data, usage, err := g.poll(ctx, id)
		if err != nil {
			return res, err
		}
		if done {
			res.Data = data
			res.CostUSD = omniCost(usage, seconds)
			return res, nil
		}
		if time.Now().After(deadline) {
			return res, errors.New("Gemini did not finish the clip within 20 minutes")
		}
	}
}

// firstFrame returns the starting picture as image bytes: a stored picture arrives as a data URI, a
// pasted link is downloaded here (Google takes inline data only in this shape).
func (g *GeminiOmniGenerator) firstFrame(ctx context.Context, raw string) (Reference, error) {
	if raw == "" {
		return Reference{}, errors.New("Gemini Omni needs the shot's starting picture")
	}
	if strings.HasPrefix(raw, "data:") {
		mime, data, err := parseDataURI(raw)
		if err != nil {
			return Reference{}, err
		}
		return Reference{Data: data, Mime: mime}, nil
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, raw, nil)
	if err != nil {
		return Reference{}, err
	}
	resp, err := g.http.Do(req)
	if err != nil {
		return Reference{}, fmt.Errorf("could not download the starting picture: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return Reference{}, fmt.Errorf("the starting picture link answered %s", resp.Status)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxFetchedImage))
	if err != nil {
		return Reference{}, err
	}
	mime := resp.Header.Get("Content-Type")
	if i := strings.Index(mime, ";"); i >= 0 {
		mime = mime[:i]
	}
	if !strings.HasPrefix(mime, "image/") {
		mime = "image/jpeg"
	}
	return Reference{Data: data, Mime: mime}, nil
}

func parseDataURI(s string) (mime string, data []byte, err error) {
	head, payload, ok := strings.Cut(strings.TrimPrefix(s, "data:"), ",")
	if !ok || !strings.HasSuffix(head, ";base64") {
		return "", nil, errors.New("the starting picture is not a base64 data URI")
	}
	data, err = base64.StdEncoding.DecodeString(payload)
	if err != nil {
		return "", nil, fmt.Errorf("the starting picture could not be read: %w", err)
	}
	return strings.TrimSuffix(head, ";base64"), data, nil
}

// omniRequestBody builds the JSON body: the first frame, the references, then ONE text part.
func omniRequestBody(spec OmniSpec, req Request, first Reference, seconds int) map[string]any {
	var input []any
	if !req.NoFirstFrame {
		input = append(input, omniImagePart(first))
	}
	for _, r := range req.References {
		input = append(input, omniImagePart(r))
	}
	input = append(input, map[string]any{"type": "text", "text": OmniPrompt(req)})
	rf := map[string]any{"type": "video", "duration": fmt.Sprintf("%ds", seconds)}
	if spec.AspectRatio != "" {
		rf["aspect_ratio"] = spec.AspectRatio
	}
	if spec.Resolution != "" {
		rf["resolution"] = spec.Resolution
	}
	body := map[string]any{"model": spec.Model, "background": true, "input": input, "response_format": rf}
	if req.Task != "" {
		body["generation_config"] = map[string]any{"video_config": map[string]any{"task": req.Task}}
	}
	return body
}

func omniImagePart(r Reference) map[string]any {
	return map[string]any{"type": "image", "data": base64.StdEncoding.EncodeToString(r.Data), "mime_type": r.Mime}
}

// OmniPrompt writes the one text part. First it names the pictures (image 1 is the first frame; the next
// ones are the characters and the product, each with its label: the model has no role field), then the
// action. A shot told as beats becomes timecodes ("[0-3s] ... [3-7s] ..."), each beat with the line spoken
// in it; the model cuts between them by itself, so the prompt asks for no cut INSIDE a beat.
func OmniPrompt(req Request) string {
	var b strings.Builder
	n := 2
	if req.NoFirstFrame {
		// No first frame: the pictures only say how the subjects look, the opening scene is told in words.
		n = 1
		if o := strings.TrimSpace(req.Opening); o != "" {
			fmt.Fprintf(&b, "The clip opens on this scene: %s", o)
			if !strings.HasSuffix(o, ".") {
				b.WriteString(".")
			}
		}
	} else {
		b.WriteString("Image 1 is the first frame of the clip.")
	}
	// References that share a label are one subject (several pictures of the same character).
	for i := 0; i < len(req.References); {
		j := i
		for j < len(req.References) && req.References[j].Label == req.References[i].Label {
			j++
		}
		label := req.References[i].Label
		if j-i == 1 {
			fmt.Fprintf(&b, " Image %d shows %s.", n, label)
		} else {
			fmt.Fprintf(&b, " Images %d-%d show %s.", n, n+(j-i)-1, label)
		}
		n += j - i
		i = j
	}
	if len(req.References) > 0 {
		b.WriteString(" Keep each of them looking exactly like its picture(s).")
		if req.NoFirstFrame {
			b.WriteString(" Use the pictures only for how these subjects look, never for their background.")
		}
	}
	b.WriteString("\n\n")

	if len(req.Beats) > 0 {
		t := 0
		for i, bt := range req.Beats {
			if i > 0 {
				b.WriteString("\n")
			}
			fmt.Fprintf(&b, "[%d-%ds] %s", t, t+bt.Seconds, strings.TrimSpace(bt.Prompt))
			if say := strings.TrimSpace(bt.Say); say != "" {
				fmt.Fprintf(&b, " The person says in Thai: \"%s\"", say)
			}
			t += bt.Seconds
		}
		b.WriteString("\n\nHard cut between the timed parts; no cut inside a part.")
		if say := strings.TrimSpace(req.Say); say != "" && req.Voiceover {
			b.WriteString(" " + omniVoiceover(say, true))
		}
		b.WriteString("\n\n" + OmniSound(req))
		return b.String()
	}
	b.WriteString(strings.TrimSpace(req.Prompt))
	if say := strings.TrimSpace(req.Say); say != "" {
		if req.Voiceover {
			// No one on screen speaks: a calm narrator's voice reads the line over the pictures.
			b.WriteString(" " + omniVoiceover(say, false))
		} else {
			fmt.Fprintf(&b, " The person says in Thai: \"%s\"", say)
		}
	}
	b.WriteString("\n\n" + OmniSound(req))
	return b.String()
}

// omniVoiceover is the sentence that has an unseen narrator read the video's narration over the clip. Told only
// "reads this", Omni filled the time left after a short narration with more speech of its own (the owner heard an
// unclear "คำตอบ…" that was not in the text, 2026-12-03), so it is told to say the quoted words once, add nothing,
// and leave only the background sound when the words are done.
func omniVoiceover(say string, wholeClip bool) string {
	where := ""
	if wholeClip {
		where = " across the whole clip"
	}
	return fmt.Sprintf("An unseen narrator reads this in Thai as a calm voice-over%s; no person on screen speaks or moves their lips: \"%s\" "+
		"The narrator says exactly these words once, in this order, and nothing else: no other words, no repeated words, no added sentence. "+
		"When the words are finished, no one speaks again; only the background sound continues to the end of the clip.", where, say)
}

// OmniSound is the last paragraph of every Omni prompt: what the clip should sound like. Omni always makes sound and,
// told nothing, picks its own music and ambience for each clip, so the shots of one video sounded different. The
// same sentence for every shot of a place (Request.Sound) keeps them alike; music is left out unless asked for (it
// cannot be taken out of the clip afterwards, and the editor lays one track over the whole video).
func OmniSound(req Request) string {
	var b strings.Builder
	b.WriteString("Sound: ")
	sound := strings.TrimSpace(req.Sound)
	switch {
	case sound != "":
		b.WriteString(strings.TrimRight(sound, ". "))
		b.WriteString(". Keep this ambience steady for the whole clip.")
	case req.Voiceover:
		b.WriteString("apart from the narrator's voice, only a faint, quiet room tone.")
	default:
		b.WriteString("only the natural sounds of what is seen, kept quiet and steady.")
	}
	if req.Music {
		b.WriteString(" Soft background music that fits the mood, always quieter than the voices.")
	} else {
		b.WriteString(" No music and no sound effects that are not part of the scene.")
	}
	return b.String()
}

func (g *GeminiOmniGenerator) newRequest(ctx context.Context, method, path string, body []byte) (*http.Request, error) {
	var rd io.Reader
	if body != nil {
		rd = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, g.host()+path, rd)
	if err != nil {
		return nil, err
	}
	req.Header.Set("x-goog-api-key", g.apiKey)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	return req, nil
}

func (g *GeminiOmniGenerator) submit(ctx context.Context, input map[string]any) (string, error) {
	body, err := json.Marshal(input)
	if err != nil {
		return "", err
	}
	req, err := g.newRequest(ctx, http.MethodPost, "/v1beta/interactions", body)
	if err != nil {
		return "", err
	}
	raw, status, err := g.do(req)
	if err != nil {
		return "", err
	}
	if status/100 != 2 {
		return "", omniError(status, raw)
	}
	var out struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(raw, &out); err != nil || out.ID == "" {
		return "", errors.New("Gemini accepted the request but sent no id")
	}
	return out.ID, nil
}

type omniAnswer struct {
	Status string          `json:"status"`
	Error  json.RawMessage `json:"error"`
	// Errors: Google also answers a failed interaction with a list, e.g. [{"message": ..., "code": "INVALID_ARGUMENT"}].
	Errors []struct {
		Message string `json:"message"`
		Code    string `json:"code"`
	} `json:"errors"`
	Steps []struct {
		Content []struct {
			Type string `json:"type"`
			Data string `json:"data"`
			Text string `json:"text"`
		} `json:"content"`
	} `json:"steps"`
	Usage map[string]any `json:"usage"`
}

// poll reads the interaction once: done with the clip bytes, or not yet.
func (g *GeminiOmniGenerator) poll(ctx context.Context, id string) (done bool, data []byte, usage map[string]any, err error) {
	req, err := g.newRequest(ctx, http.MethodGet, "/v1beta/interactions/"+id, nil)
	if err != nil {
		return false, nil, nil, err
	}
	raw, status, err := g.do(req)
	if err != nil {
		return false, nil, nil, err
	}
	if status/100 != 2 {
		return false, nil, nil, omniError(status, raw)
	}
	var a omniAnswer
	if err := json.Unmarshal(raw, &a); err != nil {
		return false, nil, nil, errors.New("Gemini sent an answer that could not be read")
	}
	switch strings.ToLower(a.Status) {
	case "completed":
		for _, s := range a.Steps {
			for _, c := range s.Content {
				if c.Type == "video" && c.Data != "" {
					b, err := base64.StdEncoding.DecodeString(c.Data)
					if err != nil || len(b) == 0 {
						return false, nil, nil, errors.New("Gemini sent a video that could not be decoded")
					}
					return true, b, a.Usage, nil
				}
			}
		}
		// Finished with no video: usually a refusal; say what text came back.
		for _, s := range a.Steps {
			for _, c := range s.Content {
				if c.Type == "text" && strings.TrimSpace(c.Text) != "" {
					return false, nil, nil, fmt.Errorf("Gemini made no video: %s", strings.TrimSpace(c.Text))
				}
			}
		}
		return false, nil, nil, errors.New("Gemini finished but sent no video (the request may have been blocked)")
	case "failed", "cancelled", "canceled", "incomplete":
		msg := string(a.Error)
		if m := errMessage(a.Error); m != "" {
			msg = m
		}
		if (msg == "" || msg == "null") && len(a.Errors) > 0 {
			parts := make([]string, 0, len(a.Errors))
			for _, e := range a.Errors {
				parts = append(parts, strings.TrimSpace(e.Code+" "+e.Message))
			}
			msg = strings.Join(parts, "; ")
		}
		// No reason at all: keep what Google did send, trimmed.
		if msg == "" || msg == "null" {
			msg = shortBody(raw)
		}
		log.Printf("omni: interaction %s ended %s: %s", id, a.Status, shortBody(raw))
		return false, nil, nil, fmt.Errorf("Gemini could not make the clip (%s)%s", a.Status, suffix(msg))
	}
	return false, nil, nil, nil // in_progress / requires_action / queued: keep waiting
}

// dropData replaces every "data" string (the pictures Google echoes back) by its length.
func dropData(v any) any {
	switch x := v.(type) {
	case map[string]any:
		for k, e := range x {
			if s, ok := e.(string); ok && k == "data" {
				x[k] = fmt.Sprintf("<%d chars>", len(s))
			} else {
				x[k] = dropData(e)
			}
		}
		return x
	case []any:
		for i, e := range x {
			x[i] = dropData(e)
		}
		return x
	}
	return v
}

// shortBody is a reply body cut to a size fit for a log line or an error message.
func shortBody(raw []byte) string {
	var v any
	if json.Unmarshal(raw, &v) == nil {
		v = dropData(v)
		if b, err := json.Marshal(v); err == nil {
			raw = b
		}
	}
	s := strings.Join(strings.Fields(string(raw)), " ")
	if len(s) > 700 {
		s = s[:700] + "…"
	}
	return s
}

func suffix(s string) string {
	if s == "" || s == "null" {
		return ""
	}
	return ": " + s
}

func errMessage(raw json.RawMessage) string {
	var e struct {
		Message string `json:"message"`
	}
	if json.Unmarshal(raw, &e) == nil {
		return e.Message
	}
	return ""
}

func (g *GeminiOmniGenerator) do(req *http.Request) ([]byte, int, error) {
	resp, err := g.http.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 200<<20))
	return raw, resp.StatusCode, err
}

// omniError turns Google's error reply into a plain sentence.
func omniError(status int, raw []byte) error {
	var e struct {
		Error struct {
			Message string `json:"message"`
			Status  string `json:"status"`
		} `json:"error"`
	}
	_ = json.Unmarshal(raw, &e)
	msg := strings.TrimSpace(e.Error.Message)
	switch {
	case status == http.StatusTooManyRequests:
		return fmt.Errorf("Gemini says too many requests or the prepaid balance is used up (429)%s", suffix(msg))
	case status == http.StatusUnauthorized || status == http.StatusForbidden:
		return fmt.Errorf("Gemini refused the key (%d): check the Google key in Settings%s", status, suffix(msg))
	case status == http.StatusBadRequest:
		return fmt.Errorf("Gemini refused the request (400)%s", suffix(msg))
	}
	if msg == "" {
		return fmt.Errorf("Gemini answered HTTP %d", status)
	}
	return fmt.Errorf("Gemini answered HTTP %d: %s", status, msg)
}

// omniCost works out what the call cost from the usage block: video output tokens x $12 per million plus
// input tokens x $1.50 per million. The exact shape of `usage` was only partly recorded on the PoC, so this
// reads it loosely and falls back to 5,792 tokens per second.
func omniCost(usage map[string]any, seconds int) float64 {
	out := videoTokens(usage)
	if out <= 0 {
		out = float64(seconds * omniTokensPerSecond720)
	}
	in := 0.0
	for _, k := range []string{"total_input_tokens", "input_tokens", "prompt_token_count"} {
		if v, ok := number(usage[k]); ok {
			in = v
			break
		}
	}
	return (out*omniOutUSDPerMTok + in*omniInUSDPerMTok) / 1e6
}

// videoTokens finds the VIDEO output tokens in output_tokens_by_modality, whether it is a list of
// {modality, tokens} or a map {VIDEO: n}.
func videoTokens(usage map[string]any) float64 {
	switch v := usage["output_tokens_by_modality"].(type) {
	case map[string]any:
		for k, x := range v {
			if strings.EqualFold(k, "video") {
				if n, ok := number(x); ok {
					return n
				}
			}
		}
	case []any:
		for _, it := range v {
			m, ok := it.(map[string]any)
			if !ok {
				continue
			}
			if mod, _ := m["modality"].(string); strings.EqualFold(mod, "video") {
				for _, k := range []string{"tokens", "token_count", "count"} {
					if n, ok := number(m[k]); ok {
						return n
					}
				}
			}
		}
	}
	return 0
}

func number(v any) (float64, bool) {
	switch n := v.(type) {
	case float64:
		return n, true
	case json.Number:
		f, err := n.Float64()
		return f, err == nil
	}
	return 0, false
}
