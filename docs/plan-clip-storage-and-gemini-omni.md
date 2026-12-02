# Plan: stored clips with an expiry, and Gemini Omni 1.2 Flash as a video model

Written 2026-11-30, updated 2026-12-01 (see "NEXT STEPS" just below). Built so far: the rule change (P0) and the PoCs (P2). Every step says what it
costs, what it needs from the owner and what must be asked first.

**สรุปภาษาไทย:** กฎใหม่คือ "เก็บคลิปได้ แต่ต้องมีวันหมดอายุ" ที่เก็บ = ดิสก์ของเครื่องที่รัน api/worker (ตอนนี้คือเครื่องของเจ้าของ) อายุเริ่มต้น 30 วัน
ลำดับงาน: P1 เก็บคลิป (ถ้าเล็กพอ) → P2 ทดสอบ Omni ด้วยสคริปต์ (เจ้าของสร้างคีย์ Google เอง) → P3 ต่อ Omni เข้าแอป → P4 ปรับ Draft/Workflow ให้ใช้รูปอ้างอิงตัวละคร

## NEXT STEPS (updated 2026-12-01, after both PoCs): the order to work in

**UPDATE 2026-12-02:** everything below is built. What was learned on real clips: a 14 s clip with the first frame plus a reference picture is refused (`INVALID_ARGUMENT`), without the reference it is made; the per-shot `clip_refs` choice (auto / first frame only / references) is in (CLAUDE.md "Omni clips: reference pictures or the picture made for the shot"). **Next experiment, owner to run with real money: `generation_config.video_config.task = "reference_to_video"`** (see the "Right now" block of CLAUDE.md for the open questions and where the code goes).

**UPDATE 2026-12-01 (later): P1, P3a, P3b, and now P4 are BUILT** (see CLAUDE.md: "Stored clips", "Gemini Omni 1.2 Flash as a video model", "Single take", and "P4 and the Explainer on Gemini Omni"). What is left is real-money checking and the owner's list in item 6 below; the sentence "Nothing of P1, P3, P4 is built yet" is out of date.

Status (as first written): P0 done, **P2 done** (cat test + timecode-cut test passed, about $1.26) and the **owner's own Thai product-review PoC passed** (cuts, product, face, Thai speech all fine, one sample).
So the decision rule below ("if test 1 is good, continue with P3") is met: **Omni is going into the app.** Nothing of P1, P3, P4 is built yet.

1. **P1 DONE 2026-12-01 (clip storage; folder chosen in Settings).** Was: No dependency, no money, no owner input. Do it first because Omni returns the video as inline base64 (no link that lives 7 days), so P3 needs the store.
   One PR. Needs the `ALTER` on the dev DB and api + worker restarted.
2. **Ask the owner before P3 (two things, both cheap):** (a) the exact text of his Thai product-review prompt (the timecoded shape with a spoken line per shot), so the generator copies a prompt that is known to work;
   (b) his yes to store the Google key in Settings (`geminiApiKey`, like the fal key; never sent to the assistant, entered in the app).
2b. **2026-12-01: the owner chose to trust his own prompt and skip a second PoC; the key box, P3a and the spoken line of P3b are BUILT (see CLAUDE.md "Gemini Omni 1.2 Flash as a video model", with the audit of Draft/Workflow). Next: the gaps listed there (a Draft "Review/UGC" format first).**

3. **P3a, Omni as a plain video model (PR 1):** key in Settings, registry entry, `generate/gemini_omni.go` (inline result via `Result.Data`), reference pictures of the cast and the product (max 6), 9:16 / 16:9 only,
   cost from `usage` tokens into `generations.cost_usd`, tests with a fake HTTP server only. Then ONE real clip through the app with the owner's yes (about $0.70) to compare with the script's bill.
4. **P3b, spoken line per beat (PR 2):** beats get an optional Thai `say`, written into the timecoded prompt; a one-shot "whole review in one clip" path for product videos (reopens the product work shelved on 2026-11-30: **ask the owner first**).
5. **P4 (PR 3):** `video_shots.cast_ids`, Draft/reviewer relax the "must be in the start picture" rule for characters that have reference pictures.
6. **Still owed by the owner / real-money checks (not blocking the code):** the real Google bill of the two PoC clips (compare with the 5,792 tokens/s estimate), whether the prompt can stop the unwanted cut and light change seen in test 1
   ("same lighting, same room, no cuts"), the price and numbers said aloud in Thai, the exact logo on the product, a second sample of the Thai review (is it steady?), rate limits.
7. **Parked, unchanged:** clips are stored only after P1; Kling `elements` A/B, Shopee Phase 3B, YouTube statistics, go-live cleanup (see CLAUDE.md "Open items").

## Decisions already made by the owner (2026-11-30)

1. **Where clips are kept: the local disk of the machine that runs the api and worker** (today the owner's own PC). Not R2 yet; the code must hide the place behind
   one small interface so R2/S3 can replace it at go-live without touching the callers.
2. **Retention: 30 days** from the moment the clip is stored (default; a setting; a clip can be renewed).
3. **The old rule is replaced** ("never store full video files"): clips ARE stored, always with an expiry. Thumbnails/pictures stay in Postgres as before.
4. The owner is creating the Google account, a paid Gemini API key and the billing (prepaid, minimum about $5). **The key is never sent to the assistant**: it is read
   from an environment variable by the PoC script (P2) and later entered in Settings (P3).
5. P2 (the PoC) is run by the owner or the assistant on 2026-12-01 with the owner's yes for the cost (about $2-3). P3 and P4 are implemented on 2026-12-01 after the PoC.

## P0 (done with this document): the rule

`CLAUDE.md` Stack section now says: finished clips may be stored, always with an expiry (default 30 days, local disk first). `DEPLOY.md` has the production note.
A stored copy is a COPY: the row (prompt, cost, history) stays after the file expires, and the screen then says "file expired" and falls back to the provider link while
that still works.

## P1: store finished clips with an expiry (local disk). **BUILT 2026-12-01: see CLAUDE.md "Stored clips" (the folder is chosen in Settings -> Storage, not only by env var).** Effort: medium (about 300 lines + 4 small screen changes). Cost: disk only. Ask first: nothing (no dependency).

Why: fal links live "at least 7 days"; Gemini states no lifetime for its files (stored interactions are kept up to 7 days). Takes, Play-all and the zip export break
when a link dies.

Design:
- **Config:** `CLIP_STORE_DIR` (default `./data/clips`, added to `.gitignore`; the folder is created on start). Setting `clipRetentionDays` (default 30, 1-365) in
  the Settings table, shown in Settings -> Spending or a new "Storage" box.
- **Schema:** `generations.stored_path text NOT NULL DEFAULT ''` (relative to the store dir) and `generations.stored_until timestamptz` (NULL = not stored).
  Existing DBs: `ALTER TABLE generations ADD COLUMN IF NOT EXISTS stored_path text NOT NULL DEFAULT '', ADD COLUMN IF NOT EXISTS stored_until timestamptz;`
- **A tiny interface** `clipstore.Store { Put(id, r io.Reader) (path string, err error); Open(path) (io.ReadSeekCloser, error); Delete(path) error }` with one implementation
  `DiskStore` (writes to a temp file then renames; refuses a path that escapes the dir; size cap 300 MB). R2 later = a second implementation.
- **Worker:** after a clip succeeds (`generations/runner.go`, where the output link is saved) download it (HTTP GET, 3 min timeout) into the store, then set
  `stored_path` and `stored_until = now + retention`. A failed copy is only logged: the generation stays a success with its provider link. For Omni (P3) the bytes may
  arrive inline (base64): the generator then returns the bytes and the runner stores them directly (add a `Result.Data []byte`).
- **API:** `GET /generations/{id}/video` serves the stored file with `http.ServeContent` (Range requests, so `<video>` can seek), 404 if never stored, **410 Gone** if
  expired; behind the normal session cookie. `POST /generations/{id}/keep {days}` renews (sets `stored_until = now + days`). The attempt DTO gains
  `storedUrl` (the route above, only while not expired) and `storedUntil`.
- **Expiry job:** a goroutine in `cmd/worker` (every 6 h): `SELECT id, stored_path FROM generations WHERE stored_path <> '' AND stored_until < now()`, delete the file,
  clear `stored_path`. Log how many were removed. (With R2, a bucket lifecycle rule replaces this job.)
- **Screen:** one helper `clipSrc(attempt)` = `storedUrl || output`, used by `ShotPlayer`, `TakesModal`, `PlayAll` and `ClipList`; the shot card shows "เก็บถึง <date>"
  with a "ต่ออายุ 30 วัน" button, or "ไฟล์หมดอายุแล้ว" (and the provider link while it works). The zip export (`videos/export.go`) reads the stored file first and the link second.
- **Tests:** DiskStore (put/open/delete, path escape refused, size cap), the 200/206/404/410 of the route, the expiry job on a throwaway DB, `clipSrc` smoke test.
- **Not covered:** a backup of the folder, a quota for the whole folder (show its size in Settings later), and the production disk (a Docker volume in
  `docker-compose.prod.yml` when go-live comes).

## P2: PoC of Gemini Omni 1.2 Flash (a script, not the app). **DONE 2026-12-01: tests 1 and 2 passed (about $1.26); 3 and 4 skipped (the owner heard the sound and will run his own Thai PoC). Results: `CLAUDE.md`, section "PoC of Gemini Omni 1.2 Flash".** Effort: small. Cost: about $2-3 on the owner's Google billing. Ask first: YES (spends money).

Needs the owner's key in an environment variable (`GEMINI_API_KEY`), set in the shell that runs the script; the script never prints it and nothing is written to the repo.
Put the script and outputs in the scratchpad, not the repo. Start by re-reading `https://aistudio.google.com/docs/omni` (the exact `response_format` shape was
read from a summary, so confirm it before the first paid call). Prices: 720p about $0.07 per second (billed by output tokens, 5,792 tokens per second at 720p, $12 per
million), so a 10 s clip is about $0.70; read the real cost from the response `usage` and from Google Cloud Billing.

Endpoint (Gemini API): `POST https://generativelanguage.googleapis.com/v1beta/interactions`, header `x-goog-api-key`, body `{model: "gemini-omni-1.2-flash",
background: true, input: [ {type:"text"|"image", ...} ], response_format: {type:"video", aspect_ratio:"9:16", duration:"10s", resolution:"720p"}}`, then poll
`GET .../interactions/{id}` until `completed`; the video comes back as base64 in `steps[].content[].data` (or a file URI if `delivery: "uri"`).
Images are `{"type":"image","data":"<base64>","mime_type":"image/jpeg"}`. There is no role field: roles go in the prompt ("use image 1 as the first frame").

Tests (stop after any one that fails badly; each is about $0.4-0.7):
1. **A character that enters mid-clip (the Soju shot 2 problem).** Image 1 = the under-the-table picture (no cat in it), images 2-4 = three cat references (the ids
   that were checked on 2026-11-30: `aee54ce9`, `d59f59ff`, `c26a986b`, exported from the dev DB). Prompt: first frame = image 1; the cat from images 2-4 jumps down
   from the table into the frame and walks to the glass door; one continuous shot. 10 s, 9:16, 720p. **Judge:** is it the SAME cat as the references?
2. **A cut inside one clip.** The bear start picture; prompt `[0-4s] ... [4-8s] Cut to a low camera inside the sink looking up ...` (the PoC that worked on
   Kling 4.0, 2026-11-29). **Judge:** a real hard cut, same bear?
3. **Audio.** Same as test 1 with "No dialogue. No music." **Judge:** is there still sound, what is it, can it be ignored (the app mutes in the editor)?
4. **Thai speech (only if 1-3 are good).** A 6 s clip of a person saying one short Thai sentence. **Judge:** is it Thai at all, how wrong? (Docs: English fully
   supported, other languages not evaluated.) If it is bad, Omni stays a silent-clip model + ElevenLabs voice, as today.
Record for each: the real size of the output (9:16 = 720x1280?), render time, inline or URI, the real bill, the SynthID mark, and whether Google refused anything
(images of recognisable people are not allowed; a cartoon owner should be fine). Write the result into `CLAUDE.md` like the Kling 4.0 PoC.

**Decision after P2:** if test 1 is good, continue with P3 (the reference images are the point). If tests 1 and 2 are both bad, stop: Omni is only a cheaper Kling then.

## P3: Omni as a video model in the app. Effort: large (backend generator + pricing + settings + screen). Cost: only what the owner generates. Ask first: YES for the paid key being stored (a new secret in Settings, like the fal key).

1. **Settings:** `geminiApiKey` (same pattern as `falApiKey`: read fresh on every run; never returned to the browser). A "Google AI" box in Settings -> Keys.
2. **Registry (`studio/models.go`):** `ModelGeminiOmni = "gemini-omni-1.2"`, wire `geminiomni`, label "Gemini Omni 1.2 Flash (720p)", lengths 3-15, **9:16 and 16:9
   only** (`AspectRatios`; the other shapes are refused as for Veo), `USDPerSecond` 0.07 with `ConfirmedSilent` false until a bill is seen, `SoundFixedOn` true (no switch
   to turn the audio off: mute in the editor, as for Kling 4.0), `NoLiveCompare` true (no fal price check), `EndPicture` true but **3-10 s only with an end picture**
   (a length rule to add), `MultiPrompt` false (cuts are written as timecode text, see 6), new capability `ReferenceImages` (max 6 pictures, max 3 per character, max 2
   characters). The pricing reply (`/studio/pricing`) and `lib/types.ts` get the new fields.
3. **Generator (`generate/gemini_omni.go`):** `Request` gains `ReferenceImages []RefImage{Data []byte, Mime string, Label string}`; build the `input` list (text first,
   then the pictures in a fixed order, the prompt naming them "image 1 is the first frame; images 2-4 are Soju, the cat"); `POST /v1beta/interactions` with `background:
   true`; poll every 5 s up to 20 min; decode the base64 result and return it as `Result.Data` (the runner stores it, see P1); map errors (blocked content, 429, quota/prepay
   empty) to readable messages. Table tests with a fake HTTP server; **no real call in tests**.
4. **Runner/worker:** pick the generator from the model's wire; the daily limit and the dashboard already read the model's list price. Add the Google cost to
   `generations.cost_usd` from the response usage (output tokens x $12/1M) because there is no fal billing lookup for it.
5. **Who is in the shot (server side):** Omni needs the pictures of the characters in THIS shot. The browser decides it today (`castForShot`, a name match in
   `lib/workflowPictures.ts`). Cleaner: a column `video_shots.cast_ids uuid[]` (the video-cast members that appear in the shot) filled by the picture step and editable on
   the shot card (this is the "characters in the shot" idea taken from ViMax, and the QC checks want it too). `planClip` then loads those members' pictures (up to the
   limits above) and the style frame is NOT sent as a video reference (it is for pictures).
6. **Beats on Omni:** a shot with beats is sent as ONE prompt with timecodes (`[0-4s] ... [4-8s] ...`) and "no cut inside a beat"; the length is the sum (max 15 s). Add a
   flag so `MultiPrompt` means "beats allowed" (both Kling 4.0 and Omni) and a `BeatsStyle` ("multi_prompt" or "timecodes").
7. **Screens:** model list entry, key box, the shot card shows the reference pictures that will go along (with a way to untick), the price line, "file mute" reminder.
8. **Docs/tests:** a CLAUDE.md section with what is verified; unit tests; one real clip through the app with the owner's yes.

### New input for P3 (owner's PoC, 2026-12-01): a whole product review in ONE clip, with Thai speech

The owner made a 10 s Thai product review by hand in AI Studio (three timed shots, a Thai line per shot, one reference picture of the product) and judged it good: cuts, product and face stay the same, Thai speech works. So P3 should treat Omni
as a clip model that can also SPEAK, not only as a cheaper silent model:
- **A beat gets an optional spoken line** (`say`, Thai) next to its prompt and seconds. The generator writes the timecoded prompt `[0-3s] <action>. The woman says in Thai: "<line>" [3-7s] ...` (shape taken from the owner's prompt; ask him for the exact text before coding).
  The screen shows the line under each beat and the total words; the Draft writer may fill it in a product or talking format; numbers in a line are written out in words (the owner's prompt did: "ร้อยเจ็ดสิบสี่บาท").
- **A video can then be ONE clip** (one shot with 2-4 beats, 3-15 s) instead of three shots: no per-shot pictures, no separate voice-over, no lip-sync model. Keep the multi-shot path for films with several places.
- **A product reference picture goes along** (the catalog product's labelled pictures, max 6 in all with the character references); `Product` already has labelled pictures.
- **Checks before posting (the owner's job, the screen should remind him):** the price and numbers said aloud, the exact logo/text on the product, and that the product looks like the real one (advertising rules); the clip has SynthID.
- The product-video work that was shelved on 2026-11-30 (the Meta AI app does it free by hand but has no API) can be reopened on this path; ask the owner before starting it.
- Cost: about $0.07 per second at 720p, so a 10 s review is about $0.70 against about $1.3 per 8 s Fabric shot.

## P4: use the references in Draft / Workflow. Effort: medium. Cost: none.

- For a video on Omni, the writer is told that the clip model RECEIVES the characters' pictures: a character may enter the frame mid-clip (the "must be in the start
  picture" rule from 2026-11-30 is relaxed for characters that have reference pictures); the picture-vs-clip check (reviewer + lint) then only warns for a moving
  character with NO reference picture.
- Draft returns, per shot, which cast members appear (names from the video's cast): stored in `video_shots.cast_ids` (P3 item 5). The pictures step uses it
  instead of the name guess.
- Keep the Kling rules unchanged for the other models.

## Open points / risks to keep in mind

- **Conflicting docs:** reference images 6 (Gemini API page) vs 10 (Vertex page); extension total 30 vs 40 s. Use 6 and 30 until a test shows more.
- **Thai audio is not evaluated by Google.** The app plan keeps Thai narration on ElevenLabs.
- **Recognisable real people are refused** in uploaded images; cartoon cast is fine; a real-photo cast member might be refused.
- **SynthID** is on every clip (cannot be removed); acceptable for the owner's use but say it in the screen.
- **Retention:** stored interactions last 7 days; the output file lifetime is not stated, so download right away (P1 does it).
- **1080p/4K are upscaled**, so stay on 720p.
- **Prepaid balance:** when the balance reaches zero Google refuses requests: show the message plainly; keep a low balance and top up by hand (a natural spending cap).
- The 1.1 -> 1.2 redirect on 2026-12-03 does not matter: we only use `gemini-omni-1.2-flash`.
- Sources: the Omni guide (https://aistudio.google.com/docs/omni, moved from ai.google.dev), the Omni 1.2 Flash model page and the reference-images and first/last-frame
  pages on docs.cloud.google.com (Gemini Enterprise Agent Platform), the pricing page (https://aistudio.google.com/docs/pricing), the billing guide
  (https://ai.google.dev/gemini-api/docs/billing). Parts of those pages were read as summaries: re-read the request shape before the first paid call.
