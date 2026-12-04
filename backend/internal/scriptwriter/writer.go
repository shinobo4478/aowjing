package scriptwriter

import (
	"context"
	"errors"
	"fmt"
	"log"
	"regexp"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/shinobo4478/aowjing/backend/internal/database/sqlc"
	"github.com/shinobo4478/aowjing/backend/internal/generate"
	"github.com/shinobo4478/aowjing/backend/internal/studio"
)

const (
	// DefaultModel is used when the owner has not set one in Settings. It is one
	// of the ids fal's openrouter/router page lists as an example; the id is
	// checked by fal at the first call, so a wrong one shows up as a clear error
	// and can be changed in Settings (setting scriptModel) without a release.
	DefaultModel = "anthropic/claude-sonnet-5"

	// MaxShots mirrors videos.MaxShots (a video has at most 12 shots).
	MaxShots = 12

	minTopicRunes = 3
	maxTopicRunes = 1000

	// maxSourceRunes keeps the pasted source material (about a long article) to a
	// size that is cheap to send with every draft.
	maxSourceRunes = 8000
)

// Writer drafts shot lists. It reads the fal key and the chosen model from the
// settings store on each call (they may have just been changed).
type Writer struct {
	q       *sqlc.Queries
	fakeFal bool
}

func New(q *sqlc.Queries, fakeFal bool) *Writer { return &Writer{q: q, fakeFal: fakeFal} }

// Validate checks a brief and returns a message per field (empty = valid). The
// handler shows these next to the form fields.
func (b *Brief) Validate() map[string]string {
	errs := map[string]string{}
	b.Topic = strings.TrimSpace(b.Topic)
	if n := len([]rune(b.Topic)); n < minTopicRunes {
		errs["topic"] = "Describe what the video is about (at least 3 characters)."
	} else if n > maxTopicRunes {
		errs["topic"] = "The topic must be 1000 characters or fewer."
	}
	b.Source = strings.TrimSpace(b.Source)
	if len([]rune(b.Source)) > maxSourceRunes {
		errs["source"] = "The source material must be 8000 characters or fewer."
	}
	if b.Shots < 1 || b.Shots > MaxShots {
		errs["shots"] = "Choose 1 to 12 shots."
	}
	if !studio.ValidClipSeconds(b.Seconds) {
		errs["seconds"] = "A shot is 3 to 30 seconds long (each model takes its own lengths)."
	}
	if !ValidMode(string(b.Mode)) {
		errs["mode"] = "Choose general, product, film, explainer, review or single take."
	}
	if b.Mode == ModeReview && b.Shots != 1 {
		errs["shots"] = "A review is one clip: one shot."
	}
	if b.Mode == ModeSingleTake && b.Shots != 1 {
		errs["shots"] = "A single take is one clip: one shot."
	}
	if (b.Mode == ModeProduct || b.Mode == ModeReview) && b.Product == nil {
		errs["productId"] = "Choose the product this video is about."
	}
	return errs
}

// llm picks the provider: the fake one in local dev without a key
// (AI_FAKE_FAL=1), else fal with the saved key.
func (w *Writer) llm(ctx context.Context) (generate.LLM, error) {
	if w.fakeFal {
		return fakeLLM{}, nil
	}
	key, err := w.setting(ctx, "falApiKey")
	if err != nil {
		return nil, err
	}
	return generate.NewFalLLM(key), nil // reports a missing key itself
}

func (w *Writer) setting(ctx context.Context, name string) (string, error) {
	v, err := w.q.GetSetting(ctx, name)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	return strings.TrimSpace(v), err
}

// Draft writes the shot list for a brief. If the model's reply cannot be used
// (not JSON, too few shots) it is asked once more, told what was wrong; each
// call costs, and both costs are added into the result. A provider failure is
// returned at once without a retry.
func (w *Writer) Draft(ctx context.Context, b Brief) (Draft, error) {
	llm, err := w.llm(ctx)
	if err != nil {
		return Draft{}, err
	}
	model, err := w.setting(ctx, "scriptModel")
	if err != nil {
		return Draft{}, err
	}
	if model == "" {
		model = DefaultModel
	}

	return draftFrom(ctx, llm, model, b)
}

// shortNarration says what is wrong when a one-shot explainer's narration uses less than 60 percent of its budget
// (it told only the hook), "" otherwise. Several shots are left alone: there a short line is a short shot, by design.
func shortNarration(b Brief, d Draft) string {
	if b.Mode != ModeExplainer || b.Shots != 1 || len(d.Shots) != 1 {
		return ""
	}
	budget := studio.NarrationBudget(b.Seconds)
	have := studio.SpeechChars(d.Shots[0].NarrationTh)
	if budget <= 0 || have*100 >= budget*60 {
		return ""
	}
	return fmt.Sprintf("the narration of the one shot is %d characters, too short for a one-shot explainer of %d seconds: it must tell the whole story (hook, then the answer, then a closing sentence) in about %d to %d characters, spaces not counted",
		have, b.Seconds, budget*80/100, budget*95/100)
}

// draftFrom is the part of Draft that talks to the model: ask, parse, and ask
// once more if the reply is unusable. It is separate so it can be tested with a
// scripted model and no database.
func draftFrom(ctx context.Context, llm generate.LLM, model string, b Brief) (Draft, error) {
	req := generate.LLMRequest{
		Model:       model,
		System:      systemFor(b),
		Prompt:      userPrompt(b),
		MaxTokens:   1000 + 900*b.Shots, // room for the JSON with its Thai twins (Thai costs more tokens)
		Temperature: 0.8,
	}
	opt := parseOptions{MultiPrompt: b.MultiPrompt, MaxBeats: b.MaxBeats, MinBeatSeconds: b.MinBeatSeconds}
	if b.Mode == ModeReview {
		opt = parseOptions{Review: true, MaxTotal: b.MaxSeconds}
	}
	if b.Mode == ModeSingleTake {
		opt = parseOptions{SingleTake: true, Speaks: b.Speaks, MaxTotal: b.MaxSeconds, MaxBeats: b.MaxBeats, MinBeatSeconds: b.MinBeatSeconds}
	}
	if b.Mode == ModeExplainer {
		req.MaxTokens += 300 * b.Shots // the narration of every shot, in Thai
		opt = parseOptions{Narration: true, SecondsOptions: b.SecondsOptions}
	}
	opt.BeatShots = b.BeatShots && b.MultiPrompt && b.Mode != ModeReview && b.Mode != ModeSingleTake
	if opt.BeatShots {
		opt.MultiPrompt = true
		opt.MaxBeats, opt.MinBeatSeconds = b.MaxBeats, b.MinBeatSeconds
		req.MaxTokens += 300 * b.Shots // each shot carries several beats, each with a Thai twin
	}
	if b.Refs || b.ShotCast {
		for _, c := range storyCast(b.Cast) {
			opt.CastNames = append(opt.CastNames, c.Name)
		}
	}
	var spent float64
	var lastErr error
	var short *Draft // a usable first draft whose one-shot narration was too short (kept if the retry is unusable)
	for attempt := 0; attempt < 2; attempt++ {
		res, err := llm.Complete(ctx, req)
		if err != nil && short == nil {
			return Draft{}, err
		}
		spent += res.CostUSD
		d, perr := parseWith(res.Text, b.Shots, b.Seconds, opt)
		if err != nil {
			log.Printf("draft: asking again for a longer narration failed: %v", err)
		}
		if perr != nil && short != nil {
			d, perr = *short, nil // the retry was unusable: the short draft is better than none
		}
		if perr == nil && attempt == 0 {
			// A one-shot explainer that stops at the hook is asked once more; the second answer is kept as it is.
			if p := shortNarration(b, d); p != "" {
				short, lastErr = &d, errors.New(p)
				req.Prompt = userPrompt(b) + "\n\nYour previous reply could not be used (" + p +
					"). Reply again with the JSON only, with exactly " + strconv.Itoa(b.Shots) + " shots."
				continue
			}
		}
		if perr == nil {
			// Lines too long for their time are shortened by the model now, not left to the owner.
			var more float64
			d, more = tighten(ctx, llm, model, b, opt, d)
			d.CostUSD, d.Model = spent+more, model
			return d, nil
		}
		lastErr = perr
		req.Prompt = userPrompt(b) + "\n\nYour previous reply could not be used (" + perr.Error() +
			"). Reply again with the JSON only, with exactly " + strconv.Itoa(b.Shots) + " shots."
	}
	return Draft{}, fmt.Errorf("the draft could not be used after two tries: %w", lastErr)
}

// fakeLLM stands in for fal during local dev without a key: it answers with a
// well-formed draft of the number of shots asked, so the whole flow can be tried
// at no cost.
type fakeLLM struct{}

var planShotsLine = regexp.MustCompile(`There are (\d+) shot`)

var shotsLine = regexp.MustCompile(`Number of shots: (\d+)`)

var tightenIDLine = regexp.MustCompile(`(?m)^Line (s\d+(?:b\d+|n)) \(`)

func (f fakeLLM) Complete(ctx context.Context, req generate.LLMRequest) (generate.LLMResult, error) {
	res, err := f.complete(ctx, req)
	// A draft for a model that makes its own sound also says what the place sounds like (see soundRules).
	if err == nil && strings.Contains(req.System, "SOUND OF THE PLACE") && strings.HasPrefix(res.Text, `{"title":`) {
		res.Text = `{"sceneSound":"A faint, quiet room tone.","sceneSoundTh":"เสียงห้องเงียบๆ แผ่วเบา",` + strings.TrimPrefix(res.Text, "{")
	}
	// A draft asked to name the cast (see callNameRules) gives every unnamed member a call name.
	if err == nil && strings.Contains(req.System, "CALL NAMES TO GIVE") && strings.HasPrefix(res.Text, "{") {
		res.Text = `{"callNames":` + fakeCallNames(req.Prompt) + `,` + strings.TrimPrefix(res.Text, "{")
	}
	return res, err
}

// fakeCastLine is one member of the CAST block of a prompt (see userCastBlock): its name, and the rest of the line.
var fakeCastLine = regexp.MustCompile(`(?m)^- (\w+): "([^"]+)"(.*)$`)

// fakeCallNames gives "the member N" to every member of the prompt's cast that has no call name (style frames are
// never listed there).
func fakeCallNames(prompt string) string {
	var out []string
	for i, m := range fakeCastLine.FindAllStringSubmatch(prompt, -1) {
		if !strings.Contains(m[3], "call name") {
			out = append(out, fmt.Sprintf(`{"name":%q,"call":"the member %d"}`, m[2], i+1))
		}
	}
	return "[" + strings.Join(out, ",") + "]"
}

// fakeFitShot matches a shot header of the fit prompt: its number and, for a shot told as beats, how many.
var fakeFitShot = regexp.MustCompile(`(?m)^Shot (\d+) \(\d+ s(?:, (\d+) beats)?\)$`)

// fakeCastFit answers "Fit the shots to the cast.": call names for unnamed members, every member in every shot, and
// shot 1 rewritten to show the first member (its beats too, as many as it has).
func fakeCastFit(prompt string) string {
	var members []string
	call := ""
	for i, m := range fakeCastLine.FindAllStringSubmatch(prompt, -1) {
		members = append(members, fmt.Sprintf("%q", m[2]))
		if i == 0 {
			call = "the member 1"
			if c := regexp.MustCompile(`call name in the English fields: "([^"]+)"`).FindStringSubmatch(m[3]); c != nil {
				call = c[1]
			}
		}
	}
	cast := "[" + strings.Join(members, ",") + "]"
	var shots []string
	for _, m := range fakeFitShot.FindAllStringSubmatch(prompt, -1) {
		if m[1] != "1" || call == "" {
			shots = append(shots, `{"cast":`+cast+`,"rewrite":false}`)
			continue
		}
		beats := "[]"
		motion, motionTh := "The scene holds still while "+call+" turns slowly. Static camera, no zoom.", "ฉากนิ่ง ตัวละครหมุนช้าๆ กล้องนิ่ง ไม่ซูม"
		if m[2] != "" {
			n, _ := strconv.Atoi(m[2])
			bs := make([]string, n)
			for i := range bs {
				bs[i] = fmt.Sprintf(`{"motionPrompt":"Beat %d: %s moves a little. Static camera, no zoom.","motionPromptTh":"จังหวะที่ %d ตัวละครขยับเล็กน้อย"}`, i+1, call, i+1)
			}
			beats, motion, motionTh = "["+strings.Join(bs, ",")+"]", "", ""
		}
		shots = append(shots, fmt.Sprintf(`{"cast":%s,"rewrite":true,"picturePrompt":"Fake fitted picture: %s in the centre of the frame, large and clear.","picturePromptTh":"ภาพที่ปรับแล้วจำลอง: ตัวละครอยู่กลางภาพ ใหญ่ชัด","endPicturePrompt":"Only %s turns a little.","endPicturePromptTh":"ตัวละครหันเล็กน้อย","motionPrompt":%q,"motionPromptTh":%q,"beats":%s}`, cast, call, call, motion, motionTh, beats))
	}
	return `{"callNames":` + fakeCallNames(prompt) + `,"shots":[` + strings.Join(shots, ",") + `]}`
}

func (fakeLLM) complete(_ context.Context, req generate.LLMRequest) (generate.LLMResult, error) {
	// Lines too long for their time (see tighten.go): a short line for every id asked about.
	if strings.HasPrefix(req.Prompt, "Tighten the spoken lines.") {
		var lines []string
		for _, m := range tightenIDLine.FindAllStringSubmatch(req.Prompt, -1) {
			text := "บทสั้นลงแล้ว"
			if strings.HasSuffix(m[1], "n") {
				text = "บทพากย์ที่สั้นลงแล้ว"
			}
			lines = append(lines, fmt.Sprintf(`{"id":%q,"text":%q}`, m[1], text))
		}
		return generate.LLMResult{Text: `{"lines":[` + strings.Join(lines, ",") + `]}`}, nil
	}
	// A translation (see translate.go): answer in the language asked for, so the
	// checks that a translation holds (no Thai in English, some Thai in Thai) pass.
	if strings.HasPrefix(req.Prompt, "Direction: toEnglish") {
		return generate.LLMResult{Text: "Fake English translation."}, nil
	}
	if strings.HasPrefix(req.Prompt, "Direction: toThai") {
		return generate.LLMResult{Text: "คำแปลภาษาไทยจำลอง"}, nil
	}

	// A revision of one shot (see revise.go).
	// Proposals for a workflow (see proposals.go): a small fixed cast and fixed scenes.
	if strings.HasPrefix(req.Prompt, "Propose the cast.") {
		return generate.LLMResult{Text: `{"members":[{"role":"hero","name":"พี่นักวิ่ง","callName":"the runner","note":"mid-30s man, short black hair, navy running jacket","picturePrompt":"A man in his mid-30s with short black hair and a navy running jacket stands facing the camera, full body, relaxed pose, on a plain light grey background.","picturePromptTh":"ผู้ชายวัยกลาง 30 ผมสั้นสีดำ สวมแจ็กเก็ตวิ่งสีกรมท่า ยืนหันหน้าเข้ากล้อง เต็มตัว ท่าสบายๆ บนพื้นหลังสีเทาอ่อนเรียบ"},{"role":"prop","name":"ขวดน้ำสีเขียว","callName":"the green bottle","note":"green sports bottle, cap open","picturePrompt":"A green sports water bottle with the cap open stands alone on a plain light grey background.","picturePromptTh":"ขวดน้ำกีฬาสีเขียวเปิดฝา ตั้งอยู่ลำพังบนพื้นหลังสีเทาอ่อนเรียบ"}]}`}, nil
	}
	if strings.HasPrefix(req.Prompt, "Plan the scenes.") {
		// Two places: the first half of the shots in the first, the rest in the second.
		n := 3
		if m := planShotsLine.FindStringSubmatch(req.Prompt); m != nil {
			n, _ = strconv.Atoi(m[1])
		}
		assign := make([]string, n)
		for i := range assign {
			assign[i] = "2"
			if i < (n+1)/2 {
				assign[i] = "1"
			}
		}
		return generate.LLMResult{Text: `{"scenes":[{"name":"สนามแบด","scene":"A quiet indoor badminton court at dusk, a wooden bench along the left wall, cool light from high windows.","sceneTh":"สนามแบดมินตันในร่มตอนเย็นที่เงียบสงบ มีม้านั่งไม้ริมผนังซ้าย แสงเย็นจากหน้าต่างสูง"},{"name":"สวนสาธารณะ","scene":"A sunny park path in the early morning, tall trees on both sides, a green bench near a water fountain.","sceneTh":"ทางเดินในสวนสาธารณะยามเช้าที่แดดสดใส ต้นไม้สูงสองข้างทาง มีม้านั่งสีเขียวใกล้น้ำพุ"}],"assign":[` + strings.Join(assign, ",") + `]}`}, nil
	}
	// Fitting the shots to the cast (see fitcast.go).
	if strings.HasPrefix(req.Prompt, "Fit the shots to the cast.") {
		return generate.LLMResult{Text: fakeCastFit(req.Prompt)}, nil
	}
	// Who is in each shot (see castassign.go): nobody from the cast in any shot.
	if strings.HasPrefix(req.Prompt, "Assign the cast.") {
		n := 3
		if m := planShotsLine.FindStringSubmatch(req.Prompt); m != nil {
			n, _ = strconv.Atoi(m[1])
		}
		entries := make([]string, n)
		for i := range entries {
			entries[i] = `{"cast":[]}`
		}
		return generate.LLMResult{Text: `{"shots":[` + strings.Join(entries, ",") + `]}`}, nil
	}
	if strings.HasPrefix(req.Prompt, "Propose scenes.") {
		return generate.LLMResult{Text: `{"scenes":[{"scene":"A quiet indoor badminton court at dusk, a wooden bench along the left wall, cool light from high windows.","sceneTh":"สนามแบดมินตันในร่มตอนเย็นที่เงียบสงบ มีม้านั่งไม้ริมผนังซ้าย แสงเย็นจากหน้าต่างสูง"},{"scene":"A sunny park path in the early morning, tall trees on both sides, a green bench near a water fountain.","sceneTh":"ทางเดินในสวนสาธารณะยามเช้าที่แดดสดใส ต้นไม้สูงสองข้างทาง มีม้านั่งสีเขียวใกล้น้ำพุ"},{"scene":"A small apartment kitchen at night, a white counter, one warm lamp over the sink.","sceneTh":"ครัวห้องเช่าเล็กๆ ตอนกลางคืน เคาน์เตอร์สีขาว มีโคมไฟอุ่นหนึ่งดวงเหนือซิงก์"}]}`}, nil
	}
	// A review of a whole video (see review.go): one fixable and one narration finding.
	if strings.HasPrefix(req.Prompt, "Review this video.") {
		return generate.LLMResult{Text: `{"findings":[{"shot":1,"kind":"stray-object","messageTh":"ประโยคฉากมีไอคอนตาชั่งกลางภาพ ชนกับภาพของช็อตนี้","fixTh":"ตัวการ์ตูนยืนอยู่บนตาชั่ง มีไอคอนกระเพาะอยู่บนตัว"},{"shot":2,"kind":"narration-loanword","messageTh":"บทขึ้นต้นด้วยคำทับศัพท์","fixTh":""}]}`}, nil
	}
	if strings.HasPrefix(req.Prompt, "Revise this one shot.") {
		return generate.LLMResult{Text: `{"picturePrompt":"Fake revised picture prompt: a flat character stands on a flat scale, a stomach icon drawn on its belly.","picturePromptTh":"พรอมต์ภาพที่แก้แล้วจำลอง: ตัวการ์ตูนยืนบนตาชั่ง มีไอคอนกระเพาะที่ท้อง","endPicturePrompt":"","endPicturePromptTh":"","motionPrompt":"The food icon slides out along an arrow. Static camera, no zoom.","motionPromptTh":"ไอคอนอาหารเลื่อนออกตามลูกศร กล้องนิ่ง ไม่ซูม"}`}, nil
	}

	// A review (see reviewRules): one shot told as three beats, each with a Thai line.
	if strings.Contains(req.System, "PRODUCT REVIEW IN ONE CLIP") {
		return generate.LLMResult{Text: `{"title":"Fake review","scene":"A riverside cafe with wooden tables, soft daylight.","sceneTh":"คาเฟ่ริมน้ำ โต๊ะไม้ แสงกลางวันนุ่มๆ","shots":[{"picturePrompt":"A woman films a selfie at a riverside cafe, holding up the product toward the camera.","picturePromptTh":"ผู้หญิงถ่ายเซลฟี่ที่คาเฟ่ริมน้ำ ชูสินค้าเข้าหากล้อง","endPicturePrompt":"","endPicturePromptTh":"","beats":[{"motionPrompt":"She holds the product up close to the camera and smiles. Handheld phone footage, slight natural shake; nothing else about the camera changes.","motionPromptTh":"เธอชูสินค้าใกล้กล้องและยิ้ม","seconds":3,"say":"ทุกคน ขวดนี้ดีมาก"},{"motionPrompt":"She turns the product to show the lid and presses it open and shut. Handheld phone footage, slight natural shake; nothing else about the camera changes.","motionPromptTh":"เธอหมุนสินค้าให้ดูฝา กดเปิดแล้วปิด","seconds":4,"say":"พกง่าย ไม่หกเลย"},{"motionPrompt":"She smiles and sets the product on the wooden table. Handheld phone footage, slight natural shake; nothing else about the camera changes.","motionPromptTh":"เธอยิ้มแล้ววางสินค้าบนโต๊ะไม้","seconds":3,"say":"ตอนนี้ลดเหลือร้อยเจ็ดสิบสี่บาท"}]}]}`}, nil
	}

	// A single take (see singleTakeRules): one shot told as five beats, the middle ones with no line.
	if strings.Contains(req.System, "FORMAT: SINGLE TAKE") {
		return generate.LLMResult{Text: `{"title":"Fake single take","scene":"A sunny living room with a sofa and a rug.","sceneTh":"ห้องนั่งเล่นแดดส่อง มีโซฟาและพรม","shots":[{"picturePrompt":"The lead character sits on the rug next to a canvas bag.","picturePromptTh":"ตัวเอกนั่งบนพรมข้างถุงผ้า","endPicturePrompt":"","endPicturePromptTh":"","beats":[{"motionPrompt":"The lead character sniffs the bag. Static camera, no zoom.","motionPromptTh":"ตัวเอกดมถุง","seconds":3,"say":""},{"motionPrompt":"It pulls out a toy and shakes it. Held still at this angle.","motionPromptTh":"ดึงของเล่นออกมาเขย่า","seconds":3,"say":""},{"motionPrompt":"Hard cut to a low camera on the rug: the toy lands in front of the character. Held still at this angle.","motionPromptTh":"ตัดไปกล้องต่ำบนพรม ของเล่นตกตรงหน้าตัวเอก","seconds":3,"say":""},{"motionPrompt":"The character grabs the toy and runs off. Static camera, no zoom.","motionPromptTh":"ตัวเอกคาบของเล่นแล้ววิ่งออก","seconds":3,"say":""},{"motionPrompt":"The character lies down with the toy. Static camera, no zoom.","motionPromptTh":"ตัวเอกนอนกอดของเล่น","seconds":3,"say":""}]}]}`}, nil
	}

	n := 3
	if m := shotsLine.FindStringSubmatch(req.Prompt); m != nil {
		n, _ = strconv.Atoi(m[1])
	}
	var shots []string
	for i := 1; i <= n; i++ {
		// Shot 1 chains into shot 2 (it has an end prompt); the rest cut.
		end, endTh := "", ""
		if i == 1 && n > 1 {
			end = "Only the fake cat's pose changes in fake shot 1."
			endTh = "เปลี่ยนเฉพาะท่าของแมวจำลองในช็อตจำลองที่ 1"
		}
		// The narration only matters in explainer mode (the parser ignores it
		// otherwise). Each has a different length, so the shots get different
		// lengths; it starts with a Thai word and holds no Latin letters.
		narration := "ช็อตจำลองนี้อธิบายเรื่องหนึ่งอย่างสั้นๆ" + strings.Repeat(" และอธิบายต่อไปอีกนิด", i%3)
		if strings.Contains(req.System, "BEATS IN EVERY SHOT") {
			// Every shot told as three beats (the owner asked for beats in each shot); no end picture.
			shots = append(shots, fmt.Sprintf(
				`{"picturePrompt":"Fake picture prompt for shot %d.","picturePromptTh":"พรอมต์ภาพจำลองของช็อต %d","endPicturePrompt":"","endPicturePromptTh":"","beats":[{"motionPrompt":"Fake beat one of shot %d. Static camera, no zoom.","motionPromptTh":"จังหวะที่หนึ่ง","seconds":3},{"motionPrompt":"Hard cut to a closer view in shot %d. Held still at this angle.","motionPromptTh":"ตัดไปใกล้ขึ้น","seconds":3},{"motionPrompt":"Fake beat three of shot %d. Held still at this angle.","motionPromptTh":"จังหวะที่สาม","seconds":3}],"narrationTh":"%s"}`,
				i, i, i, i, i, narration))
			continue
		}
		shots = append(shots, fmt.Sprintf(
			`{"picturePrompt":"Fake picture prompt for shot %d.","picturePromptTh":"พรอมต์ภาพจำลองของช็อต %d","endPicturePrompt":"%s","endPicturePromptTh":"%s","motionPrompt":"Fake motion for shot %d. Static camera, no zoom.","motionPromptTh":"การเคลื่อนไหวจำลองของช็อต %d กล้องนิ่ง ไม่ซูม","narrationTh":"%s"}`,
			i, i, end, endTh, i, i, narration))
	}
	text := `{"title":"Fake draft","scene":"A fake sunny room with a sofa and a window.","sceneTh":"ห้องจำลองที่แดดส่อง มีโซฟาและหน้าต่าง","shots":[` + strings.Join(shots, ",") + `]}`
	return generate.LLMResult{Text: text}, nil
}
