package scriptwriter

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/shinobo4478/aowjing/backend/internal/studio"
)

// Mode is what kind of video the owner wants drafted. It changes the story
// structure the model is told to follow; the output shape is the same.
type Mode string

const (
	// ModeGeneral is the original behaviour: a short story from a topic.
	ModeGeneral Mode = "general"
	// ModeProduct is a clip about a real product that must look like the real
	// one: hook, natural use, the message through action, a calm product shot.
	ModeProduct Mode = "product"
	// ModeFilm is a short satirical film told in visual gags (no dialogue; the
	// owner adds Thai captions in the editor).
	ModeFilm Mode = "film"
	// ModeExplainer is an educational clip with a narrator: the script is the
	// Thai narration, one idea per shot, and the pictures illustrate it. The clip
	// is silent; the narration is spoken by the profile's narrator voice later.
	ModeExplainer Mode = "explainer"
	// ModeReview is a short UGC-style product review made as ONE clip by a model that speaks (Gemini Omni): one
	// first-frame picture, two to four timed parts with a hard cut between them, a Thai line spoken in each, the
	// real product from its reference pictures.
	ModeReview Mode = "review"
	// ModeSingleTake is ONE clip told as many timed beats by a model that cuts inside a clip (Gemini Omni): any
	// story (the owner's dog and a bag of toys), one first-frame picture, the characters from reference pictures.
	ModeSingleTake Mode = "singletake"
)

// ValidMode reports whether s names a mode. The empty string is accepted and
// means ModeGeneral.
func ValidMode(s string) bool {
	switch Mode(s) {
	case "", ModeGeneral, ModeProduct, ModeFilm, ModeExplainer, ModeReview, ModeSingleTake:
		return true
	}
	return false
}

// CastNote is one member of the profile's cast as the model is told about it.
// The reference pictures themselves are not sent to the writer (it only writes
// text); the picture step sends them, and names them there.
type CastNote struct {
	Role string // hero, costar, prop, place
	Name string // as the owner typed it, often Thai
	Note string
	// Call is the member's call name, the English words every English prompt must use for it ("the older
	// sister"); "" = the role's own words (see castRules).
	Call string
}

// ProductNote is the catalog product a product video is about.
type ProductNote struct {
	Name string
	// Note is the owner's own note on the product; the only source of claims the
	// video may make about it.
	Note string
	// PriceTHB is the catalog price in whole baht (0 = not set): the only price a review may say.
	PriceTHB int
	// States are the labels of the product's pictures ("cap closed", "cap open"):
	// the only states the video may show it in.
	States []string
}

// modeRules is the structure and the do's and don'ts of a mode, appended to the
// standing system prompt. Written as rules the studio learned: the picture models
// cannot hold text, hands or fast actions, and an edit model copies the state
// of its reference.
func modeRules(m Mode) string {
	switch m {
	case ModeProduct:
		return `
FORMAT: PRODUCT VIDEO. The video is about one real product that is described under PRODUCT below. The picture models are given real photos of it, so the product on screen will look like the real one only if you follow these rules:
- Structure: shot 1 is a hook: a relatable problem or moment that a viewer recognises in one second (the product may be absent or small in it). The middle shots show the main character using the product in a natural everyday moment, and the benefit shows through ACTION, never through text or a spoken claim. The LAST shot is a calm, clear shot of the product itself (static camera, nothing else going on), and may lead back into shot 1 so the video loops.
- Refer to the product in English as "the product" plus a plain generic noun for what it is (for example "the bottle"); never use its brand or model name. Never describe how it looks (colour, shape, logo): the reference pictures fix that.
- Show the product ONLY in the states listed under PRODUCT. A shot that needs a state that is not listed must be written so that state is never needed. A shot whose action needs the product in a listed state must say that state in its picturePrompt.
- Show the product from the side or at medium distance. Never ask for a close-up of its label, logo or any writing, and never for hands that turn it around or inspect it.
- Claim nothing about the product beyond the owner's note under PRODUCT: no invented features, numbers, health claims or comparisons.
- Keep every action simple enough for an AI clip: one person, plain movements such as sitting, standing, walking a few steps, picking something up, drinking, looking, smiling.`
	case ModeFilm:
		return `
FORMAT: SHORT FILM WITH A JOKE. A short story with a dry, satirical twist, told only in pictures and action.
- Structure: SETUP (an ordinary moment that shows what the main character wants), ESCALATION (a small obstacle that gets worse), PUNCHLINE (an unexpected visual gag that turns the situation upside down), LAST BEAT (a reaction or an ironic closing image). Spread these over the shots in that order, giving the punchline the room it needs.
- No dialogue and no text: the joke must be understood from the pictures and the action alone (the owner adds captions in the editor). Deadpan humour: the main character plays it straight.
- One location, one main character and at most one other character, so every shot can look like the same film.
- The satire is aimed at behaviour or situations, never at real people, brands or groups of people; nothing harmful or demeaning.
- Keep every action simple enough for an AI clip: plain movements, one clear beat per shot.`
	case ModeExplainer:
		return explainerRules
	case ModeReview:
		return reviewRules
	case ModeSingleTake:
		return singleTakeRules
	}
	return ""
}

// explainerRules is the format of a narrated educational video. The narration is
// written first and decides the picture: one idea per shot, said in one or two
// short sentences, shown as a simple diagram-like picture. The Thai rules come
// from the first real voice-overs (ElevenLabs reads Thai well but takes its
// accent from the first words, and drifts into English sounds on Latin letters
// or digits).
const explainerRules = `
FORMAT: NARRATED EXPLAINER. An educational video with a narrator. Every shot object in the JSON has ONE MORE field, "narrationTh" (a string): the exact Thai words the narrator speaks over that shot, written to be HEARD. It has no English twin. The clip itself is silent and the narration is spoken afterwards by a Thai text-to-speech voice, so these rules matter:
- Structure: shot 1 is a hook (a question or a surprising, true fact the viewer wants answered); the middle shots each teach ONE point, in the order a learner needs them; the last shots recap in one sentence and, when the topic touches health, money or safety, add one short sentence of caution (for example to ask a professional). Do not pad: fewer, clearer points beat many.
- One idea per shot. The narration of a shot says that idea in one or two short sentences. The picture of that shot shows the same idea as a simple diagram-like drawing (a symbol, a comparison of two things, a scale, an arrow, a character doing one thing), never a scene full of detail.
- THE PICTURE ILLUSTRATES THE NARRATION, NOT THE TOPIC IN GENERAL. Before writing a shot's picture, list the concrete things and the action its narration names (for example "spacecraft", "Earth", "leaves Earth", "gravity swing past a planet"). The picture must show those very things, each as its own simple recognisable drawing, in the relationship the narration says (leaving, passing, growing, falling), so a viewer who mutes the voice still gets the point. Use the specific symbol for a named thing (Earth is a blue circle with green patches, the Sun a yellow circle with short rays, a spacecraft a small body with two side panels), never a generic stand-in such as "a planet with a ring" for Earth. Pick the picture's device from what the narration DOES: a path with an arrow for travel, a growing or shrinking shape for a change in size, a curve bending around a body for a gravity swing, two things side by side for a comparison. If the narration says where something starts or ends, that place is drawn. Never choose a symbol only because it is easy to draw.
- EVERY SHOT HAS ITS OWN STARTING PICTURE and NO END PICTURE: leave "endPicturePrompt" empty in every shot. A shot's picturePrompt is made as its own picture; it is never continued from the previous shot's picture.
- DRAW ONLY WHAT THIS SHOT'S NARRATION NAMES, AND NEVER ITS OPPOSITE. A thing that belongs to the topic but that this shot's narration does not mention stays out of the picture (a Sun in a shot about leaving Earth). A thing the narration says does NOT happen is not drawn happening (if the narration says the craft does not run its engine, draw no engine flame; draw what does the work instead, for example the giant planet whose gravity swings it). The main subject the narration is about is in the STARTING picture, even when a later beat cuts to another view; the first picture is the moment before the action, so a craft that is about to leave a place starts right next to that place, a craft about to swing past a planet starts with that planet in the frame.
- COMPOSITION FOR A TALL FRAME. The few things drawn are BIG: the main subject fills about a third to a half of the frame's width, and the others are clearly visible, never tiny icons floating in empty space. Arrange things along the frame's tall direction (top to bottom) when one thing leaves, climbs or travels away from another, and avoid a row of small icons across the middle. Do not write words such as "far apart with empty space between them": the distance is shown by the motion and the arrow, not by tiny things in a big empty frame.
- Length: each shot's narration has a character limit given in the request (spaces not counted). Stay inside it, ideally using 70 to 95 percent of it. A shot's length is worked out from its narration afterwards, so never pad a short line to fill time.
- START every narration with a Thai word, never with a loanword or a name that comes from English written in Thai letters (the voice takes its accent from the first words: a sentence that starts with a loanword is read with an English accent). Put a loanword in the middle or at the end of the sentence, after Thai words, for example "คำว่า ... คือ ..." or "... เรียกว่า ...". Spell each loanword in Thai letters the same way every time it appears in the video.
- Write ONLY in Thai letters. No Latin letters and no digits at all in narrationTh: spell numbers out in Thai words as they are spoken ("เจ็ดพันเจ็ดร้อย", not "7,700"), write abbreviations as their spoken letters in Thai script, and use no symbols such as %, +, = or emoji.
- Plain spoken Thai that a general audience understands, in short sentences; no filler greetings; nothing that has to be read as a list.
- Facts: write only things that are widely established and that you are sure of. Never invent statistics, studies, sources or quantities; when unsure, say it more generally. Never give medical, legal or financial advice as a command; explain what is generally true and say that individual cases differ.
- The narration is never put in the pictures or in the motion prompts: pictures hold no words, numbers or labels (the owner adds captions in the editor).
- Write the picture prompts and the motion prompts as usual (English; one idea per picture; plain cut-out motion). A motion may be as small as a gentle slide or a scale; the owner may leave a shot as a still.`

// explainerOneShotRules: an explainer of ONE shot (owner, 2026-12-03: "the birth of humans on a one-day Earth clock",
// 1 shot of 15 s, came back as only the hook question, 64 characters, a 7 s clip that never gave the answer). The
// usual structure spreads hook, points and recap over several shots; with one shot the one narration carries it all.
const explainerOneShotRules = `
ONE SHOT: this explainer has a SINGLE shot, so its one narration tells the WHOLE story, in this order: the hook (a question or a surprising true fact), then the answer or the main point with the one or two facts that make it clear, then one short sentence that lands the point (plus the caution sentence when the topic touches health, money or safety). Never stop at the hook: the viewer must hear the answer in this same shot. Use most of the character limit (80 to 95 percent of it), with no padding: every sentence adds to the story. The starting picture shows the main subject the whole narration is about, ready for the motion (or the beats) to show the answer.`

// realisticRules are added whatever the mode when the profile's style is
// realistic: the pictures are photographs, not drawings.
const realisticRules = `
STYLE: PHOTOGRAPHIC LIVE ACTION. The pictures are photographs of real life, so people and things must behave like real life: believable light, believable physics, ordinary places. Avoid what AI footage gets wrong: fast hand actions, crowds, mirrors, screens, readable text, and people seen from several angles in one shot. Prefer one clear subject and slow, simple movement.`

// flatRules are added when the profile's style is the 2D flat vector one: the
// pictures are simple diagram-like drawings and the clips are cut-out animation.
const flatRules = `
STYLE: FLAT 2D EDUCATIONAL ANIMATION. Every picture is a simple flat vector drawing, closer to a clear diagram than to a scene from a film: one idea per shot, a few big simple shapes, a plain background, nothing crowded. Motion is cut-out style: things slide, bounce, grow or shrink, and a character can move arms or head; never perspective changes, never realistic physics, never 3D turns. Keep each shot to one clear visual idea that a narrator can speak over. Never put words, numbers or labels in a picture (captions are added in the editor). Show an idea with plain symbols instead of writing it: a quantity by how many or how big simple shapes are (a tall stack against a short one), a comparison by two things side by side (a balance ONLY when the narration is really about weighing or balancing two quantities, for example calories in against calories out; never use a balance as a general symbol for speed, distance, time, cause or any other idea), a direction or a change by an arrow, a cause and effect by two pictures joined by an arrow, a warning by a simple triangle symbol, a food or a body part by one clear icon-like drawing. If there is a recurring character, keep it the same from shot to shot.
For this style the "scene" (this replaces the scene rule above) is ONLY the background: its colour and plain surface, for example "A plain flat pastel background, soft even light." It holds no framing word either ("wide shot", "close-up", "empty frame"), no object, icon, symbol or character (those belong to each shot's own picturePrompt, and the same scene is put in front of every shot), and no negative such as "nothing else around".
When the idea happens ON or INSIDE the character (digestion, weight on a body, a muscle, a heartbeat), draw it on the character: the character is the main subject of the picture, in the middle of the frame, and the icons are drawn on its body (for example a stomach shape on its belly, a food icon on the stomach), never set beside it as a separate diagram. An arrow that carries something away, and any other change, belongs to the motion prompt and the end picture, because the starting picture is the moment before the action.`

// castRules tells the writer about the profile's cast: who exists and how to
// refer to each in the English text. The reference pictures fix how they look,
// and the picture step names each picture ("Picture 1 is "Name", the lead
// character"), so the English prompts must use role words, not names: the
// English fields must hold no Thai letters, and a name is often Thai.
const castRules = `
CAST: the channel has these recurring subjects. Reference pictures fix how each one looks, and the studio sends those pictures when it makes a shot's picture, so use them wherever the story needs them (a shot may show any of them, or none).
- In the English fields refer to them ONLY like this. A member that has a CALL NAME in the CAST list is always written with exactly those words (for example "the older sister"), in picture prompts AND in motion prompts, never another word for it and never shortened: the call names are what tells two similar characters apart, and the studio names each reference picture with the same words. A member without a call name: the hero is "the lead character"; another character or a prop is a plain generic noun for what it is, taken from its name or note, never its looks (for example "the cat", "the coach", "the bottle"), and if two would get the same noun add "first" and "second"; a place is "the location". Never write their names in the English fields (names may be Thai and the English must hold no Thai letters), and never describe how they look.
- In the Thai twins, write the names as given.`

// castShotRules is added when the video model is given reference pictures of the characters (Gemini Omni).
const castShotRules = `
WHO IS IN EACH SHOT: this video model is given the reference pictures of the characters who are in a shot, so every shot also has "cast": a list of the cast members' names, spelled EXACTLY as in the CAST list, of the characters and props that appear in that shot at any moment (an empty list when none does). Leave out everyone who is not in the shot: a reference picture of someone absent makes the model draw them. A character who has reference pictures may ENTER the clip later: the starting picture does not have to show them, but they must be in this list.`

// castShotPictureRules is the same for a model that is not given reference pictures: the cast list of a
// shot decides whose pictures go into that shot's STARTING picture.
const castShotPictureRules = `
WHO IS IN EACH SHOT: every shot also has "cast": a list of the cast members' names, spelled EXACTLY as in the CAST list, of the characters and props that must be drawn in that shot's starting picture (an empty list when none must). A member is in the list when the shot's picture prompt shows it, or its narration is about it; leave out everyone the shot does not show, because a reference picture of someone absent makes the picture model draw them. The picture prompt of a listed member refers to it by the plain role word, as the CAST rules say.`

// userCastBlock lists the cast for the user prompt.
func userCastBlock(cast []CastNote) string {
	cast = storyCast(cast)
	if len(cast) == 0 {
		return ""
	}
	var s strings.Builder
	s.WriteString("\nCAST of this channel:\n")
	for _, c := range cast {
		fmt.Fprintf(&s, "- %s: %q", c.Role, c.Name)
		if n := strings.TrimSpace(c.Note); n != "" {
			fmt.Fprintf(&s, " (%s)", n)
		}
		if call := strings.TrimSpace(c.Call); call != "" {
			fmt.Fprintf(&s, " | call name in the English fields: %q", call)
		}
		s.WriteString("\n")
	}
	return s.String()
}

// userProductBlock describes the product for the user prompt.
func userProductBlock(p *ProductNote) string {
	if p == nil {
		return ""
	}
	var s strings.Builder
	s.WriteString("\nPRODUCT:\n")
	fmt.Fprintf(&s, "- Name (for your understanding only; never write it in the English fields): %s\n", p.Name)
	if p.PriceTHB > 0 {
		fmt.Fprintf(&s, "- Price in the catalog: %d baht (the only price the video may say; say it in Thai words)\n", p.PriceTHB)
	}
	if n := strings.TrimSpace(p.Note); n != "" {
		fmt.Fprintf(&s, "- Owner's note (the only claims the video may make): %s\n", n)
	} else {
		s.WriteString("- Owner's note: none, so make no claims about the product.\n")
	}
	if len(p.States) > 0 {
		var labelled []string
		unlabelled := 0
		for _, st := range p.States {
			if st = strings.TrimSpace(st); st != "" {
				labelled = append(labelled, fmt.Sprintf("%q", st))
			} else {
				unlabelled++
			}
		}
		if len(labelled) > 0 {
			fmt.Fprintf(&s, "- Pictures of the real product exist for these states: %s.\n", strings.Join(labelled, ", "))
		}
		if unlabelled > 0 {
			fmt.Fprintf(&s, "- %d more picture(s) have no state written; assume only the plain, normal look.\n", unlabelled)
		}
	}
	return s.String()
}

// systemFor is the standing instruction for one brief: the base prompt plus the
// rules of the chosen mode, of the profile's style and, when it has a cast, how
// to refer to it.
func systemFor(b Brief) string {
	s := systemPrompt
	if r := modeRules(b.Mode); r != "" {
		s += "\n" + r
	}
	if b.Mode == ModeExplainer && b.Shots == 1 {
		s += "\n" + explainerOneShotRules
	}
	if b.VideoStyle == "realistic" {
		s += "\n" + realisticRules
	}
	if b.VideoStyle == "2d" {
		s += "\n" + flatRules
	}
	if len(storyCast(b.Cast)) > 0 {
		s += "\n" + castRules
	}
	if b.NameCast && unnamedMember(b.Cast) {
		s += "\n" + callNameRules
	}
	if len(storyCast(b.Cast)) > 0 {
		if b.Refs {
			s += "\n" + castShotRules
		} else if b.ShotCast {
			s += "\n" + castShotPictureRules
		}
	}
	if b.StoryTone != "" || b.StoryPacing != "" {
		s += "\n" + storyStyleRules
	}
	if b.PictureText {
		s += "\n" + pictureTextRules
	}
	if b.Sound {
		s += "\n" + soundRules
	}
	if b.Camera == studio.CameraGentle {
		s += "\n" + gentleCameraRules
	}
	if b.Camera == studio.CameraHandheld {
		s += "\n" + handheldCameraRules
	}
	if b.MultiPrompt && (b.Mode != ModeExplainer || b.BeatShots) && b.Mode != ModeReview && b.Mode != ModeSingleTake {
		s += "\n" + beatLimitsIn(multiPromptRules, b)
		if b.BeatShots {
			s += "\n" + beatLimitsIn(beatShotsRules, b)
			if b.Mode == ModeExplainer {
				s += "\n" + beatShotsExplainer
			}
		}
	}
	if b.Mode == ModeSingleTake {
		s += "\n" + beatLimitsIn(singleTakeLimits, b)
		if b.Speaks {
			s += "\n" + singleTakeSpeech
		}
	}
	return s
}

// maxSceneSoundRunes is the longest sound of a place kept from a draft (the API's own limit is 300).
const maxSceneSoundRunes = 300

// soundRules are added when the video model makes its own sound (Gemini Omni). Told nothing, it picks its own music
// and ambience for every clip, so the shots of one video sounded different (owner, 2026-12-03). The writer describes
// the sound of the place once; the app puts the same sentence at the end of every clip prompt of that place, and asks
// for no music (music is laid over the whole video in the editor).
const soundRules = `
SOUND OF THE PLACE: the video model makes the sound of every clip itself. Add two more top-level fields to the JSON: "sceneSound" (English) and "sceneSoundTh" (its Thai twin): ONE short sentence that says what the place sounds like, the steady background heard in every shot there, so the shots sound alike when they are cut together. Name the ambience and its loudness ("A busy Thai market: a steady murmur of voices, distant vendors calling, the clatter of carts, moderately loud."; "A quiet bedroom at night: a soft ceiling fan hum, very faint traffic far away."). Only sounds that belong to the place: no music, no sound effects for one moment, no speech or words, no camera words. For a video with a narrator (a narrated explainer) keep it faint so the voice stays clear, for example "A faint, quiet room tone." for a drawn video with no real place.`

// storyStyleRules is added when the channel has a tone or a pacing (Brief.StoryTone / StoryPacing): the
// owner's own words about how the channel tells a story. They are data in the user prompt; this says how
// they rank against the studio's rules, so a style can never break what the models cannot do.
const storyStyleRules = `
STORYTELLING STYLE: this channel has its own way of telling a story. Its TONE and PACING are written under "The channel this is for" in the owner's words (any language). Follow them in everything you write, so every video sounds and moves like the same channel:
- TONE is the voice of the writing: the word choice and the way the narration and the spoken lines address the viewer (friendly or dry, playful or serious, formal or casual, how much humour), and the mood of what the pictures show.
- PACING is the rhythm: how much happens in a shot, how many beats a shot holds within what its length allows, how quickly the hook lands, where the peak and the close fall, how short or long the lines are.
- They never override a length, a count or a character limit you were given, or a rule above about what the picture and video models can do (one take per shot, no text in pictures, the motion rules, the narration rules): keep as much of the style as those rules allow.
- Never mention the style in the output; it shows only in how the shots and the lines are written.`

// pictureTextRules are added for a channel whose pictures may hold text (profiles.picture_text, owner 2026-12-03:
// Thai labels on an explainer's pictures). They override every "no text in pictures" rule above. The image model
// draws only the words in quotation marks (studio.Recipe.WithText), so the writer must quote them exactly; Thai
// letters are allowed inside those quotes only (hasThaiOutsideQuotes).
const pictureTextRules = `
TEXT IN PICTURES: this channel's pictures MAY show short text. This overrides every rule above that says a picture holds no words, text, numbers, labels or readable writing (the other rules stand):
- Use text only where a word or a number says at a glance what a shape cannot: a label on a thing, a number, a date, a short title. Most pictures still need none.
- At most ONE short text per picture: a few words (at most about four) or a number. Never a sentence, never the narration or a spoken line copied into the picture.
- Write it in the picture prompt as: the text "<the exact words>" in big, bold, clear letters, and say where it is (on the object, above it, at the top of the frame). Thai text in Thai letters, a number in digits, inside those quotation marks; Thai letters are allowed ONLY inside the quotation marks, everything else in the English fields stays English. The Thai twin keeps the same words in the same quotation marks.
- Keep the text out of motion prompts; if the picture has text, the motion keeps it still and readable (nothing moves across it).`

// unnamedMember: some member of the story's cast has no call name yet.
func unnamedMember(cast []CastNote) bool {
	for _, c := range storyCast(cast) {
		if strings.TrimSpace(c.Call) == "" {
			return true
		}
	}
	return false
}

// storyCast is the cast without style references: an example frame of the
// drawing style is not part of any story, so the writer is not told about it
// (the picture step sends it on its own).
func storyCast(cast []CastNote) []CastNote {
	var out []CastNote
	for _, c := range cast {
		if c.Role != "style" {
			out = append(out, c)
		}
	}
	return out
}

// multiPromptRules (its {MAXBEATS} and {MINSEC} are filled by beatLimitsIn) is added when the video's model can cut between beats inside one clip (Kling 4.0
// multi_prompt). It changes ONE rule of the standing prompt (a new view normally ends the shot): now
// a shot may carry the cut itself, which saves a picture and a shot to fix by hand.
const multiPromptRules = `
BEATS (this video's model can cut between views INSIDE one clip): a shot may be told as "beats" instead of one "motionPrompt". This REPLACES the rule above that a new view must be the next shot, but only for a shot told as beats: there the new view is a later beat.
- Use beats ONLY when the story cuts to another view of the same moment (the other side, a character's point of view, a close-up of a detail) that is not in the starting picture. Most shots stay ordinary: one "motionPrompt" and no "beats".
- A shot with beats has "beats": [{"motionPrompt": string, "motionPromptTh": string, "seconds": number}, ...], two to {MAXBEATS} of them, and NO "motionPrompt" and an empty "endPicturePrompt" on that shot. Each beat is {MINSEC} to 15 seconds; the shot is their sum (at most 30). Beat 1 starts from the starting picture and says what moves, ending on a clear pose. A later beat that changes the view starts with "Cut to" and names the new camera position and what it shows (for example "Cut to a low camera inside the sink looking straight up: the bear's face leans down over the rim, wide-eyed, close to the camera."). Name people and things with plain nouns, as in any motion prompt.
- CAMERA in beats: the single "Static camera, no zoom." sentence of an ordinary prompt does NOT end a shot told as beats, because after a cut it would contradict the new camera position. Every beat ends with ONE camera clause about THAT beat only: beat 1 (the picture's own view) ends "Static camera, no zoom." (or, when this video asks for gentle camera movement, its slow push-in); a beat that cuts ends by holding its new position ("Held still at this angle.") or, in that case, by its own slow push-in from the new position. Never "Static camera, no zoom." in a beat that starts with "Cut to", never a camera move together with a hold, and never one camera sentence at the very end of the shot that covers all the beats.
- Keep the "picturePrompt" of such a shot to the FIRST view only. The length asked for per shot does not apply to a shot with beats: give each beat the seconds it needs (about 2.5 seconds per action), and keep the whole video near the length the brief implies.
`

// beatShotsRules is added when the owner asked for EVERY shot to be told as beats: one starting picture then carries
// a whole sequence, so the video needs fewer pictures (each picture costs money).
const beatShotsRules = `
BEATS IN EVERY SHOT (the owner asked for this): this OVERRIDES "use beats ONLY when the story cuts" and "most shots stay ordinary" above.
- EVERY shot has "beats": two to {MAXBEATS} of them, each {MINSEC} seconds or more, and NO "motionPrompt" and an empty "endPicturePrompt". The beats of a shot add up to the shot length asked for in the brief.
- Why: one starting picture per shot is paid for, and a shot told as beats shows a whole sequence from that one picture. So put the sequence INSIDE the shot: a new view, a close-up of a detail, a reaction or the next step of the action is a later beat ("Hard cut to ..."), not a new shot. Start a new shot only for a new place or time that needs its own starting picture.
- Keep "picturePrompt" to the FIRST view of the shot only (the moment before beat 1).
`

// beatShotsExplainer is added for an explainer told in beats: the narration is read over the whole shot.
const beatShotsExplainer = `
BEATS IN AN EXPLAINER: the narration of a shot ("narrationTh") is read over the whole shot, and its length still sets how long the shot is; the beats show, in order, what the narration says (one idea, shown in two or more views). Give each beat the seconds its part of the narration takes; the studio rescales them to the narration, so only their proportions matter. The beats' text is about the pictures only; the words of the narration never go into a beat.
`

// gentleCameraRules is added when the video's camera setting is gentle (the default): it replaces the
// "static unless asked" default of the standing prompt for MOST shots. Only a push-in is offered because
// it never shows anything that is not in the starting picture (a pull-back, pan or orbit would).
const gentleCameraRules = `
CAMERA MOVEMENT (this video asks for gentle camera movement). This REPLACES the default "Static camera, no zoom." for most shots:
- Give a shot ONE slow, small push-in toward its subject as its camera sentence, in this form: "Very slow, slight push-in toward the [subject]; nothing else about the camera changes." Use it where attention should build: a reaction, a close or medium shot of the subject, a moment the viewer should lean into. About two shots in three get it, so the video does not feel the same shot after shot.
- Keep "Static camera, no zoom." for: a shot that chains (it has an "endPicturePrompt": the end picture has the same camera), a wide shot where the action across the frame is the point, a shot of 3 seconds or less, and a closing shot that holds an image.
- Only the push-in. Never a pull-back, pan, tilt, orbit or any move that shows what is outside the starting picture, and never "Static camera" together with a move in one prompt.
`

// handheldCameraRules is added when the video's camera setting is handheld: the look of footage a person shot
// on a phone. It REPLACES the default static camera sentence for every shot.
const handheldCameraRules = `
CAMERA (this video asks for a handheld phone look). This REPLACES the default "Static camera, no zoom." and any push-in:
- Every shot's camera sentence is: "Handheld phone footage, slight natural shake; nothing else about the camera changes." The framing stays what the starting picture shows (a selfie or a person filming), so nothing new is revealed by the camera.
- Never a pull-back, pan, tilt or orbit, and never "Static camera" in the same prompt.
`

// reviewRules is the format of a UGC product review made as ONE clip by a model that speaks.
const reviewRules = `
FORMAT: PRODUCT REVIEW IN ONE CLIP (UGC). The video is ONE clip of a person talking to the camera about the real product under PRODUCT, like a creator's own phone video. The model that makes it speaks Thai and is given the product's real pictures, so it can show and turn the product.
- ONE shot only. The reply has exactly one shot. Its "picturePrompt" is the FIRST FRAME: the person in the place, holding or showing the product in a listed state, looking at the camera, the moment before they start (a selfie framing, phone-camera look). "endPicturePrompt" is empty and "motionPrompt" is left out.
- The shot has "beats": two to four timed parts that add up to the seconds asked for (each 3 to 15 seconds). Beat 1 is the hook: the person shows the product to the camera and says one short line. A middle beat shows the product doing what the owner's note says it does (turning it to show the lid or a detail, opening and closing it). The last beat is the close: the person smiles, puts the product down or keeps it in hand, and says the price line. A later beat may start "Hard cut to ..." only for a new framing of the same person and place.
- Each beat is {"motionPrompt": string, "motionPromptTh": string, "seconds": number, "say": string}. "motionPrompt" is English, plain nouns, one continuous action, no role words and no names; it ends with the camera sentence of this video. "say" is the exact line the person speaks during that beat, in THAI, as a friend would say it to a friend: short and casual. Every beat has a "say". SPEECH SPEED: a person says about 10 Thai characters a second (count the Thai letters and vowel and tone marks, white space not counted): a 3 second beat holds a line of at most about 28 characters, a 4 second beat about 38, a 5 second beat about 48, and all the lines together must fit the clip (a 10 second clip holds about 90 characters of speech in all). Give a beat more seconds when its line is longer; the studio checks this and refuses a draft whose lines cannot be spoken in time.
- "say" rules: Thai letters, spaces and the product's brand name only; NO digits and no symbols: write every number in Thai words (the price in words, using exactly the catalog price under PRODUCT, never a different price or a discount you invented). Say only what the owner's note on the product supports: no invented features, numbers, health claims, rankings or comparisons, and no "best in the world". A call to act such as "รีบกดก่อนหมดนะ" is fine only in the last beat.
- The product may be shown in the states its pictures show (listed under PRODUCT) and may be turned to show the lid, the band or the logo: the model is given its real pictures. Never describe its colour, shape or logo in words (the pictures fix them). One person, one place, plain movements.
- Reply with exactly one shot in the same JSON shape as usual: "scene" is the place only (a real everyday place, not a studio), "sceneTh" its Thai twin.
`

// beatLimitsIn fills a rules text with this model's beat limits: {MAXBEATS} and {MINSEC}.
func beatLimitsIn(text string, b Brief) string {
	o := parseOptions{MaxBeats: b.MaxBeats, MinBeatSeconds: b.MinBeatSeconds}
	maxBeats, minSec := o.beatLimits()
	text = strings.ReplaceAll(text, "{MAXBEATS}", strconv.Itoa(maxBeats))
	return strings.ReplaceAll(text, "{MINSEC}", strconv.Itoa(minSec))
}

// singleTakeRules is the format of ONE clip told as many timed beats, for a story that is not a product review
// (the owner's dog and a bag of toys, a small film in one take). The model cuts on timecodes.
const singleTakeRules = `
FORMAT: SINGLE TAKE. The whole video is ONE clip made by a model that cuts between timed parts inside the clip and is given reference pictures of the characters. This REPLACES the usual number of shots: the reply has exactly one shot.
- "picturePrompt" is the FIRST FRAME only: the characters in the place at the moment before anything happens. "endPicturePrompt" is empty and "motionPrompt" is left out.
- The shot has "beats", the clip told in order as timed parts that add up to exactly the seconds asked for. Each beat is {"motionPrompt": string, "motionPromptTh": string, "seconds": number, "say": string}; "motionPrompt" is English, plain nouns, no role words and no names, ONE continuous action that fits its seconds (about 2 seconds per simple action), and says what the camera does in THIS beat only (see the camera rule). Give the story a hook in beat 1, a turn in the middle and a payoff or an ironic closing image in the last beat; use the room the length gives, but do not cram.
- A beat that shows another view (the other side, a close-up of a detail, a point of view, a new place the characters are in) starts "Hard cut to" and names the new camera position and what it shows. A character may enter the picture in a later beat: say where they come from. Keep the same room, the same light and the same characters in every beat unless a "Hard cut to" says otherwise, and never describe how a character looks (the reference pictures fix it).
- Reply with exactly one shot in the same JSON shape as usual: "scene" is the place only, "sceneTh" its Thai twin.
`

// singleTakeLimits is the model's own limit on beats, filled in by beatLimitsIn.
const singleTakeLimits = `
BEAT LIMITS (this video's model): at most {MAXBEATS} beats, each at least {MINSEC} seconds and at most 15. Use fewer beats when the story does not need more: a beat is an action, not a second counted out.
`

// singleTakeSpeech is added when the model also speaks: a person in the clip may say a Thai line.
const singleTakeSpeech = `
SPOKEN LINES (this model speaks inside the clip): "say" is the exact line a person says during that beat, in THAI, short and natural, or "" when nobody speaks in it (most beats). Use a line only when a person talking is part of the story. Thai letters and spaces only, no digits or symbols (write numbers out in Thai words), and nothing that claims a fact about a product or a health benefit. SPEECH SPEED: a person says about 10 Thai characters a second (count the Thai letters and vowel and tone marks, white space not counted): a 3 second beat holds a line of at most about 28 characters, a 4 second beat about 38, a 5 second beat about 48, and all the lines together must fit the clip (a 15 second clip holds about 140 characters of speech in all). Give a beat more seconds when its line is longer; the studio checks this and refuses a draft whose lines cannot be spoken in time.
`
