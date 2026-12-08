# Project: AI Content Management Platform

Personal-use content management system for creating and distributing AI-generated
video content across multiple channels/profiles and social platforms. Deployed to cloud.

## Current state & how we work (read this first; updated 2026-12-06)

**What exists:** profiles with a **generator** (text / fal / google) and a video style (3d / 2d / realistic), a **cast library**, a style frame,
look notes, tone and pacing; a Videos tab where a video is an ordered list of shots (or ONE shot told as timed **beats** that cut inside a
clip), each with a Thai/English prompt pair, a starting and an end picture, a Thai narration or spoken line, a length, who is in it, and clips
made by a **video model chosen per video**: fal (Kling v3, Kling 4.0, Veo 3.1, Seedance 2.0), talking shots (Fabric / OmniHuman lip-sync) or
**Google Gemini Omni 1.2 Flash** (own key and bill, reference pictures, spoken Thai lines, clips stored on disk with an expiry).
"Draft with AI" (general / product / film / explainer / review (UGC) / single take, optionally from the owner's source material, with
"ทำต่อทีละขั้น (Workflow)" for a step-by-step Caster → scene → pictures → clips run on every style), "ให้ AI แก้ช็อตนี้", "ตรวจด้วย AI", the
fit of a draft to its cast, the scene and its sound kept once on the video, pictures kept when a dialog closes, play-the-whole-video and
one-click zip export. Posting to YouTube, the Shopee catalog (manual; no API yet), the dashboard, the daily spending limit, the credit pills
(fal, Gemini), Code films (finished films made with Lemo-Opuscar: import, watch, post, rebuild, and edit by asking Claude Code from the web)
are done. Each feature has its own section below with what is VERIFIED and what is NOT (the "Not verified" lines are
the real to-do for the owner: most were only tried with the fake model).

**Where to look:** Draft / modes / prompts → "Realistic style and the Cast", "Prompt rules…", "Explainer draft", "2D drafts…",
"Draft from the owner's source material", "The scene is kept once…", "ให้ AI แก้ช็อตนี้", "ตรวจด้วย AI". Voice → "The 2D style and Thai
voice-over", "Thai voice samples", "Narration and the voice-over of a shot". Pictures → "Phase 4" items 4 and "Pictures made for a shot…".
Editor/export → "Shot card sections…", "Play the whole video and hand the clips to the editor". Money → "Price check, daily limit…". Films made outside the app → "Code films…".

**Right now (2026-12-05; for a session picking this up mid-work, e.g. from the owner's phone; refresh or delete this block when it is stale):**
- *Dev machine:* the dev DB has every `ALTER` up to the Code films phase 3 block (`code_film_edits`) at the end of `db/schema.sql` (2026-12-04). api + worker run in real-key mode from `main` (restart both after pulling Go changes; the dev windows are titled 'ACMP api' / 'ACMP worker' / 'ACMP web'). PRs #133–#164 are merged: one Draft dialog for Draft and the Workflow, call names for the cast, the channel's tone and pacing, redrawing a real photo in the profile's style, spoken lines that fit their beat and Draft shortening them, video and profile cards, sound of a place and music for Omni, text in pictures, fitting the shots to the cast, the Omni voice-over and clock-hand rules, an explainer of one shot, the director's rules, the Caster's call names and real photos, **Code films phase 1** (#160) and **phase 2, rebuild from the app** (#162; mars-water was rebuilt from the app as v2) and **phase 3, edit a film by asking Claude Code** (#163; #164 adds the Claude login of this machine as a way to pay). No open PR. Settings → Code films → film root folder is `H:\Workspace\opuscar-project`. Untracked files in the repo root and `docs/ui-proposal*.html` are the owner's old notes: ignore.
- *Gemini Omni, what the owner learned with real money (2026-12-02):* an Explainer's voice-over **works well**; a 14 s clip with the first frame plus a reference picture is refused (`INVALID_ARGUMENT`); `task = reference_to_video` WITH a first frame was accepted but mixed the reference's background in (removed); `clip_refs` now has only `auto` and `refonly` (references only, the opening told in words: works for one shot, continuity across two shots NOT yet tried). Details in "Omni clips: reference pictures or the picture made for the shot".
- ***Code films phase 3: first real edit done (2026-12-05), in LOGIN mode*** (the owner's Claude Pro; see "Code films…", the bullet "First real edit"): login mode works; the request "make an English version" ran 58 turns (≈ $0.84 of quota, no money), Claude turned the folder's narration and subtitles into English and the VOICE=1 build voiced all 16 lines, then **failed on the Thai speech check of 2 lines, a false alarm** (Whisper writes "45", the line says "forty-five"). **mars-water's folder now holds Claude's English change; the owner must choose:** ask a follow-up in the app ("add an `asr` field to v6 and v13 with what Whisper heard, then fit the VO table to vo/dur.json"), have the assistant fix the two files by hand, or Revert #1 (back to Thai). Still to try: the API-key mode, the second Claude pass after a VOICE=1 build (never reached), a build sometimes fails at once with the renderer's "page.screenshot: Protocol error" (seen twice, each the first build after the worker started; the next build of the same folder passed): not understood. A real YouTube post of mars-water is waiting for the owner to connect a channel of "Space 101".
- *Other open items:* the reviewer ("ตรวจด้วย AI") does not know spoken lines; Omni's real speaking speed against the 11 characters/second guess; the real Google bill against the $0.07/s estimate; most features of 2026-12-02..04 were tried only with the fake model (each section's "NOT verified" line).
- *The history block below (2026-11-29) is kept for the record: it is superseded where it disagrees with the above.*

**(History) Right now, 2026-11-29 night:**
- *Merged today (all by me except #68, which the owner merged):* #68 the Workflow, #69 the video model belongs to the video, #70–#72 talking shots (a lip-sync model
  makes a person say the voice-over; fal needs the audio AND the picture uploaded as links), #73/#74 UI fixes (rendering pill, Compare takes), #75 a talking clip plays with
  its own sound, #76 a 0.4 s lead-in of silence before the voice-over (owner: "just right"), #77–#81 docs. Details are in each section below.
- *Talking shots, where it stands (owner's verdicts, real money):* **Fabric 1.0 has the most natural mouth** (better than OmniHuman 1.5, and better than video → video:
  the owner heard `veed/lipsync` on a speaking Kling base and said the mouth does not match, "Fabric still wins"; Kling LipSync cuts the voice to the video's length).
  So Fabric is the first (default) lip-sync model, the 2-step "Kling base + VEED" kind is NOT going to be built, and `studio/lipsync.go` keeps OmniHuman as the second
  model (it has a `prompt`, whether that steers gestures is untested). Still open: the real bill of the Fabric/OmniHuman clips to confirm the prices (billing lags:
  `POST /credits/fal/costs` or the Cost column), the gesture-prompt test on OmniHuman, the film mix with Kling shots (sizes: see "Owner's verdict on the lead-in").
- *Waiting for the owner:* (1) DONE 2026-11-29, see "The frame shape belongs to the video"; (2) the product-mode plan: start with
  on-screen text written by the AI and moved in CapCut, or automate; which product to pilot; (3) results of the Workflow test plan; (4) whether to run a PoC of Kling 4.0 and
  Seedance 2.0 Fast (about $2) before building them as options (plan in the Video models section; PR A, the schema widening to 30 s, is free and can go first).
- *The owner's dev machine:* the dev DB has every `ALTER` up to `video_shots.lipsync_model`; api + worker run in real-key mode from the working tree; restart both after pulling Go
  changes. The old untracked `aowjing-video-pipeline-handoff.md` in the repo root is a stale note from 2026-11-26: ignore it. Scripts that call fal outside the app (the PoCs)
  are not covered by the daily limit nor listed in Generations.
- *Starting from another machine:* clone, read this file; no secrets are in the repo (the fal key is entered in the app's Settings); a new database from `db/schema.sql` has every
  table and column.

**Waiting for the owner (2026-12-06):** (1) mars-water's English change: ask a follow-up in the app (add `asr` to v6 and v13, fit the VO table), have the assistant fix the two files, or Revert #1 (see "First real edit"); (2) the ElevenLabs deadline below (26 days left); (3) the real-money tests in the list below.

**Dev database:** (the app runs every feature against it) every `ALTER TABLE` / `CREATE TABLE` named in the sections below has been applied to the owner's dev DB (the last
ones: the Code films phase 3 block at the end of `db/schema.sql`, `code_film_edits` and `code_film_edits.auth`, 2026-12-04). A new database from `db/schema.sql` has them all.

**Open items (the one list):**
- *The Workflow (one Draft dialog, every style) is tried with real money only on realistic profiles* (see its section): on 3d / 2d, and for the
  whole path (is the proposed cast sensible, do the cast and scene pictures keep the shots consistent, what does one whole run cost), the app
  asks at every paid step.
- *Owner to try, with real money, the app asks first:* a talking shot (see "Talking shots": the first test is in its NOT-verified list); a real Explainer draft (Thai-only narration, starts with a Thai word, within the
  budget) with source material; "ให้ AI แก้ช็อตนี้" on a bad shot (e.g. shot 3 of "ลดน้ำหนักแต่น้ำหนักขึ้น"); "ตรวจด้วย AI" on a real draft
  (does it find real problems or invent them?); a real voice-over, to measure real seconds against the 11 characters/second guess
  (`studio.SpeechCharsPerSecond` in Go and `SPEECH_CHARS_PER_SECOND` in `lib/narration.ts`: change BOTH); a real 2D clip (does Kling keep
  the picture flat? about $1–3); Kling `elements` A/B (about $0.84).
- *Decision:* the profile "Calorie Deficit" has **sound on** (Kling with audio ≈ 1.5× the price, audio only Chinese/English); a narrated
  profile should normally have it off (profile form).
- *Deadline:* ElevenLabs "Default" voices (Rachel, Sarah, Roger, Chris) expire **2026-12-31**; test an Infinity/library voice through the
  custom voice field and keep the narrator a setting.
- **Gemini Omni (built 2026-12-01..03; the plan is in `docs/plan-clip-storage-and-gemini-omni.md`, kept as the record):** P1 clip storage, P3 Omni as a video
  model, spoken lines per beat, product and cast references, review / single take / explainer on Omni and the sound of a place are all built; see their sections.
  Still open: the real Google bill against the $0.07/s estimate, Omni's natural speaking speed (11 characters/second is a floor), whether a character
  and a place hold across two shots in `refonly` mode, and a real review draft from a real model.
- *Backlog, nobody asked yet:* pronunciation dictionary per profile and an ElevenLabs `stability` option (only if voices stay off);
  captions (SRT; check whether fal has a speech-to-text endpoint first); LLM and voice costs are not in the daily limit or the dashboard;
  YouTube statistics (Phase 2 item 4); Shopee Phase 3B (blocked on an Affiliate account: see its notes under Phase B); a single joined video file (needs ffmpeg: ask).
- *Before go-live (owner postponed it):* clear the dev test rows (targeted, by id), rotate the leaked Google OAuth secret, login rate
  limiting, DEPLOY.md is stale on "thumbnails in R2" (images are in Postgres).

**How we work (the owner's standing rules):**
- Reply to the owner in Thai; explain Go idioms in a line. Never ask for or paste secrets in chat (the owner enters keys in the app).
- **Nothing that spends fal credits without the owner's yes.** To test a paid flow run the api (and worker) with `AI_FAKE_FAL=1`, then
  restart them normally. Delete only your own TMP test rows, by id; keep the owner's dev data.
- PRs target `main`, cut from fresh `origin/main`, small, never stacked (if a feature needs an unmerged PR, add commits to that PR).
  Put a PR's new section of THIS file before a different heading than other open PRs use, and keep lines added to shared files (route
  lists, import blocks, `VideoEditor.tsx`) apart from other open PRs', then test every merge order in a throwaway branch.
- **The owner lets the assistant merge its own PRs (since 2026-11-29):** only when GitHub says MERGEABLE/CLEAN and `go test ./...` and
  `tsc` pass; `gh pr merge <n> --merge`; never force or bypass; then sync main and tell the owner what merged and what needs them
  (a DB `ALTER`, an api + worker restart). Ask before adding a dependency.
- Restart BOTH api and worker after Go or schema changes. No Python on the owner's Windows machine; files are CRLF in the working tree
  and LF in git (`sed -i 's/\r$//'` before multi-line edits); `sqlc generate` leaves CRLF-only noise on other generated files (commit only
  what `git diff --stat` shows really changed). `local/integration` is a local-only branch (main + open PR branches) the dev app may run from.

## Stack

- **Frontend**: Next.js (App Router), TypeScript
- **UI library**: Ant Design (antd) — use its components for all admin
  screens (Table, Form, DatePicker, etc.) instead of building custom ones.
  Requires wrapping the app with `AntdRegistry` (from `@ant-design/nextjs-registry`)
  for the CSS-in-JS to work correctly with React Server Components — set this
  up as part of the initial Next.js scaffold, not later
- **Font**: Sukhumvit — keep using it across all new screens
- **Backend**: Go — router: chi or gin (keep it lightweight), DB access: sqlc
  (write raw SQL, generate type-safe Go code — prefer this over a heavy ORM
  since I'm still learning Go)
- **Database**: PostgreSQL
- **Queue/async jobs**: Redis + asynq
- **Object storage / files**: pictures and voice-overs live in Postgres for now. **Finished clips MAY be stored, always with an expiry**
  (owner's decision 2026-11-30, replacing the old rule "never store full video files"): default **30 days**, a setting, renewable per clip; the first
  store is the **local disk** of the machine that runs api + worker, behind one small interface so R2/S3 can replace it at go-live.
  The row (prompt, cost, history) stays when the file expires; the screen then says "file expired". **Built 2026-12-01: see "Stored clips".**
- **Auth**: DB-backed opaque session token, SHA-256-hashed in a `sessions`
  table, delivered as an `HttpOnly` cookie. Single admin from env. (Decided
  in Phase 1.)

## Architecture

- `frontend/` — Next.js app
- `backend/` — Go: `cmd/api` (HTTP server) + `cmd/worker` (asynq queue
  consumer), sharing `internal/`
- Backend and frontend are separate deployables, talk over REST/JSON +
  the session cookie
- Backend owns all business logic and DB access — frontend never talks to
  Postgres directly
- `db/schema.sql` is the single source of truth for DDL (feeds both the
  docker Postgres init and sqlc). No migration tool yet — schema changes to
  an existing DB need a hand-run `ALTER`.
- One-command local dev: `./dev.ps1` (repo root) starts Postgres + Redis,
  api, worker, and the frontend.

### Generator system

- Single `Generator` interface, multiple swappable implementations behind it
  — never write code elsewhere in the app against a specific provider
  directly
- `TextGenerator` — produces prompt text only, no external API cost. The
  base/fallback implementation.
- `FalVideoGenerator` — calls fal.ai (default model: Kling 3.0), produces an
  actual video. Same interface as `TextGenerator`. `FakeFalGenerator`
  (`AI_FAKE_FAL=1`) stands in for local dev without a key.
- The worker picks the generator per generation from the profile's
  `provider` field.
- `GeminiOmniGenerator` (Gemini Omni 1.2 Flash): a third provider, `google`, with its own key and bill; the clip comes back as bytes and is kept in the
  clip store (see "Gemini Omni 1.2 Flash as a video model" and "The Generator decides the video models"). The fal generator is frozen.
- Provider credentials (API keys/tokens) live in ONE central Settings
  table/screen, global — never duplicated per Profile. The fal.ai key is
  read fresh from that store on each run.
- Each Profile has a `provider` field selecting which Generator/model it
  defaults to — this is what future automation will read to decide how to
  generate for that profile

## Phase 1 (completed)

1. ✅ Auth — DB session cookie, single admin from env
2. ✅ Profile CRUD
3. ✅ Channel CRUD (nested under Profile, cascade delete)
4. ✅ Prompt template CRUD (tied to Profile)
5. ✅ Generate — runs a template through a provider + saves history
   (placeholder `MockGenerator`, replaced in Phase 2 item 1b)
6. ✅ Next.js UI for all of the above (antd, Sukhumvit font)

## Phase 2 scope (history: items 1–3 done, 4 not started; the work since is in Phase 3/4 and the sections below)

1. Generator system — ✅ **done**
   a. ✅ `Generator` interface
   b. ✅ `TextGenerator` (replaced `MockGenerator`)
   c. ✅ `FalVideoGenerator` (fal.ai, Kling 3.0) — real path needs a fal.ai
      key; verified end-to-end with `FakeFalGenerator`
   d. ✅ Central Settings screen for provider credentials
   e. ✅ `provider` field on Profile
2. ✅ **done** — Background job queue (Redis + asynq). `POST /generations`
   enqueues; `cmd/worker` runs it; the UI polls for the result.
3. ✅ **done** — Connect ONE platform for posting: YouTube OAuth connect
   (per Channel) + manual publish of a video generation. Uploads from an
   unverified Google project stay private until verified.
4. ⬜ Basic statistics pulling from that one platform's analytics API,
   thumbnail only, no full video storage.

## Phase 3 scope — Shopee products ("ปักตะกร้า") — Phase A done, B blocked

Attach up to **2 Shopee products per clip** so videos can carry affiliate
baskets. Decisions made with the owner:

- **Central catalog**, not per-profile: a product (link, price, commission)
  belongs to the product, not to a channel persona. One Products page; any
  profile's clip can pick from it.
- Products attach to a **generation** (the clip), max 2, enforced in the DB
  (position 1–2, unique per clip) and in the API.
- **Platform-agnostic:** the placement belongs to the clip, not a channel.
  Each platform renders it its own way — YouTube: a product block in the
  description + a checklist for tagging in YouTube Studio (no API for
  tagging has been found; verify); Facebook etc. later: links in the caption.
- No Shopee account yet, so phase A is manual: paste the product URL and
  your own affiliate link. Never scrape Shopee.
- An affiliate disclosure line goes on every description that has products.

Phase A — ✅ **done**, verified live against Postgres:
- catalog (table, Shopee link parser, CRUD API, Products page with search
  and "where is it pinned")
- pin up to 2 products to a clip (`generation_products`, cap enforced by the
  primary key), from the Generations row or when pressing Generate
- prompt templates can use `{{product.name}}` / `.price` / `.note` (and
  `{{product2.…}}`); the products are chosen at Generate time
- publish dialog: editable product block (Thai, with an affiliate disclosure
  when any link is an affiliate link) + a "Tag in YouTube Studio" checklist

Phase B — ⬜ blocked on a Shopee Affiliate account + Open API credentials
(and the Thai docs, which have not been read yet — don't code the client
from third-party descriptions): API client with credentials in Settings,
auto-fetch product info, affiliate short links with the upload id as subId,
conversion stats. Also not built because nothing consumes it yet: a Facebook
caption renderer (sits beside `internal/youtube/block.go` when Facebook is
connected).

**What the owner needs to know before signing up (research 2026-12-05, from Shopee's own terms and help pages; nothing was tried on a real account):**
- *Account:* register at the Shopee Affiliate programme (TH), finish the registration (profile, channels, payout details) within 3 months; payout
  every 2 weeks, minimum 100 baht. Email or Google sign-up exists, but a phone number may still be asked later (verification, payout). The
  owner was advised to use a SEPARATE account from the one that buys: no commission is paid on purchases made through one's own link (terms 7.7).
- *Rules that touch this app (terms of 20 Jan 2026):* promote only from one's own channels (8.1; a Facebook one must be a Fan Page); no bots, no
  scraping (8.5), no clickbait, no brand keywords as ad keywords; product claims must obey the FDA and consumer-protection rules (8.2); content
  must show real creative effort (8.8: a bare re-post of the catalog does not qualify); the partnership may not be announced publicly without
  Shopee's approval (10.3). The affiliate disclosure line the app already adds fits these rules.
- *Open API:* its documentation (affiliate.shopee.co.th/open_api) is behind the affiliate login, so it has NOT been read. Third-party repos describe a
  GraphQL endpoint with SHA-256 signing; that is unverified and must not be coded from. Next step when the account exists: read the real docs,
  then write the client (credentials in Settings, like the other keys).

## Phase 4 scope — Video studio (3 styles) — approved and largely built (items below; later sections hold the newer work)

How a clip actually gets made. A **separate module** (`internal/studio`), not
tied to Shopee: each Profile picks a **video style** — `3d` (Pixar-like),
`2d`, `realistic` — and the style decides how its clips are produced.
Decisions made with the owner:

- **Start with `3d` on Kling, image-to-video.** 2D and realistic come after
  3D is proven. Style is stored on the Profile (`video_style`) and is
  separate from `provider` (`text`/`fal`).
- A style is a **recipe kept in one place** (registry), not scattered
  conditionals: model ids, the motion-prompt suffix (2D needs "flat shading,
  no 3D look"), and the audio route. Swapping a model should not touch
  handlers or the UI. Provider-specific code stays in `internal/generate`;
  credentials stay in Settings.
- **Workflow shape** (same for all styles): script/shot list → reference
  image → one approved keyframe per shot → image-to-video per shot (motion
  only in the prompt) → join + sound. The first version is **semi-manual**:
  the owner supplies the image URL (real product photo for Shopee clips, or a
  keyframe made elsewhere).
- **Thai voice-over:** none of the models' built-in audio is confirmed for
  Thai (Veo 3.1's documented languages exclude it). So clips are generated
  **silent** (`generate_audio: false` — the fal default is `true` and costs
  more) and Thai narration is added separately by TTS. Voice-over style only:
  no on-camera talking, there is no Thai lip-sync.
- Budget (prices are third-party figures, verify on fal.ai first): about
  $0.48 per 5 s shot and ≈ $2.9 per 30 s video on Kling v3 Standard without
  retakes; ≈ $4.4–5.8 with retakes. Show an estimate before generating.

Kling v3 image-to-video on fal (read from fal's model pages, 2026-11-26):
model `fal-ai/kling-video/v3/standard/image-to-video`; the image field is
`start_image_url` (not `image_url`); also `prompt`, `duration` ("3"–"15"),
`generate_audio`, `end_image_url`, `negative_prompt`, `cfg_scale`; output
`{"video":{"url":…}}`. Confirmed from fal's OpenAPI + queue docs (2026-11-26):
same queue pattern (`POST https://queue.fal.run/<model>`, `Authorization: Key …`,
use the `status_url`/`response_url` the submit reply returns — a hand-built URL
with the full model path gives 405); `start_image_url` is required; the image
may be a public URL or a base64 data URI (we only accept public https URLs);
limits 50 MB, min 300×300 px, aspect ratio 0.4–2.5; `duration` defaults "5" and
`generate_audio` defaults true. **Verified with a real key (2026-11-26):** one
5 s image-to-video clip from an uploaded picture (sent as a base64 data URI)
succeeded on `fal-ai/kling-video/v3/standard/image-to-video` with
`generate_audio:false`; the owner judged the clip OK. It cost **$0.42**
(= $0.084/s), so the budget above holds — the $0.14/s on fal's pricing page is
presumably the audio-on rate. The clip took ~8 minutes from Generate to done
(the UI polls for 20 minutes). **Link lifetime (from fal's docs, 2026-11-26):**
generated files are kept "at least 7 days by default" (fal's FAQ; the retention
page gives no number), then deleted for good; a request header
`X-Fal-Object-Lifecycle-Preference: {"expiration_duration_seconds": N}` (null =
never) sets it per call — we do not send it yet. Download clips you want within
7 days. **Still unverified:** the 3D wording on a text-to-video clip (the image
clip adds no wording).

Order of work (each a small PR):
1. `image_url` on a generation + `FalVideoGenerator` uses the image-to-video
   model when it is present (`generate_audio:false`). **Backend done** (model now from the recipe, item 2;
   `generate.Request`, `POST /generations` takes `imageUrl`, fal profiles only;
   existing DBs need `ALTER TABLE generations ADD COLUMN image_url text NOT NULL DEFAULT '';`).
   **UI done:** Generate on a fal profile asks for an optional starting-image link
   (`GenerateModal`); the clip row shows it. Still to do: the first real fal run
   (needs a key) and re-checking the price.
   **Upload from the owner's computer** (decided with the owner: keep in Postgres
   for now, move to R2 when it exists): `POST /images` (multipart `file`, JPG/PNG,
   ≤ 8 MB, ≥ 300×300 px, ratio 0.4–2.5), `GET /images/{id}`, and `POST /generations`
   takes `imageId` instead of `imageUrl`. The worker sends the picture to fal as a
   base64 data URI (fal's docs say data URIs are accepted; **unverified with a real
   key**, fal states no size cap for them). Deleting a clip deletes its picture if
   nothing else uses it; uploads never used by a clip, and pictures of clips removed
   with their profile, stay until cleaned by hand. Existing DBs need
   `CREATE TABLE images (…)` and `ALTER TABLE generations ADD COLUMN image_id uuid
   REFERENCES images (id) ON DELETE SET NULL;` (see `db/schema.sql`). The
   dialog has a "Link / From this computer" switch (`GenerateModal`); the file is
   uploaded when Generate is pressed, and the clip row shows its thumbnail.
2. `video_style` on Profile + the recipe registry (`3d` only). **Done.**
   `internal/studio` holds the recipes (fal model ids + prompt wording); the
   Profile stores only the style name. The worker takes its fal models from the
   recipe, so the `FAL_MODEL` / `FAL_IMAGE_MODEL` env vars are gone. The style's
   wording is added to the prompt when the clip is created (so the stored prompt
   is exactly what fal receives): a text-to-video clip gets `TextSuffix`; a clip
   that starts from a picture gets `ImageSuffix` (empty for `3d`, so a real
   product photo is never restyled). The 3D wording is a starting guess, not yet
   tried on real clips. Existing DBs need
   `ALTER TABLE profiles ADD COLUMN video_style text NOT NULL DEFAULT '3d';`.
   Adding a style = a constant + a recipe entry in `studio.go` + an option in
   `frontend/lib/types.ts`. The audio route joins the recipe with item 5.
3. Shots: a generation that is a set of ordered clips. **Design agreed with
   the owner (2026-11-26); built since (the design is kept as the record, the sections below hold what changed):**
   - A **Video** (belongs to a Profile) is an ordered list of **shots**. The
     owner chooses how many shots (1–12) and **each shot's length** (3–15 s,
     fal's range); the total length and total price are shown. Each shot has its
     **own prompt** (motion/camera, English) — not one template for the whole
     video — and its own starting picture (make with AI / earlier clip / upload /
     link, as in the Generate dialog today). A single clip made from a template
     keeps working as it does now.
   - Plan vs attempts: a shot (`video_shots`: video, position, prompt, seconds,
     image) is the editable plan; every press of Generate on it is a normal
     generation row (`generations.shot_id`), so retakes keep their history and
     cost. The shot shows its latest result.
   - Spending: Generate per shot asks first with that shot's price (seconds ×
     the style's per-second price, $0.084 for 3D — linear scaling is NOT yet
     verified, check the first non-5 s bill); "Generate all unfinished shots"
     asks once with the total. The worker runs up to 5 at a time.
   - Continuity between shots: the profile's Look pictures plus the picture
     chosen for the previous shot go along as references when a keyframe is made.
     Taking the last frame of a clip needs ffmpeg (a new dependency: ask first),
     so it is not part of this.
   - The finished shots are downloaded (fal links last at least 7 days) and
     joined in CapCut for now (item 6).
   - Order of work, each a small PR from `main`: (1) tables + API (videos,
     shots, seconds on a generation, price per shot), (2) the Video page,
     (3) "generate all", continuity references, download list.
   - **(1) is built** (backend only; verified with the fake worker against
     Postgres, nothing spent): `internal/videos` — `GET/POST /videos`,
     `GET/PATCH/DELETE /videos/{id}`, `POST /videos/{id}/shots`,
     `PUT /videos/{id}/shots/order`, `PATCH/DELETE /videos/{id}/shots/{shotId}`,
     `POST /videos/{id}/shots/{shotId}/generate` (202; 409 if that shot is
     already being made, so a double click cannot pay twice; 422 without a prompt
     or a starting picture — a shot is always image-to-video, because that is the
     only path whose length and price are known). Deleting a video keeps the clips
     already made (they become ordinary clips); deleting a shot closes the gap in
     the order. `POST /generations` also takes `seconds` (3–15, default 5), the
     worker sends `generations.seconds` to fal, and `GET /studio/pricing` now
     returns the price per second (the screen multiplies by the length).
     Existing DBs need the two `CREATE TABLE`s (`videos`, `video_shots`) and
     `ALTER TABLE generations ADD COLUMN seconds smallint NOT NULL DEFAULT 5
     CHECK (seconds BETWEEN 3 AND 15), ADD COLUMN shot_id uuid REFERENCES
     video_shots (id) ON DELETE SET NULL;` (see `db/schema.sql`; create
     `video_shots` first).
   - **(2) is built** (the Videos tab, verified with the fake worker, nothing
     spent): list + "New video" (fal profiles only), the open video lives in the
     URL (`?tab=videos&video=<id>`). Each shot card has its prompt, a length
     (3–15 s, with the price), a starting picture (the same four sources as the
     Generate dialog, in `PictureModal`), Save, Generate (confirm with the price;
     it saves what is typed first, so the attempt matches the screen), the newest
     attempt with a video player, and move up/down/delete. Add a shot (max 12).
     The page polls every 5 s (20 min) while a shot is being made and refreshes
     the credit balance when it finishes. Clips made from a shot show as "Video
     shot" in the Generations tab.
   - **Why shots did not match, and the answer (owner's first real video,
     2026-11-26):** every shot is an independent clip from its own picture, and
     the pictures were made independently, so room, light and pose differed.
     Chaining the last frame of each clip into the next was considered and not
     chosen as the main method: quality drifts with every hop, the motion
     restarts from rest at each cut, it forces one-at-a-time generation, and
     grabbing frames needs ffmpeg (a new dependency: ask first). Short-form video
     does not need pixel continuity anyway: it is cut from short shots (3–4 s)
     that share a character, room and style. So:
     (a) **Same scene, other angle:** when making a shot's picture, up to 2
     pictures of the video's other shots can be sent first among the references
     (`sceneImageIds` on `POST /keyframes`, column `keyframes.extra_image_ids`),
     with an instruction to keep the room, props, lighting and character and
     change only what is described. The first other shot is ticked by default.
     The wording is a first guess; unverified how well either model holds a scene.
     (b) **Storyboard first:** the pictures of all shots side by side; each shot
     has an OK tick (`video_shots.approved`; changing the prompt, length or picture
     clears it; needs a prompt and a picture), and "Generate N approved shots"
     asks once with the total (`POST /videos/{id}/generate`, only approved shots
     are made, the rest come back as skipped with a reason; shots already made
     are left out by the screen). Pictures cost cents, clips ten times that, so
     the sequence is judged on pictures before paying for video.
     Existing DBs need `ALTER TABLE keyframes ADD COLUMN extra_image_ids uuid[]
     NOT NULL DEFAULT '{}';` and `ALTER TABLE video_shots ADD COLUMN approved
     boolean NOT NULL DEFAULT false;`.
   - **End picture (`end_image_url`), tried by the owner by hand against fal
     (2026-11-26):** with two pictures made independently (same cat and room,
     but the rug, a stool and the camera distance differed) the clip *morphed*
     one into the other: the rug shrank and the stool faded out. With an end
     picture made by editing the start picture ("exact same camera, framing,
     room, rug, lighting; only the pose changes") the owner found the clip
     continuous. So an end picture only works when the two pictures differ in
     the subject's pose and nothing else; the prompt should then say "static
     camera, no zoom" (the framing is already in the pictures).
     **Built:** each shot has an optional End picture (`video_shots.end_image_id`,
     a stored picture only, only with a starting picture; changing it clears the
     OK). "End picture…" opens the picture dialog in `end` mode: Make with AI
     starts from the shot's own starting picture with the strict
     `keepSceneSameCameraInstruction` (`sameCamera` on `POST /keyframes`), no
     link source; "Use next shot's" sets the end to the next shot's starting
     picture so a clip ends on the pose the next one starts from. The worker sends
     `end_image_url` (data URI) and `generations.end_image_id` records it. The
     confirm says the price with an end picture is not confirmed: **check the
     first bill** (a 4 s clip should be $0.336). Existing DBs need
     `ALTER TABLE video_shots ADD COLUMN end_image_id uuid REFERENCES images
     (id) ON DELETE SET NULL;` and the same column on `generations`.
     The picture the clip really ends on is close to, not identical to, the end
     picture. Chain pictures from the *first* picture when edits drift; use a
     cut (a new start picture of the same scene, no end picture) where the
     camera must change.
   - **Shot cards, chaining and takes (built after the owner's first edit):**
     "Use previous end" on a shot's starting picture sets it to the previous
     shot's end picture (the same stored picture serves as both, and is deleted
     only when nothing uses it). Every attempt at a shot is kept; the owner
     compares them in "Compare takes" and picks one (`video_shots.
     chosen_generation_id`, `PUT /videos/{id}/shots/{shotId}/take`, `GET …/attempts`;
     only a finished attempt of that shot can be chosen; empty goes back to the
     newest successful one; deleting the chosen attempt falls back to it). The
     shot shows its *take* (chosen, else newest successful) next to the state of
     the newest attempt, and "Clips for your editor" lists each shot's take in
     order with its link and "Copy all links". Existing DBs need
     `ALTER TABLE video_shots ADD COLUMN chosen_generation_id uuid REFERENCES
     generations (id) ON DELETE SET NULL;` (the two tables point at each other,
     so it is added after `generations`).
   - **Still to do in (3):** try Kling `elements` once for a character that
     changes inside a clip. Then item 5 (Thai voice-over) is the biggest lever
     for Shorts.
   - **Other video models on fal (read from fal's pages 2026-11-26, prices as
     listed):** Kling v3 Standard (ours) $0.084/s silent ($0.126/s with audio),
     3–15 s, has `end_image_url` and `elements` (1–3 reference pictures per
     element, `@Element1` in the prompt, a way to keep a character inside the
     clip), output shape follows the start picture (no aspect field); Kling v3
     Pro $0.112/s silent, "strong subject and text consistency"; Veo 3.1
     $0.20/s silent at 720p/1080p (Fast $0.10/s), 4/6/8 s, has 9:16, a
     first+last-frame endpoint and a reference-images endpoint (fixed 8 s);
     Seedance 2.5 about $0.47/s at 720p, 4–30 s, end image, no 9:16 field (follows
     the picture); Wan 3.0 Prime $0.14/s at 720p, 2–30 s, 9:16 and end image;
     MiniMax H3 and Seedance 2.0 Fast: price not stated. Kling Standard stays the
     best value at this size; Kling `elements` is the thing to try next for
     character consistency inside a clip. Not read: Luma Ray, Hailuo-branded
     endpoints, Kling v4.
4. Keyframe generation (image model on fal) instead of pasting URLs.
   **Built (done before item 3, decided with the owner), verified end to end
   with the fake generator; not yet run against real fal:**
   - Two image models, chosen per request in the Generate dialog ("Make with
     AI"): `nano-banana` (`fal-ai/nano-banana` / `…/edit`, $0.0398 per picture)
     and `seedream` (`fal-ai/bytedance/seedream/v4/text-to-image` / `…/edit`,
     $0.03). Prices are what fal's model pages list (2026-11-26), not yet seen on
     a bill. Registry: `internal/studio/keyframe.go`; the per-model request
     fields live in `internal/generate/image.go`, keyed by the model key.
   - The owner picks how many pictures (1–4) and sees the estimate first; the
     pictures are 9:16 (`studio.KeyframeAspect`).
   - **Reference pictures per Profile** (the "Look" tab, up to 4, JPG/PNG,
     ≤ 4 MB each; `profile_reference_images`) give a profile its own character.
     When it has any, the edit model is used and they are sent as data URIs,
     with "Keep the same character and overall look…" + the style's wording
     (`Recipe.KeyframeSuffix`) added to the prompt; a checkbox in the dialog turns
     them off. **Unverified:** that fal accepts four base64 pictures in one
     request, and how well either model keeps a character.
   - Candidates are downloaded by the worker and stored in `images` (a fal link
     expires). Picking one passes its `imageId` to the clip as before; the
     request and the unpicked candidates are deleted when the dialog closes
     (`DELETE /keyframes/{id}` keeps any picture a clip already uses). Deleting
     a profile now also removes the pictures only it used (this closes the old
     orphan-images gap).
   - A keyframe job retries at most twice (each retry is paid for); once the
     model has been called every outcome is recorded and the job is not retried.
   - Prompts: the image models' pages do not say whether Thai is supported;
     write picture descriptions in English until tried.
   - Existing DBs need the three `CREATE TABLE`s in `db/schema.sql`
     (`profile_reference_images`, `keyframes`, `keyframe_images`).
   - **Spending guards (owner's request):** every action that spends fal credits
     asks first with a price — "Make pictures" and fal "Generate" (a text-only
     profile is free and does not ask). The clip price comes from
     `GET /studio/pricing` (recipe `ImagePricePerSecondUSD` 0.084 × `ClipSeconds`
     5 = $0.42, from the first real clip); a text-to-video price is NOT known
     and the dialog says so.
   - "From an earlier clip" in the Generate dialog reuses a picture an earlier
     clip of the *same profile* used (no new picture to pay for; the UI lists
     only that profile's clips, the API does not otherwise check ownership).
   - **Credit balance in the menu bar:** `GET /credits/fal` reads
     `GET api.fal.ai/v1/account/billing?expand=credits`. Per fal's docs that needs
     the `billing:usage:read` permission (BILLING / READONLY / FULL preset), which
     an `API`-preset key is not documented to have, so it uses its own optional
     setting `falBillingKey`. Cached 30 s. **Not yet tried with a real key.**
   - **Real cost per clip (built 2026-11-27):** the worker saves fal's `request_id`
     on the generation (`generations.fal_request_id`, kept even when the clip failed
     after submit); `POST /credits/fal/costs` asks `GET api.fal.ai/v1/models/billing-events`
     (same `falBillingKey`; needs `billing:usage:read`, `auth:keys:read`,
     `account:users:read`) for those ids and stores `cost_total` in `generations.cost_usd`.
     The Generations tab shows a Cost column and a total. Billing can trail a clip by a
     few minutes, so unknown costs are asked again on the next load. Clips made before
     this have no request id and stay "—". **Verified:** the billing key is accepted by
     billing-events (a lookup of an unknown id returned 200, empty); **not yet seen
     with a real clip's bill.** Existing DBs need `ALTER TABLE generations ADD COLUMN
     fal_request_id text NOT NULL DEFAULT '', ADD COLUMN cost_usd double precision;`.
5. Thai voice-over (TTS provider chosen after the owner listens to Thai
   samples from each candidate). **Put on hold by the owner (2026-11-27);**
   it becomes more important again when the 2D educational style (item 7)
   is made, since such clips lean on narration.
6. Join clips + audio. (The old rule "never store full videos" was replaced on 2026-11-30: clips may be stored WITH AN EXPIRY, see the Stack section.) Joining
   still needs ffmpeg (a new dependency — ask first), so it stays manual in CapCut until the owner decides.
7. `2d` and `realistic` recipes. **The owner's 2D is flat vector cartoon for
   educational clips** (decided 2026-11-27). Expect: AI pictures with text in
   them are unreliable, so keep pictures free of text and add captions in the
   editor; Kling may add 3D-looking shading, so the wording needs "flat 2D
   vector, no shading, no 3D" and a real test (about $1–3); keep motion simple.
   `realistic` is for later and, for Shopee products, should start from the real
   product photo rather than an AI redraw.
8. **Script helper (built, owner-approved 2026-11-27; the Phase 2 "AI prompt
   suggestions" ban is lifted for this):** "Draft with AI" in the Videos tab.
   The owner gives a topic (Thai or English), how many shots (1–12) and how long
   each is; `POST /videos/draft` asks an LLM for a scene + per-shot picture
   prompt and motion prompt (JSON in the prompt, parsed and checked: wrong
   shape or too few shots is retried once, told what was wrong) and creates a
   Video with them filled in. It makes no pictures and no clips. The LLM runs
   through fal's `openrouter/router` with the SAME fal key (billed per token;
   the reply carries `usage.cost`, shown afterwards; no per-token rate is listed
   on fal's pages, so the price before the call is only "a few cents at most",
   which is an estimate). The model is `scriptModel` in Settings, default
   `anthropic/claude-sonnet-5` (an id fal's page lists as an example). **The
   owner ran a real draft on 2026-11-27 and it worked:** the id is accepted, the
   JSON parsed, and the draft was sensible, with one shared scene line. Its flaws
   were a style word and a look in a picture prompt ("a round-faced 3D cartoon
   cat") and an extreme close-up followed by a wide shot (no chaining possible);
   the system prompt now forbids both explicitly. The cost of that draft was not
   recorded here (the screen shows "It cost $X" after a draft).
   The system prompt (`internal/scriptwriter/prompt.go`) carries the studio's
   rules (motion-only clip prompts, one shared scene line, no text in pictures,
   nothing harmful to imitate, hook / payoff / loop) and the owner's cat-and-bag
   example. The scene line is put in front of every picture prompt. Shots now
   keep a `picture_prompt` (`video_shots.picture_prompt`; Make with AI starts
   from it and what is typed there is saved back); it is not sent to the clip
   model, so editing it does not clear the shot's OK. Existing DBs need
   `ALTER TABLE video_shots ADD COLUMN picture_prompt text NOT NULL DEFAULT '';`.
   **The draft also decides what chains** (owner's request, same day): per shot it
   may write an `endPicturePrompt` (`video_shots.end_picture_prompt`), only when
   the action carries straight on into the next shot: the end of the first
   picture's pose/position change, nothing else ("Only the …"), same camera, room
   and light. Then the NEXT shot starts from that end picture, so the next shot's
   picture prompt describes the state the end picture shows and its motion prompt
   begins from it; where the next shot cuts, the field is empty. The last shot
   never has one (the parser drops it). The "End picture…" dialog opens with that
   text, and what is typed there is saved back to the shot. The pictures are
   still made by the owner (no automatic spending); a "make all pictures" button
   was considered and left for later because the owner must pick among candidates
   and a bad picture spoils the ones edited from it. **Unverified:** how well the
   model writes end prompts (small enough changes) on real drafts.
   Existing DBs also need
   `ALTER TABLE video_shots ADD COLUMN end_picture_prompt text NOT NULL DEFAULT '';`.
   **Thai prompts (built 2026-11-27, the owner reads English poorly).** The owner
   writes and edits prompts in Thai; the English is what the models receive (fal's
   pages do not promise Thai for the picture or video models). Each shot keeps the
   three prompts twice: `video_shots.prompt_th` / `picture_prompt_th` /
   `end_picture_prompt_th` beside the English columns. `POST /videos/translate`
   `{kind: motion|picture|endPicture, direction: toEnglish|toThai, text}` →
   `{text, costUsd, model}`, through the same fal LLM route as the draft, with the
   rules of each kind (a clip prompt says only what moves; a picture prompt has no
   style words, text or looks; an end picture prompt starts "Only the …", a pose
   change only; always "translate, add nothing"). The English answer is checked to
   hold no Thai letters (retried once if it does; both costs are added). The model
   is `translateModel` in Settings, else `scriptModel`, else the default. Draft with
   AI also writes a Thai twin of every prompt (the scene's Thai goes in front of the
   Thai picture prompt, as the English does). **Screen:** each prompt is a Thai box
   with "แปลเป็นอังกฤษ" / "ดูความหมายเป็นไทย" and the English folded under it with a
   preview, never hidden. The English counts as made from the Thai when the page
   loads; editing the Thai marks it out of date, and Save, Generate, the picture
   dialogs and "Make pictures" translate any out-of-date Thai first. The Make
   pictures confirmation and the Generate confirmation show the English that will be
   sent. A Thai letter in an English box blocks Generate. The cost of a translation
   is shown after it ("แปลแล้ว ≈ $…"); there is no confirmation for it (a fraction of
   a cent, owner's choice 2026-11-27). **Not counted** in the daily spending limit or
   the dashboard's spend (neither the draft nor translation is billed per clip); fal
   credits still drop. Existing DBs need
   `ALTER TABLE video_shots ADD COLUMN prompt_th text NOT NULL DEFAULT '', ADD COLUMN
   picture_prompt_th text NOT NULL DEFAULT '', ADD COLUMN end_picture_prompt_th text
   NOT NULL DEFAULT '';`. **Unverified against real fal:** how faithful the
   translations are (the owner can check with "ดูความหมายเป็นไทย").
9. ~~Video templates~~ **cut by the owner (2026-11-27):** not needed now.

## Realistic style and the Cast (built 2026-11-27)

The owner's `realistic` style has two uses, built one at a time: **product clips** first (a Shopee
product that must look like the real one, in every shot — owner's choice, riskier than ending on the
real photo; to be measured), then **short films** (≈30 s, satirical humour, visual gags with Thai
captions added in the editor while voice-over is on hold).

- **`realistic` recipe** (`studio.StyleRealistic`): pictures get "Photorealistic photograph, natural light,
  realistic materials and skin…" (never "cinematic"), `ImageSuffix` is empty so a real photo is never
  restyled. Wording is a first guess, not tried on real output.
- **The Look tab became the Cast tab.** `cast_members` (role `hero|costar|prop|place`, name, note,
  position; max 8 per profile) + `cast_member_images` (1–4 pictures per member) replace
  `profile_reference_images`. API: `GET/POST /profiles/{id}/cast`, `PATCH/DELETE …/cast/{castId}`,
  `POST …/cast/{castId}/images`, `DELETE …/images/{imageId}`. A profile's hero is one recurring
  person/character; co-stars, props and places are optional. **Product pictures do NOT live here** — the
  decision is that they belong to the catalog `Product` (photos with a state label: closed / open / in
  hand), not built yet.
- **Picture requests name the pictures.** `POST /keyframes` takes `castIds` (replacing `useReferences`):
  the ticked members' pictures are stored on the request (`keyframes.cast_image_ids`, after the scene
  pictures) and `studio.KeyframePrompt` says which is which ("Pictures 1-2 are "Name", the lead
  character (note). Picture 3 is …") then "each must look exactly as in its own picture(s)…". The
  dialog ticks the hero by default. One request carries at most 6 pictures in all (scene + cast,
  `studio.MaxRequestPictures`), a cautious cap. **First real result (owner, 2026-11-28):** one request
  with 2 reference pictures (hero "พี่นักแบด" + prop "กระติกเขียว", a green bottle) came back as the hero
  in a red jersey drinking from the green bottle on a badminton court; the owner judged it about right.
  So fal accepts two base64 reference pictures in one request and the naming prompt works at that size.
  **Still unverified:** 3–6 pictures, the bottle's logo/text, how steadily the face matches across
  shots (a single sample), and which model did it (not recorded).
- **Lessons from the owner's first bottle test:** an edit model copies the reference's *state* too — a
  closed bottle in the reference stays closed whatever the prompt says, so the pictures given must show
  the state the shot needs (open cap, in hand). One colour per request. A photo whose ratio is under 0.4
  (e.g. 311×788) is rejected by `images.Check`; pad it.
- Existing DBs need the migration: `CREATE TABLE cast_members`, `cast_member_images` (see
  `db/schema.sql`), `ALTER TABLE keyframes ADD COLUMN cast_image_ids uuid[] NOT NULL DEFAULT '{}';`, then
  `INSERT INTO cast_members (profile_id, role, name, position) SELECT DISTINCT profile_id, 'hero',
  'Look', 1 FROM profile_reference_images;` and `INSERT INTO cast_member_images (cast_id, image_id,
  position) SELECT c.id, r.image_id, r.position FROM profile_reference_images r JOIN cast_members c ON
  c.profile_id = r.profile_id AND c.name = 'Look';` then `DROP TABLE profile_reference_images;`. The worker
  must be restarted with the api (it reads `cast_image_ids`).
- **Kling `elements` (read from fal's pages and OpenAPI, 2026-11-27; not tried):** our endpoint
  `fal-ai/kling-video/v3/standard/image-to-video` already takes an optional `elements` list, no new
  model. Each element is `{frontal_image_url, reference_image_urls (1–3, at least one is required),
  video_url, voice_id}`; the prompt refers to them as `@Element1`, `@Element2`; `start_image_url` stays
  required and `end_image_url` still works; images 50 MB, ≥ 300×300, ratio 0.4–2.5. Price is listed as
  the same $0.084/s silent (0.126 with audio, 0.154 with voice control) — **check the first bill for an
  extra charge**. A request may hold only one element with a video. **Not stated:** a maximum element
  count, whether base64 data URIs are accepted for element pictures (they work for the start picture),
  and whether elements hold a *product's* logo as well as a face (the page says "characters/objects").
  `generate_audio` knows only Chinese and English (other languages are translated to English), so the
  silent-clip + Thai-TTS decision stands. A sibling endpoint `…/o3/standard/reference-to-video` takes
  `image_urls` (`@Image1`), an optional start picture and `aspect_ratio` incl. 9:16, same $0.084/s
  silent, `generate_audio` default false; its combined cap is stated only as "Maximum 4 total (elements
  + reference images)" when a video is used. Fit with the cast: a member with 2–4 pictures maps to one
  element (first = frontal, the rest = references; a member with one picture cannot be an element
  unless fal accepts the same picture twice). Elements would help when the subject turns or moves in a
  clip and would keep the same person across shots without chaining frames. Plan: one A/B pair of 5 s
  clips from the same start picture, with and without elements (≈ $0.84), before any code.
- **Product pictures (built 2026-11-28):** `product_images` (product, image, position 1–4, `label`;
  removed with the product) — the real product from several angles and STATES (cap closed / open /
  in hand), because an edit model copies the state of its reference. Products page: a "Pictures"
  column opens `ProductPicturesModal` (upload with a label, edit label, remove). API:
  `GET/POST /products/{id}/pictures` (multipart `file` + `label`, JPG/PNG ≤ 4 MB), `PATCH/DELETE
  …/pictures/{imageId}`, `GET /products/pictures` (products that have pictures, for the dialog).
  `POST /keyframes` takes `productPictureIds` (image ids; at most 2 different products, counted in
  the 6-picture cap): they follow the cast's pictures and the prompt names each one — `Picture 4 is
  "Bottle", the product (cap open).` (`studio.RoleProduct`, not a valid cast role). The picture dialog
  lists each product's pictures with ticks (none ticked by default). Existing DBs need `CREATE TABLE
  product_images …` (see `db/schema.sql`). **Verified:** build, unit tests for the prompt wording,
  the dialog loads a product's (empty) list against Postgres. **Not verified live:** upload, label
  edit, remove, the product-picture checks on `POST /keyframes`, and any real picture made from them.
- **Draft with AI knows the format, the style and the cast (built 2026-11-28):** the dialog has a
  Format switch — General (as before), **Product** (needs a catalog product that has pictures) and
  **Film** (satirical short told in visual gags, no dialogue; Thai captions are added in the editor) —
  sent as `mode` and `productId` on `POST /videos/draft`. `scriptwriter.systemFor` appends to the standing
  prompt: the mode's structure and rules (`modes.go`: product = hook → natural use → benefit through
  action → calm static product shot, show the product ONLY in the states its pictures have, no label
  close-ups, no hands turning it, no claims beyond the owner's note on the product; film = setup →
  escalation → punchline → last beat, one place, one main character), a photographic block when the
  profile's style is `realistic`, and, when the profile has a cast, how to refer to it: **in the English
  fields only by role words** ("the lead character", a plain generic noun for co-stars and props, "the
  location") — never the names, because names are often Thai and an English box with Thai blocks
  Generate, and because the picture step names each picture with the same role words; the Thai twins use
  the names. The user prompt lists the cast and the product (name, the owner's note, the labels of its
  pictures). The writer sees only text; which cast members and product pictures are in a shot is still
  ticked by the owner when the picture is made. A test keeps `the lead character` identical on both
  sides. **Not tried on a real model yet:** whether the model follows the product rules (states,
  no logo close-ups) and writes a joke that lands, and what a draft costs.
- **First short-film test (owner, 2026-11-28; plot: another character drinks from plastic bottles, a cut
  to a wider shot shows three empties, a cut to the hero drinking from the green bottle, cap open) —
  what a real Film draft got wrong, to fix in the system prompt and a linter:**
  1. the scene line carried camera framing ("A wide view … showing the full court") and a style phrase;
     it must say only the place (and it is copied in front of EVERY shot's picture prompt, so a fix means
     editing every shot — now done: the scene is kept once on the video, see "The scene is kept once on the video");
  2. role words ("costar", "lead character") in clip (motion) prompts — the clip model sees only the
     start picture and the text, so use a plain noun ("the person", "the player"); role words belong only
     in picture prompts, where the picture step names the reference pictures with the same words;
  3. camera instructions that contradict each other ("pulls back" + "Static camera, slight slow zoom
     out"): the standing rule makes the model append "Static camera, no zoom" even when it asked for a move;
  4. the start picture already shows the action the motion begins ("tilting his head back to drink" vs
     "raises the bottle") — the picture must be the moment BEFORE the motion;
  5. negatives in picture prompts ("nothing visible around his feet"): frame instead ("from the chest
     up") — and a zoom-out that reveals what is not in the first frame makes the model invent it, so
     do the reveal as a cut to a wider picture;
  6. static objects mentioned in a motion prompt (the empty bottles), three beats in 5 s, mood words
     where a concrete action reads better (a small smile and a slow exhale);
  7. "badminton player" written for a character who is only sitting (the model may add a kit/racket);
  8. cast notes are sent as typed inside the picture prompt: write them in English ("cap open"), names may
     stay Thai; image models do not promise Thai. Object counts ("exactly three") are unreliable: make
     3–4 candidates and pick one.
  **Verified by the owner:** ticking "Keep the same scene as" an earlier shot's picture (which holds
  another character) did NOT pull that character into the hero's picture (one sample).
  Also found: the profile description limit counts bytes, not characters (Thai ≈ 200 characters of 600
  bytes) while its message says characters.
- **Next** (agreed order): ~~product pictures on `Product`~~ (done above); ~~Draft knows the modes~~
  (done above); then Kling `elements` (A/B test of two clips first, ≈ $0.84) and the `2d` style. + a "product" role in the picture dialog; the
  script helper learning the product mode and the cast names; a real test (hero + product, ≈ $0.16 per
  picture model); Kling `elements` research for keeping a person/object inside a clip.

## "ตรวจด้วย AI" — a strict reviewer reads the whole draft (built 2026-11-29)

The checks in `lib/promptLint.ts` are patterns. A button above the shot cards ("🔍 ตรวจด้วย AI") sends the whole video to the same
LLM route, told to act as a strict reviewer under the studio's rules, and lists what it is SURE is wrong. `POST /videos/{id}/review`
(no body) → `{findings:[{shotId, shot, kind, messageTh, fixTh}], costUsd, model}`; it changes nothing.
- Kinds (`scriptwriter/review.go`): picture-shows-action, too-many-beats, stray-object (an object/icon/negative from e.g. the scene
  sentence that fights the shot's own picture), picture-vs-narration, chain (end picture vs next shot's start), camera, character,
  and two narration kinds: narration-loanword (starts with a loanword written in Thai letters, which the regex cannot see) and
  narration-claim (a number or absolute claim to check), plus `scene` (shot 0: the video's scene holds an object, icon, character or a
  negative; the reviewer is given the scene apart, and the owner edits the Scene box, there is no shot fix). Unusable findings (no such shot, unknown kind, no Thai message) are dropped;
  at most 12; empty is a valid answer ("ไม่พบปัญหาที่มั่นใจ"); one retry if the reply is not JSON.
- A finding a rewrite can fix carries `fixTh` (one Thai instruction); "แก้ช็อตนี้ด้วย AI" scrolls to that shot and opens its rewrite
  dialog (see above) with the instruction typed in (`ShotCard` prop `pendingRevise`); the owner reads and confirms. Narration kinds
  have no fix: the owner edits the narration.
- Temperature 0.2, ~4k tokens in, a few cents at most; the screen shows the real cost. Not in the daily limit (like Draft).
- **Verified:** unit tests (prompt, parser, retry, fake model) and on screen with the fake model: the list renders, the fix button
  opens shot 1's rewrite dialog with the suggestion typed in. **Not verified with a real model:** how often it finds real problems vs
  invents them (it is told to stay quiet when sure of nothing); judge on a few real drafts.

## Video models (built 2026-11-27)

A Profile now picks its **video model** (since 2026-11-29 only the DEFAULT for its videos: see "The video model belongs to the video") (`profiles.video_model`: `kling-v3` default, `veo-3.1`, `veo-3.1-fast`) and
whether clips have **sound** (`profiles.video_audio`, off by default; a switch on the profile form). Registry:
`internal/studio/models.go` (fal ids, allowed lengths, default length, price per second, whether text-only clips and an
end picture are possible). `internal/generate/fal.go` builds the input per model family: Kling as before; **Veo**
(read from fal's pages 2026-11-27): `image_url`, `duration` "4s"/"6s"/"8s", `aspect_ratio` "9:16", `resolution` "720p",
`generate_audio`; an end picture needs the separate `first-last-frame-to-video` endpoint (`first_frame_url` +
`last_frame_url`). Veo takes only 4, 6 or 8 s, so lengths are checked against the profile's model when a clip or shot is
made (a shot kept from before a switch says what to change), the length box becomes a list for Veo, and
`GET /studio/pricing` now returns `{models:[…]}` (per model: lengths, default, USD/s silent and with sound, whether
the silent / with-sound price was confirmed on a bill). **Verified with a real clip (2026-11-27):** one Veo 3.1 clip, 6 s,
sound ON, was billed **$2.40** (= $0.40/s, so Veo with sound is twice the silent $0.20/s); the request shape worked. The clip
did NOT follow the prompt: the starting picture already had the bag on the floor and the cat looking at the camera, while the
prompt said "the bag drops" and "eyes on the bag", so Veo kept the picture's pose (cat looks at camera), then improvised
(looked down, turned, pushed the bag out of frame). A second try whose prompt began from what the picture shows ("the cat,
staring at the camera, slowly turns its head down to the bag; ears tilt forward; the bag does not move") was followed.
**Write a clip prompt as the next move from the picture, never as something the picture already contradicts.** The
owner kept Veo as a second option for its speed (faster than Kling's ~8 min) and for sound without narration; Kling stays
the default for controlled motion and is ~5x cheaper. Veo Fast offers only image-to-video (its text and first-last endpoints
were not read) and its with-sound price is not seen on a bill. Existing DBs need `ALTER TABLE profiles ADD COLUMN video_model text NOT NULL DEFAULT 'kling-v3',
ADD COLUMN video_audio boolean NOT NULL DEFAULT false;`.

**More models and how a frame shape is chosen (read from fal's pages 2026-11-29; nothing tried, Thai is not mentioned by any of them):**
- *Frame shape:* Kling v3 and Kling 4.0 image-to-video have NO aspect field: the output follows the start picture (Kling v3 measured 724×1268 = the
  picture's 0.5714). OmniHuman and Fabric have only `resolution` and snap the picture to their own grid (704×1248, 736×1312). Veo (we send 9:16) and
  Seedance 2.0 (`aspect_ratio`: auto, 9:16, …) do take one. So the lever for the others is the PICTURE's shape (see "Owner's verdict on the lead-in").
- *Kling 4.0* (`kling/v4/image-to-video`): 3–30 s, 720p $0.157/s, 1080p $0.235/s, 4K $0.549/s (about 1.9× Kling v3 silent $0.084/s), start + up to 8 middle
  + end pictures, `multi_prompt`; no audio field (sound is written in the prompt, stereo output); fal's own guide says the API is "coming soon" while the
  endpoint page lists it as live: availability unclear.
- *Seedance 2.0* (`bytedance/seedance-2.0/image-to-video`): 4–15 s, `aspect_ratio` incl. 9:16, `end_image_url`, `return_last_frame` (the last frame comes
  back: continuity between shots without ffmpeg), native audio on by default (`generate_audio`, same price on or off; fal's guide: strongest on effects
  and ambience, dialogue lip-sync works but test it first), $0.3034/s at 720p (Fast tier $0.2419/s; 3.6× / 2.9× Kling v3). The page lists 1080p/4k, the
  guide says only 480p/720p exist on fal: conflict.
- *Video-to-video lip-sync* (keeps the clip's own look; whether it keeps its size is NOT stated): `veed/lipsync` $0.40/min (video + audio, no limits
  stated), `fal-ai/kling-video/lipsync/audio-to-video` $0.014 per input second rounded up to 5 s (video 2–10 s, mp4/mov ≤100 MB, 720p or 1080p,
  720–1920 px; audio 2–60 s ≤5 MB), Sync Lipsync v2 Pro about $5/min. **Idea to test (cheap, ≈ $0.4 + $0.05):** a normal Kling clip of a person facing
  the camera, then one of these with the Thai voice-over: same engine, size and look as the other Kling shots; quality in Thai unknown.
- Sound is a per-VIDEO setting (`videos.video_audio`); a talking shot ignores it (its audio is the voice-over). Mixed Kling (silent) + Fabric works
  today. Fabric has no room tone, Kling with sound makes its own ambience (Chinese/English only): keep Kling silent and lay one music/ambience bed in the editor.

**PoC video → video lip-sync (owner asked, 2026-11-29; ran a script, not the app; the cost I wrote here, "about $0.1", was WRONG: see the real bills below; the daily limit does not cover scripts).** Base: the owner's
Kling take of shot 1 (724×1268, 4.04 s, a person walking and turning to the camera with a closed smile: a poor base for speech) + the Thai voice-over of
shot 2 (5.7 s, uploaded to fal's CDN). Results: **`veed/lipsync`** answered in 49 s, output **724×1268 = exactly the base clip's size**, 5.71 s = the
AUDIO's length (the 4.04 s clip was stretched to it; how, loop or hold, is not known), has the voice. **`fal-ai/kling-video/lipsync/audio-to-video`**
took 235 s, output **720×1264** (slightly different from the base), **3.97 s = the video's length, so the voice was cut to it**, has audio. So V2V keeps the
Kling look and (VEED) the size, but the video must be at least as long as the voice-over. NOT judged: the quality of the mouth in Thai (the owner has the
links; stills are too small to judge, and the base had a closed smile). Next, if wanted: a proper base (a Kling clip of a person speaking to the camera,
7 s, about $0.6) + VEED (about $0.05). Not built into the app.

**Owner's verdict on the video → video PoCs (2026-11-29): the mouth does not match; Fabric from the start is still better.** Not building the 2-step kind; the paragraphsbelow stay as the record of what was measured.
**PoC 2, a proper base (owner said go, 2026-11-29; script; real cost $0.99, I had said $0.63):** the start picture of shot 2 → Kling v3, 7 s, silent, prompt "speaks directly to the camera,
talking continuously, lips moving naturally" (66 s to render, 724×1268, $0.59) → `veed/lipsync` with the Thai voice-over (24 s). Output **724×1268 = the base's size
exactly**, **5.71 s = the audio's length (the 7.04 s base was trimmed to it)**, has the voice. Compared frame by frame with the base (mouth zoomed): face, eyes, head, hair
and the bottle are the base's own; only the mouth region is redone, with natural teeth and no visible seam or colour change in the stills; mouth shapes differ from the
base's (e.g. at 2.8 s the base's mouth is pressed shut while VEED's is open on a vowel), so it follows the audio. NOT judged: sync with the sound and the Thai mouth shapes
as heard (stills cannot show it; the owner has the links, kept ≥ 7 days: base `https://v3b.fal.media/files/b/0ab4635a/y7AJGS0oVx4SV7OJWQ7e__86F4ji9G.mp4`, result
`https://v3b.fal.media/files/b/0ab4635d/LvUnadBgWDGn5YJp25D4R_tmphj63yy3n.mp4`). Cost per 6 s talking shot this way ≈ $0.59 + $0.05 = $0.64, against about $0.90–1.05 on Fabric, and the clip keeps
Kling's size and look. If the owner judges it good, the integration is a second kind of talking shot ("2 steps": the video model makes a base clip at least as long as
the voice-over, then VEED redoes the mouth); the base must show the face clearly; the lead-in idea applies to the audio here too.

**REAL BILLS of today's runs (fal billing events, looked up 2026-11-29) and a CORRECTION of my cost estimates above:**
- **`veed/lipsync` costs $0.40 PER REQUEST** (quantity 1 at $0.40: fal's "$0.4 per minute" is rounded up to a whole minute), NOT pro rata by second as I assumed ($0.04). So
  each V2V PoC call cost $0.40: PoC 1 = $0.40 (VEED) + $0.07 (Kling LipSync, 5 billed seconds) = $0.47, PoC 2 = $0.588 (Kling v3 base) + $0.40 = $0.99, not the $0.10 and $0.63 I
  told the owner; with the Kling 4.0 / Seedance PoC below, the scripts spent about $3.46 (I had said about $2.73). V2V is therefore not cheaper than Fabric ($0.88–0.96 per clip).
- **Kling v3 7 s silent: $0.588 = 7 × $0.084**: the per-second price scales linearly, now confirmed at 7 s (before: 5 s). **OmniHuman 1.5: $0.9153 for a 5.72 s voice = 5.7208 × $0.16**:
  billed by the audio's REAL length, rate confirmed. **Fabric 720p: 11 units × $0.08 = $0.88 for 5.72 s and 12 × $0.08 = $0.96 for 6.12 s** (half-second units): about $0.154–0.157/s, so
  `LipsyncFabric` is now priced at $0.16 (an estimate that is never low; fal's page said $0.15). **Kling 4.0 5 s 720p: $0.785 = 5 × $0.157** as listed. **Seedance 2.0 Fast 5 s 720p
  silent: $1.2197** (token-billed: 108.9 k tokens × $0.0112), about $0.244/s against the $0.2419 listed.

**PoC Kling 4.0 vs Seedance 2.0 Fast (owner said go; script; same start picture, same prompt "lifts the bottle a little toward the camera and smiles", 5 s, 720p; one sample each):**
- **Kling 4.0** (`kling/v4/image-to-video`, `duration: 5` as an integer): the API IS live (fal's guide said "coming soon"); 199 s; output **720×1260 = the picture's 0.5714**; 24 fps; **it has an audio
  track although there is no audio field and no way to turn it off** (stereo, added by the model; the app would have to mute it); motion: subtle (the smile broadens, the bottle barely
  moves: the prompt was only weakly followed); identity and framing kept.
- **Seedance 2.0 Fast** (`bytedance/seedance-2.0/fast/image-to-video`, `duration: "5"`, `aspect_ratio: "9:16"`, `generate_audio: false`, `resolution: "720p"`): 161 s; output **720×1280 = exactly 9:16**;
  24 fps; **silent as asked (no audio track)**; the arm extends and holds the bottle out to the camera as prompted (strong, natural motion); identity and framing kept; no `last_frame` is
  returned unless `return_last_frame` is sent. $1.22 against Kling 4.0's $0.79 (and Kling v3's $0.42, not run on this picture: no baseline).
- Not judged: Thai speech (not used), the quality over many shots, Seedance standard (not Fast). One sample each is an impression, not a result.

**Plan: Kling 4.0, Seedance 2.0 and Seedance 2.0 Fast as model options (PRs A–C BUILT 2026-11-29: see "Kling 4.0 and Seedance 2.0 as video models"; D, last-frame chaining, not built).**
- *Phase 0, a PoC script before any code (about $2): DONE 2026-11-29, results above; Kling 4.0 is live, has an unmutable audio track, Seedance Fast gives exact 9:16 and is silent):* one 5 s clip each on `kling/v4/image-to-video` (720p ≈ $0.79) and
  `bytedance/seedance-2.0/fast/image-to-video` (≈ $1.21) from one start picture and prompt: is the API really live (fal's Kling 4.0 guide says "coming soon"),
  the real field names, output size (Seedance with `aspect_ratio: "9:16"`), render time (a 30 s Kling clip may exceed `falVideoMaxWait` = 12 min), what
  `generate_audio: false` does, the bill.
- *Schema:* no new column for the model keys (text). `generations.seconds` and `video_shots.seconds` have `CHECK (seconds BETWEEN 3 AND 15)`: widen to 30
  (`ALTER TABLE … DROP CONSTRAINT …_seconds_check, ADD CONSTRAINT … CHECK (seconds BETWEEN 3 AND 30)` on both; hand-run on existing DBs). Optional later:
  `videos.video_resolution` (720p/1080p change the price), `generations.last_frame_image_id` (Seedance `return_last_frame`).
- *Backend:* `studio/models.go`: new Wires `kling4` and `seedance`; entries `kling-4`, `seedance-2`, `seedance-2-fast` (ImageModel, `EndPicture`, Seconds 3–30 / 4–15,
  USD per second $0.157 / $0.3034 / $0.2419 at 720p) with new recipe fields `Resolution` ("720p"), `AspectRatio` ("9:16" for Seedance, "" otherwise) and
  `HasSoundSwitch` (Kling 4.0 has no audio field; Seedance has one, default ON: the app must send `generate_audio: false` when sound is off, the price is the same).
  **Kling v3's list is `seq(MinClipSeconds, MaxClipSeconds)`: pin it to 3–15 BEFORE `MaxClipSeconds` becomes 30, and keep `LipsyncMaxSeconds` at 15.**
  `generate/fal.go`: `planKling4` (`start_image_url`, `end_image_url`, `duration` as an INTEGER (v3 takes a string), `resolution`, no audio field) and
  `planSeedance` (`image_url`, `end_image_url`, `duration` as a string "4".."15", never "auto", `resolution`, `aspect_ratio`, `generate_audio`); table tests like
  `TestFalPlan`; `runner.falSpec` passes the new fields. `server/studio.go`: the pricing reply gains `hasSoundSwitch`/`resolution`; fal's live price is one number
  per endpoint, the TOP of its range (for Kling 4.0 the 4K price), so the "price changed" warning would be wrong for the new models: mark them not comparable.
  Draft/Explainer read the lengths from the model (`SecondsOptions`), so they follow.
- *Frontend:* `lib/types.ts` `VideoModel` union and `VIDEO_MODEL_OPTIONS` (better: build the list from `GET /studio/pricing` so a new model is one place);
  `VideoModelField` hides the Sound switch when `hasSoundSwitch` is false and shows the resolution; the length boxes already come from the pricing list (the
  3–15 fallback only applies when pricing fails); confirmations already price from the model and `priceCaveat` marks an unbilled price.
- *Optional, bigger:* Seedance `return_last_frame` → store the last frame as an image and add "start the next shot from this clip's last frame" (continuity
  without ffmpeg). *Tests:* registry completeness, plan bodies, fake-mode run (create a video on each new model, generate, price and label right), then one real
  clip each and set the `Confirmed*` flags from the bill. *PRs, in order:* A schema widen + bounds refactor (small), B Kling 4.0 (medium), C Seedance 2.0 and Fast (medium),
  D last-frame chaining (optional).

## The frame shape belongs to the video (built 2026-11-29)

Found on the owner's films: a Fabric clip was 1.8% narrower than a Kling one (thin black side bars), because the start pictures were 4:7 (768×1344) not 9:16 and the
models that follow the picture (Kling, Fabric, OmniHuman) each snap it differently. So the shape is chosen ONCE, when the video is made, and applied to everything:
- **`videos.aspect`** ('9:16' default, '16:9', '1:1', '3:4', '4:3'; `studio/aspect.go`), chosen in New video, Draft with AI and the Workflow box (`AspectField`, next to the model),
  shown and changeable on the video's page (`PUT /videos/{id}/aspect`; it affects what is made after, a picture already made keeps its shape). Existing videos are 9:16.
- **Pictures:** `POST /keyframes` takes `aspect` (stored in `keyframes.aspect`; default 9:16); the image model is asked for that shape (nano-banana `aspect_ratio`, Seedream exact
  pixel sizes for all five) and **every stored candidate is cut to EXACTLY the shape** (`images.CropToAspect`: whole rows or columns removed, centred, no resampling, same format,
  JPEG quality 95; a picture within 0.1% of the shape is left alone). 768×1344 → 756×1344. An uploaded picture is cut the same way when the form says the shape (`POST /images`, field
  `aspect`). A pasted link and "from an earlier clip" are not changed. The Workflow's scene and shot pictures use the video's shape (cast pictures stay 9:16: they are references).
- **Clips:** `generations.aspect` is copied from the video when the attempt is queued. **Veo and Seedance are TOLD the shape** (Veo only 9:16/16:9; Seedance all five; `VideoModel.AspectRatios`,
  `AspectFor`); Kling v3/4.0, Fabric and OmniHuman follow the picture, which is cut, so all land within about 0.3% of the same shape.
- **A model that cannot make the shape is refused, not changed:** creating or drafting (422 `aspect`), changing the model (422 `videoModel`) or the shape (422 `aspect`); the screen greys such
  models (Veo for 1:1, 3:4, 4:3) and shapes.
- Existing DBs need: `ALTER TABLE videos ADD COLUMN aspect text NOT NULL DEFAULT '9:16'; ALTER TABLE keyframes ADD COLUMN aspect text NOT NULL DEFAULT '9:16'; ALTER TABLE generations ADD COLUMN aspect text NOT NULL DEFAULT '9:16';`
  and api AND worker restarted.
- **Verified** (fake generator, nothing spent): unit tests (the registry, the crop on JPEG/PNG with the centre kept, which models take which shape, the request of each wire, Seedream's pixel sizes),
  and against Postgres: a video on each shape, Veo + 1:1 refused at creation, on the shape change and on the model change, a Seedance 1:1 attempt stored with its shape, a keyframe request of 1:1 stored
  as 576×576 from the fake 576×1024, an upload cut to 16:9, an unknown shape refused; the shape field and the greyed Veo on screen. **NOT verified:** a real picture from nano-banana or Seedream cut
  to a shape (their real sizes), real clips of each model on a non-9:16 shape (landscape in particular: Fabric and OmniHuman only tried vertical), and whether the shot picture dialog on screen
  shows the right shape end to end.

## Kling 4.0 and Seedance 2.0 as video models (built 2026-11-29)

Three new entries in the model registry (`studio/models.go`), chosen like any other model (profile default, New video, Draft, Workflow, the video's own page):
- **`kling-4` "Kling 4.0 (720p)"** (`kling/v4/image-to-video`, wire `kling4`): 3–30 s, $0.157/s (billed: 5 s = $0.785), start + end picture, **no audio field and the clip always has
  a stereo track** (`SoundFixedOn`: the screen shows the sound as on and locked, the price is the same, mute it in the editor), no frame-shape field (follows the picture).
  `duration` is sent as an INTEGER (Kling v3 takes a string).
- **`seedance-2` "Seedance 2.0 (720p)"** (`bytedance/seedance-2.0/image-to-video`, $0.3034/s listed, NOT yet billed) and **`seedance-2-fast`** (`…/fast/image-to-video`, estimated $0.244/s,
  billed $1.2197 for 5 s): 4–15 s, `image_url`, `duration` as a string, `aspect_ratio` (sent: the frame is exactly that shape; 9:16 for now, the video's own shape comes with the
  size-per-video work), `generate_audio` (fal's default is ON: always sent, false unless sound was asked; same price either way), `resolution` 720p, end picture.
- New registry fields: `Resolution`, `SoundFixedOn`, `AspectRatios` (the shapes a model can be told; Veo lists 9:16 and 16:9, Seedance 9:16, 16:9, 1:1, 3:4, 4:3, 21:9; none: follows
  the picture), `NoLiveCompare` (fal's live price is one number per endpoint, the top of its range, so the "price changed" warning is off for the new models). `GET /studio/pricing`
  returns `resolution`, `soundFixedOn`, `aspectRatios`; `VideoModelField` locks the sound switch for Kling 4.0 and shows the resolution.
- **Pictures go to fal as links for these models** (`generate.wantsLinks`: Kling 4.0, Seedance, Fabric, OmniHuman): a stored picture (data URI) is uploaded to fal's CDN first (start and end);
  they were tried only with links (Fabric refused a long data URI).
- **Lengths:** `generations.seconds` and `video_shots.seconds` CHECK is now 3–30 (existing DBs: `ALTER TABLE generations DROP CONSTRAINT generations_seconds_check, ADD CONSTRAINT
  generations_seconds_check CHECK (seconds BETWEEN 3 AND 30); ALTER TABLE video_shots DROP CONSTRAINT video_shots_seconds_check, ADD CONSTRAINT video_shots_seconds_check CHECK (seconds BETWEEN 3 AND 30);`),
  `studio.MaxClipSeconds` is 30 (the outer bound), **Kling v3 stays 3–15 (`KlingV3MaxSeconds`) and the lip-sync/narration limit stays 15 (`LipsyncMaxSeconds`)**; each model's own list decides
  (`ValidSeconds`, checked before anything is paid). The fal wait for a clip is 25 min (a 30 s Kling 4.0 clip is not yet timed); the screen polls 20 min.
- **Verified:** unit tests (registry rules, request bodies of both wires, the link rule, the 30 s bound and Kling v3's pin), and in fake mode against Postgres: a video on each new model, a 30 s
  Kling 4.0 shot saved and queued, Seedance refusing 30 s with its own list, attempts stored with the right model, the pricing reply (no live-price warning), and the model list and the locked-sound
  line on screen. **NOT verified:** a real clip through the APP on each (the PoCs were scripts with CDN links: the app path uploads the stored picture the same way), a long Kling 4.0 clip's render
  time, the standard Seedance's real price, how the new models look over a whole video.

## Prompt rules and a prompt linter (built 2026-11-28)

After the owner's first short-film test (the mistakes are listed with the Draft modes in the Realistic /
Cast section, once that PR is merged). The standing prompt (`scriptwriter/prompt.go`) now says: the scene is
the PLACE only (no framing, no style phrase); motion prompts use plain nouns and never role words ("hero",
"costar", "lead character"); end with ONE camera sentence ("Static camera, no zoom." by default; one slow
movement only when asked, never both, and never a move that reveals what is outside the start picture — cut
to a wider picture instead); the picture is the moment BEFORE the action; no negatives in picture prompts;
a feeling is a visible action. The worked example no longer combines "static camera" with a zoom.

`lib/promptLint.ts` runs on the English of every prompt as it is typed (shot cards and the picture dialog)
and shows ⚠ lines, with a one-click fix for role words ("the person"): role words in motion, static camera +
a movement, "reveal", a framing phrase at the start of a picture prompt ("A wide view…", "showing the
full…"), negatives in a picture prompt, an end picture not starting "Only". It only warns, and skips a
prompt whose Thai is ahead of its English. `scripts/promptLint.smoke.mjs` checks it on the owner's real draft
texts (no test framework is installed: `node --experimental-strip-types scripts/promptLint.smoke.mjs`).
**Not detected** (needs the model): a start picture that already shows the action, and too many beats.
Profile name / niche / description limits now count characters, not bytes (Thai is 3 bytes a letter).

## Draft from the owner's source material (built 2026-11-29)

Explainer narration on health topics must be right, and the model writes from memory. The Draft dialog now has an optional
**"เนื้อหาต้นทาง · Source material"** box (≤ 8000 characters, any language): paste an article or notes you have checked and the
draft may take facts, numbers and claims ONLY from it (`scriptwriter.userSourceBlock`, sent with the topic; `Brief.Source`,
`POST /videos/draft` field `source`, error key `source`). What the material does not cover is left out, not filled in; it is never
copied into picture/motion prompts as writing. No source = asked exactly as before. No schema change; the source is not stored
(it is part of one draft request). **Unverified on a real model:** that it really stays inside the material (check the narration
against the source by eye) and what a long source adds to the cost (input tokens only).

## The video model belongs to the video, not the profile (built 2026-11-29)

Before, every clip read its model from the PROFILE at the moment it was made, priced or labelled, so changing a profile's model
repriced and relabelled clips already made, and one video could not mix models. Now:
- **Profile = a default.** `profiles.video_model` / `video_audio` are only what a new video starts with (the profile form and slate say
  "Default"); clips made from a prompt template (no video) also take the profile's and keep it.
- **Video = chosen when it is made.** `videos.video_model` / `video_audio`; `POST /videos` and `POST /videos/draft` take `videoModel`
  and `videoAudio` (left out = the profile's; an unknown key is a 422 `videoModel`, never quietly another model, `studio.ResolveModel`).
  `PUT /videos/{id}/model {videoModel, videoAudio}` changes it later (a field left out stays as it is). The New video box, the Draft
  box and the video's own page show a `VideoModelField` (model + sound + price per second). The Draft box moves the shot length to the
  nearest one the chosen model takes (Veo: 4, 6 or 8).
- **Attempt = keeps what it was asked for.** `generations.video_model` / `video_audio` are copied from the video (or profile) when the
  clip is queued; the worker (`runner.go`), the daily limit (`spend.sql`), the rendering pill (`dashboard.sql`) read these, never the
  profile. Shots made after a change use the new model; a shot whose length the new model does not take says what to change before
  anything is paid (existing check in `queueShot`).
- Existing DBs need: `ALTER TABLE videos ADD COLUMN video_model text NOT NULL DEFAULT 'kling-v3', ADD COLUMN video_audio boolean NOT NULL
  DEFAULT false; ALTER TABLE generations ADD COLUMN video_model text NOT NULL DEFAULT 'kling-v3', ADD COLUMN video_audio boolean NOT NULL
  DEFAULT false;` then fill them from the profile: `UPDATE videos v SET video_model = p.video_model, video_audio = p.video_audio FROM
  profiles p WHERE p.id = v.profile_id;` and the same for `generations g`. Restart api AND worker (`GetGeneration` reads `g.*`).
- **Verified** against Postgres with the fake generator (nothing spent): default from the profile, an explicit model (Veo + sound) on a
  video whose profile is Kling, the attempt stored as Veo + sound while the profile stays Kling, `PUT /model`, the dashboard and spend
  queries, an unknown model refused; the New video box on screen with the price line. Unit test for `ResolveModel`.
  **Not tried:** the Draft box and the video page's selector on screen, a real clip on a non-default model.
- **Why now:** lip-sync clips (a talking person from a picture + the Thai voice-over; OmniHuman 1.5 takes a `prompt`, $0.16/s on fal's page,
  audio under 30 s at 1080p) will be a different kind of model, chosen per video and later per shot. Not built yet: see the next PR.

## Price check, daily limit and the rendering indicator (built 2026-11-27)

- **Live prices.** `GET /studio/pricing` also asks fal's pricing API (`GET api.fal.ai/v1/models/pricing?endpoint_id=…`,
  any API key, no billing permission; cached 10 min, 1 min after a failure) and adds `liveUsdPerSecond` /
  `priceChanged` per model. **What the number is (probed 2026-11-27):** fal answers ONE `unit_price` per endpoint, unit
  "seconds", with no split by option, and it is the top of the range: Veo 3.1 0.40 (with sound; silent 0.20), Veo Fast
  0.15, Kling 0.14 (silent 0.084 on a real bill). So it is a **ceiling**, not the price of a silent clip, and it
  cannot confirm silent prices. The table in `studio/models.go` holds the with-sound price (Kling 0.14, Veo 0.40, Fast
  0.15; an earlier read said Kling 0.126); `priceChanged` is true when fal's number differs from it. The confirm
  dialogs then add a warning, and with sound they use fal's live number. Real cost still arrives after the clip
  (billing-events, Cost column); nothing yet compares estimate to bill automatically.
- **Daily spending limit.** Settings has "Daily spending limit" (`dailyCapUsd`, empty = none) and the browser's time
  zone is saved with it (`dailyCapTz`) so the day starts at the owner's midnight. `internal/spendcap` is checked before
  anything is saved or queued: a clip from a template (`POST /generations`), a shot (`queueShot`, so "generate all"
  counts the shots already queued), and a picture request (`POST /keyframes`). Over the limit → **402** with the
  message. Spent today = the real bill where known, else the model's list price (clips still rendering or not billed
  yet; a failed clip with no bill counts 0; pictures at the image model's list price). If the guard cannot read its
  numbers it lets the spend through and logs it. Verified live: a 1-cent limit refused a picture request with 402 and
  created nothing. Not covered: the script helper (a few cents) and anything started outside the API.
- **Rendering indicator.** The menu bar shows a pill "N rendering" only while something is being made; click opens a
  popover (a bottom sheet on a phone) listing each clip and picture request with what it is, profile, model, length
  and a live elapsed time, linking to the profile. Source: `GET /dashboard/running` (clips + picture requests with
  status pending), polled every 5 s while busy, 20 s idle, and at once after any POST to /generations, /videos or
  /keyframes; the credit balance refreshes when the list shrinks.
  Each clip row shows the picture it starts from (`imageId` or a pasted `imageUrl` on that reply; clips only). The pill is centred with `vertical-align: middle` (the header's space item is a 60 px line box, so an inline-flex button sat on the baseline, 5 px high).
- **Compare takes (`TakesModal.tsx`):** every take is the same height (340 px); a failed or still-rendering one shows a black "video that did not load" player of that size (greyed control bar), a failed one with the overlay "ไม่สำเร็จ" and a "ดู error" button that opens the reason in a popover instead of printing a whole fal error reply in the card.
- The sun/moon theme switch's chosen item is now a circle (antd rounds it less than the track by default).
- **Status tag (`components/Tally.tsx`):** a glowing dot in a capsule tinted with the status colour (`--tally`); Rendering
  still pulses, Done and Failed are still. Stronger capsule/glow in light mode.
- **Profiles page:** a List / Cards switch and a sort (Recently updated, Newest first, Name A–Z, Rendering first), both
  remembered in the browser (`localStorage` `acmp.profiles.view` / `.sort`). A profile with clips rendering shows a pulsing
  "N rendering" tag that links to its Generations tab (from the shared poll `app/useRunning.ts`; picture requests are not
  counted). The card has a cover: the profile's cover picture with the tape stripe under it, or the stripe alone (see "Profile cover
  pictures and product thumbnails"). The default layout is **Cards** (a remembered choice wins; the key is only set once the owner toggles).
  A profile's tabs were Videos, Generations, Prompt templates, Cast, Channels (2026-11-29); since 2026-12-01 the profile page is a home of big buttons (Videos, Generations, Prompt templates, Cast library, Channels, Code films) and a link with ?tab= still opens that tab (see "Profile screens").
- No schema change for any of this.

## The scene is kept once on the video (built 2026-11-29)

Before, Draft copied the scene sentence in front of EVERY shot's picture prompt, so one stray object in it (the bathroom
scale) sat in every shot and fixing it meant editing every shot. Now:
- `videos.scene` / `scene_th` (English for the models, Thai for the owner). Draft stores the scene there, and a shot's
  `picture_prompt` / `picture_prompt_th` hold only what THAT shot's picture shows. `scriptwriter.Draft` has `Scene` and
  `SceneTh`; the parser refuses a scene with Thai letters (the English fields hold none).
- **The scene is joined at the moment pictures are made:** the picture dialog puts `video.scene` in front of a STARTING
  picture's description (`KeyframePicker` prop `scenePrefix`; the confirm shows the joined English). An END picture is not
  prefixed (it is made from the starting picture, only the pose changes). `POST /keyframes` is unchanged: it receives the joined text.
- **Edit it in one place:** a "ฉาก · Scene" box above the shot cards (`SceneBox.tsx`: Thai + English like a prompt, Save scene);
  `PUT /videos/{id}/scene {scene, sceneTh}` (English may not hold Thai letters; ≤ 600 characters). Changing it affects pictures made
  AFTER; pictures already made stay.
- "ให้ AI แก้ช็อตนี้" is told the scene apart ("do not repeat it") when the video has one; without one it behaves as before.
- **Older videos** (made before this) have an empty scene and their shots keep the scene inside their picture prompts; nothing
  is migrated, they work exactly as before and the Scene box says so.
- Existing DBs need `ALTER TABLE videos ADD COLUMN scene text NOT NULL DEFAULT '', ADD COLUMN scene_th text NOT NULL DEFAULT '';`
  and the api restarted. **Verified:** unit tests (parser, revise prompt, Thai-scene refusal) and, on the fake model, a draft whose
  scene shows in the Scene box while the shots' picture prompts hold no scene, and a picture confirm that shows scene + shot prompt.
  Not tried on a real model. The reviewer ("ตรวจด้วย AI") is told the scene apart and reports a stray object in it as a `scene` finding.

## Profile cover pictures and product thumbnails (built 2026-11-29)

- **Profile cover:** `profiles.cover_image_id` (a stored picture, `ON DELETE SET NULL`; the `ALTER` sits after the `images` table in
  `schema.sql` because profiles comes first). `PUT /profiles/{id}/cover` (multipart `file`; JPG/PNG, ≤ 4 MB, the usual 300 px /
  ratio 0.4–2.5 checks) and `DELETE /profiles/{id}/cover` (`profiles/cover.go`); the profile DTO has `coverImageId`. The old cover
  is deleted when replaced or removed, and with the profile, only if nothing else uses it (`DeleteImageIfUnused` and
  `ListProfileImageIDs` know about covers). Set it in the profile form (`CoverField.tsx`, both New and Edit): a picked file is
  previewed and sent when the form is saved, after the profile itself (a failed cover leaves the profile saved and says so).
- **Where it shows:** Cards: a **portrait 3:4** cover (tall enough to show most of a 9:16 shot picture without a too-thin card; a wide uploaded cover is cropped to it) with a band of the profile's stripe under it (no cover: the stripe alone).
  List: the left spine stripe stays and each row gets a 112×72 cover tile (the picture, or a small piece of the stripe so rows line up);
  on a phone the tile sits above the name.
- **No uploaded cover → the first picture of the latest video:** `GET /profiles` also returns `autoCoverImageId` for each profile
  (`ListProfileAutoCovers`): the starting picture of **shot 1** of the profile's most recent video whose shot 1 has a stored picture
  (a shot with only a pasted link has none, so an older video's is used). The cards and list show `coverImageId || autoCoverImageId`,
  cropped toward the top (`object-position: 50% 25%`) because shot pictures are tall. It is filled in the list only, not in
  `GET /profiles/{id}`, and nothing is stored: a new video or a changed shot 1 picture changes the cover by itself; uploading a cover
  overrides it, removing the upload brings it back. The form's cover box says so.
- **Profile page opens on Videos** (the first tab and the default; before it was Generations). The Videos list shows a 48×64 thumbnail
  of **shot 1's starting picture** per video (`GET /videos?profileId=` returns `thumbImageId`, a subquery on shot position 1); a video
  whose shot 1 has no stored picture (nothing yet, or only a pasted link) shows a piece of the profile's own stripe instead.
  Verified on the dev stack with a throwaway empty video (deleted).
- **The Videos list has a List / Cards switch** like Profiles (Cards by default, remembered in `localStorage` `acmp.videos.view`): the same
  portrait 3:4 cover (`components/PortraitCover.tsx`, shared with the Profiles page) with shot 1's picture or the stripe, title, shots ·
  seconds · date, Open / Delete.
- **Product thumbnails:** the Products table shows the product's first picture (56 px, click to enlarge; a dashed box when it has
  none); `GET /products` returns `thumbImageId`; the list reloads when the pictures dialog closes so a new first picture appears.
- Existing DBs need `ALTER TABLE profiles ADD COLUMN IF NOT EXISTS cover_image_id uuid REFERENCES images (id) ON DELETE SET NULL;`
  and the api restarted. **Verified** against the dev stack: create with a cover, replace (old picture 404), remove, a 100 px picture
  refused (422 with the reason), deleting the profile removes the cover picture; the cards, list (desktop and phone) and the product
  thumbnail on screen. Test profile deleted.

## Talking shots: a lip-sync model makes a person say the voice-over (built 2026-11-29)

For the short-film mode: a shot can be a TALKING shot, made from its starting picture (a person) and its Thai voice-over by a lip-sync
model, instead of by the video's model. Thai lip-sync is NOT confirmed by any vendor (no page lists Thai); it has to be heard.
- **Per shot, not per video.** `video_shots.lipsync_model` ('' = an ordinary clip; else a key in `studio/lipsync.go`). Set with its own
  call, `PUT /videos/{id}/shots/{shotId}/lipsync {lipsyncModel}` (clears the shot's OK), never with the plan, so saving a plan cannot
  reset it. The shot card's Clip box has a switch "คลิปปกติ / 🗣 คนพูด" and a model list. A lip-sync model is NOT in the video-model
  registry (a video's model cannot be one; a test checks it).
- **Models** (`studio.LipsyncModels`, read from fal's API pages 2026-11-29): **OmniHuman 1.5** (`fal-ai/bytedance/omnihuman/v1.5`; inputs
  `image_url`, `audio_url`, optional `prompt`, `resolution`; fal lists $0.16/s, one number with no split by resolution) and **VEED
  Fabric 1.0** (`veed/fabric-1.0`, no `fal-ai/` prefix; `image_url`, `audio_url`, required `resolution`, no prompt; $0.15/s at 720p).
  Both are asked for 720p so the two compare. Output is `video.url`. Adding a model = an entry in `lipsync.go` + a `Wire` case in
  `generate.planLipsync`.
- **Length and price follow the audio.** `studio.LipsyncSeconds`: the voice-over rounded UP to a second, at least 3, at most 15 (the
  generation row holds 3–15; longer audio is refused with a message to shorten it). Price = list price × that. The attempt row stores
  the lip-sync key in `generations.video_model` (so the daily limit, the rendering pill and the dashboard price and label it right via
  `studio.ClipUSDFor` / `ClipLabel`). The shot's motion prompt is sent as written (no style wording) and is optional; Fabric ignores it.
  A talking shot needs a starting picture and a voice-over (422 `voice` / `imageId` otherwise) and ignores the end picture and the
  video's sound setting. `videos.planClip` is the one place that works out an attempt (ordinary or talking); `GET /studio/pricing`
  also returns `lipsync` (models, price per second, resolution, max seconds). `lib/clip.ts` `shotClipInfo` mirrors it for the screen
  (card, confirmation, storyboard total, video total; `scripts/clip.smoke.mjs`).
- The worker (`runner.go`) reads the shot's voice-over when it runs; the generator uploads it to fal's CDN and sends the link as `audio_url` (a data URI is refused).
- Existing DBs need `ALTER TABLE video_shots ADD COLUMN lipsync_model text NOT NULL DEFAULT '';` and api AND worker restarted.
- **Verified** (fake generator, nothing spent): unit tests (registry, seconds rounding, prices, request bodies for both models, spend limit
  with a talking clip, smoke test of the helper); against Postgres: refusal without a voice, a 8.4 s voice made a 9 s attempt stored as
  `omnihuman-1.5`, approval without a prompt, switching back to an ordinary clip (length and price return); the card on screen.
- **First real try (owner, 2026-11-29): fal REFUSED the audio as a base64 data URI** (`http 422 ... audio_url ... file_download_error`, raised when the job ran, after submit; the billing lookup found no charge for it,
  which can lag a few minutes). Fixed: the generator uploads the voice-over to fal's CDN and sends the link (`generate/fal_upload.go`: POST
  `https://rest.fal.ai/storage/upload/initiate?storage_type=fal-cdn-v3` with `{file_name, content_type}` and the key gives `{file_url,
  upload_url}`, PUT the bytes to `upload_url` with no key, `file_url` is public; fal's docs do not describe this REST flow, it was checked
  by hand with a probe file and by a unit test; how long fal keeps the file is not documented). A picture as a data URI WAS accepted.
- **Playback of a talking clip (owner's finding, 2026-11-29: after the cut from shot 1 to shot 2 the mouth had already shut when the word
  "สวัสดีค่ะ" was heard).** A lip-sync clip CARRIES the voice-over itself, synced by the model (checked on the Fabric clip: it has an audio
  track, 5.72 s = the audio's length, 736×1312). The shot player and "เล่นทั้งวิดีโอ" were made for SILENT clips: they mute the clip and
  start the separate voice-over mp3 by script, which begins a moment after the picture, so the mouth runs ahead of the word. Now a take
  made by a lip-sync model (`attempt.talking`, from `generations.video_model`) plays with its own sound and no separate audio is laid over
  it; `plan.txt` and the clip list say "use the clip's audio, do not lay the mp3 over it" (in the editor too: the zip's `audio/shot-NN.mp3`
  of a talking shot is only a copy). Also seen: frame 0 of the Fabric clip is not the start picture (a soft smile, mouth closed) but a
  pursed mouth, i.e. the model starts articulating at once, with no lead-in (the owner confirmed it on the clip right after generating: the mouth is
  pursed in frame 0, before any sound, while the start picture smiles; ElevenLabs' first word is at about 25 ms). **Lead-in (built, NOT yet tried on a
  real clip):** `studio.LipsyncLeadInMs` = 400 ms of silence goes in front of the voice-over before it is sent to the model
  (`internal/audiopad`: all-zero MPEG-1 Layer III frames of the file's own format placed after the ID3 tag, no ffmpeg; checked on the owner's real
  voice-over by decoding it in the browser: +418 ms, the first 400 ms exactly silent, speech starts at 443 ms instead of 25 ms, the rest matches). The clip
  is longer by about that much and the estimate counts it (`LipsyncClipMs`, 5.7 s of voice → 7 s ≈ $1.05 on Fabric, an upper estimate: fal bills the
  audio's real length); the card says so. The separate stored voice-over is NOT padded (a talking clip plays with its own sound). A file that is not
  such an MP3 is sent as it is (logged). **To judge with one real clip:** does frame 0 now match the start picture, and does the cut from shot 1 flow?
  If 0.4 s is not enough or too much, change the one constant. Trim the calm start in the editor if not wanted.
- **Owner's verdict on the lead-in (2026-11-29): 0.4 s is just right.** Also found, measured on the owner's clips (`videoWidth × videoHeight`):
  start picture 768×1344 (0.5714, that is 4:7, not 9:16 = 0.5625); **Kling 724×1268 (0.5710: follows the picture)**, OmniHuman 704×1248 (0.5641),
  **Fabric 736×1312 (0.5610)**. So a Fabric take is about 1.8% narrower than a Kling one: next to it, in an editor whose canvas follows the first
  clip, it shows thin black side bars (the owner noticed). It is NOT cropped: the person sits at the same place in frame as in the picture (the lip-sync
  model re-scales the picture to its own pixel grid). In CapCut: set the canvas to 9:16 and fill each clip (the three are within 2%, under 1% is cut
  from the sides). **Idea, built later (2026-11-29, see "The frame shape belongs to the video"):** make every generated picture exactly 9:16 (768×1344 → 756×1344, a 6 px crop each side with the
  standard library, no resampling), then Kling clips are 9:16 too and all three models land within 0.3% of each other; existing pictures stay as they are.
- **NOT verified (needs real money, the app asks first):** that the uploaded link then works for a real clip, that either model speaks Thai well
  (the whole point), whether OmniHuman's `prompt` steers gestures (fal's page only says "guide the video generation"), the real prices
  (resolution may change OmniHuman's), how different the two look from Kling next to each other in one film, and that a picture with
  the mouth closed and the person facing the camera works best (a guess). A first test: one 5–8 s shot, the same picture and voice on
  both models, then once more on OmniHuman with a gesture prompt (about $2–3 in all).

## Dashboard (built 2026-11-27)

Two screens read `GET /dashboard?tz=<IANA zone>` (`internal/dashboard`, queries in `db/query/dashboard.sql`):
**Home** (`/`, the page after sign-in — credits left, spent today, clips rendering, recent failures; the four
getting-started steps show instead until a profile exists) and **Dashboard** (`/dashboard`, its own menu entry: the
full picture below). On a phone the tab bar is Home, Dashboard, Profiles, Products, Account (Settings is in the
Account sheet). One reply holds: spend (this month / all time /
per day for 30 days / per profile, from `generations.cost_usd`; clips with no bill are counted apart, never as $0),
clips rendering and the latest failures, production counts (videos, shots OK'd / made, finished clips not
published), YouTube uploads (7 d / 30 d / total / latest) and Shopee products (pinned or not). Day and month
boundaries follow the browser's time zone. It only reads existing tables; no schema change. **Not built (slots are
shown as "Not connected"):** YouTube views/likes (the Data API `videos.list` statistics part may work with the
`youtube.readonly` scope already granted — to be tried; watch time and revenue need `yt-analytics.readonly`, a new
consent) and Shopee clicks/orders/commission (Phase 3 B).

## The 2D style and Thai voice-over (2D built 2026-11-28; voice researched, not built)

**2D = flat vector cartoon for educational clips, and EACH 2D profile has its OWN look** (owner,
2026-11-28, correcting my first reading, which made one shared look: line work, colouring and the way of
telling belong to the profile). Where each part lives:
- `studio.Style2D` recipe (`studio.go`, `flatLook`) holds only what ALL flat drawings share: outlines of
  one weight, solid flat fills, matte, two-dimensional, simple shapes, plain background, no
  gradients/shading/3D, no text or letters (a test forbids fixing any colour there). The clip wording
  (`ImageSuffix`, NOT empty unlike realistic) says shapes move like cut-outs and nothing turns in 3D or
  changes perspective.
- **The profile's own look:** `profiles.look_notes` (English, ≤ 1200 characters; "Look notes" on the profile
  form for fal profiles): outline weight, colours (names or hex), how things are drawn. `Recipe.WithLook`
  adds them to every picture prompt and text-only clip of that profile (not to clips made from a picture:
  the picture carries the look). Works for any style.
- **Style reference picture:** a new cast role `style` (an example frame of the look). It is sent with
  every picture request (ticked by default, like the hero), described as "the style reference (copy only
  its drawing style, line weight and colours, never its content)" plus an instruction to draw in exactly
  that style. A picture pins the look harder than words; each profile uploads its own frame. The Draft
  writer is not told about it (`storyCast`).
- **The way of telling** is the profile's `description` (tone, audience, pacing, do/don't), which Draft
  already receives, plus the `flatRules` Draft adds for `2d` (one visual idea per shot, diagram-like
  pictures, cut-out motion, no words in pictures, a shot a narrator can speak over).
- Existing DBs need `ALTER TABLE cast_members DROP CONSTRAINT cast_members_role_check, ADD CONSTRAINT
  cast_members_role_check CHECK (role IN ('hero','costar','prop','place','style'));` and `ALTER TABLE
  profiles ADD COLUMN look_notes text NOT NULL DEFAULT '';`.
- **Unverified:** that Kling keeps a flat picture flat in a clip (it tends to add depth/shading), and that
  the wording, the notes and a style frame hold line and colour across shots; needs a real test (about
  $1–3).

**Thai voice-over — what is needed (research 2026-11-28, from the model pages):** clips stay silent
(Kling's own audio is Chinese/English only); narration is added by a Thai TTS. Candidates and what the pages
state: **fal MiniMax Speech-02 HD** (`fal-ai/minimax-tts/text-to-speech`, $0.10 per 1K characters; Thai is
in `language_boost`, a recognition hint; returns `duration_ms`) and **Speech 2.8 Turbo**
(`fal-ai/minimax/speech-2.8-turbo`, $0.06 per 1K; input field is `prompt`; `duration_ms`; `<#x#>` pauses);
**fal ElevenLabs** Multilingual v2 and Eleven v3 ($0.10 per 1K; per-word `timestamps`; the fal pages do NOT
list Thai, only a `language_code` that errors if unsupported — ElevenLabs' own site advertises Thai, so test
it); **Azure Speech** th-TH (Premwadee, Niwat, Achara; MAI-Voice-2 HD voices in preview; price not readable
from the page) and **Google Cloud TTS** th-TH (Standard, Neural2, Chirp 3 HD with ~30 voices; no SSML or rate
in Chirp 3 HD; price not read). Not read: Botnoi (Thai-specific), OpenAI/Gemini TTS. fal-hosted options
keep ONE key and one bill (Settings already holds it). Cost scale: a 30 s Thai narration is roughly 300–450
characters, so a few cents on fal. **Evidence on which Thai voice sounds most real (searched 2026-11-28): there is NO independent Thai
ranking.** Artificial Analysis' Speech Arena (blind listener votes, Elo, 106 models; top at the time read:
Qwen-Audio-3.1-TTS-Plus 1350, Eleven v4 Turbo 1344, Eleven v4 1340, StepAudio 3 1309, Cartesia Sonic 3.6 1297,
Speechify Simba 3.5 1297, Gemini 3.8 Flash TTS 1285) is English-only (raters are US/UK natives; Thai is not on its
language list). The one Thai head-to-head is the JaiTTS paper (arXiv 2604.27607, run by its own developers, 20
native Thai listeners, 30 texts, blind pairs): JaiTTS beat ElevenLabs eleven_v3 161–19–20 and MiniMax
speech-2.8-hd 122–40–38 (wins–ties–losses of 200 each; no MOS; newer ElevenLabs v4 not tested; JaiTTS is a
voice-cloning model whose API/price are not stated). Read as weak evidence that MiniMax 2.8 HD is closer to
that model than eleven_v3 is. Vendor claims only for ElevenLabs ("1m+ users", Thai page), MiniMax ("300+
Thai voices") and Botnoi (page did not render). No Thai usage statistics for creators were found.
**Therefore the choice is made by listening to the same Thai text** (step 2 below).

**Plan:** (1) per-shot narration text (Thai, `narration_th`) — it, not the
picture, sets the shot length (estimate from characters, calibrated on real audio; warn when it will not fit);
(2) a "voice samples" step that speaks the SAME Thai paragraph with each candidate so the owner picks by
listening (cents); (3) the chosen TTS behind a `Voice` interface in `internal/` like the generators, audio
per shot (decide where it is kept: Postgres like pictures, or R2), a play/download list for the editor;
(4) an "Explainer" Draft format that writes the narration (hook question, 2–3 points, recap) with the
shots. Joining audio and clips stays manual in CapCut (ffmpeg would be a new dependency: ask first).

## 2D drafts: the scene is the background only, ideas inside the character are drawn on it (built 2026-11-29)

Found on the owner's explainer draft ("ลดน้ำหนักแต่น้ำหนักขึ้น", shot 3): the model put the video's theme (a bathroom scale,
"in the centre of the frame, nothing else around it") into the **scene line**, which is copied in front of EVERY shot's picture
prompt, so the shot's own picture (a stomach icon "in the middle") fought it, and the character was pushed "nearby" instead of
carrying the icons. `flatRules` (`scriptwriter/modes.go`, 2D only) now says: the scene is ONLY a background (colour, plain
surface), no object, icon, symbol, character or negative; and when the idea happens on/inside the character (digestion,
weight), draw the icons ON the character, which stays the main subject, with arrows and changes left to the motion prompt and
the end picture (the starting picture is the moment before the action). Affects new drafts only: shots already drafted keep
their scene sentence (edit it out, or use "แก้ช็อตนี้ด้วย AI" once built). The ⚠ on negatives in a picture prompt
(`promptLint`) already covered the scene sentence, since the scene is part of the stored picture prompt. **Unverified on a real
model:** that it follows the new rules; drafts made after "The scene is kept once on the video" keep the scene apart (older shots still carry it in their picture prompts).

## Picture zoom and small hints (built 2026-11-28)

AI pictures were too small to judge. `components/ZoomableImage.tsx` wraps antd's `Image` preview (full
screen, zoom, Esc to close; no new dependency): a shot's starting and end picture, cast pictures and
product pictures open large when clicked. In the picture dialog a candidate is picked by clicking it, so
it keeps that click and has its own "ขยายดู" link (`ZoomLink`) under it; candidates are also bigger
(140×249). Hints: cast notes and product picture labels should be written in English ("cap open"), since
they are sent to the image model as typed (names may stay Thai); when the English picture prompt holds a
count ("exactly three bottles") and fewer than 3 pictures are asked for, a hint suggests 3–4 because image
models often get counts wrong. **Verified on screen:** clicking a cast picture opens it large. **Not
looked at on screen:** the "ขยายดู" link and the count hint (they need candidate pictures; type-checked only).

## Pictures made for a shot are kept when the dialog closes (built 2026-11-29)

Before, closing the picture dialog threw away the pictures just paid for. Now a request made for a shot's start or end
picture is **kept** and shown again when the dialog reopens (with "รูปที่สร้างไว้ครั้งก่อน … กด Make new pictures เพื่อแทนที่").
- `keyframes.context` (`shot:<shot id>:start` / `:end`, empty = the Generate dialog, which still throws its request away on
  close). `POST /keyframes` takes `context`; the server then discards the earlier request kept for the same place (and the
  pictures nothing else uses) — **one kept request per place**. `GET /keyframes/latest?profileId=&context=` returns the newest
  non-failed one or `{"keyframe": null}`.
- A kept request whose shot was deleted is swept away (with its unused pictures) the next time any request is made
  (`ListOrphanKeyframes`); no foreign key, so a stray row is harmless until then.
- Existing DBs need `ALTER TABLE keyframes ADD COLUMN context text NOT NULL DEFAULT ''; CREATE INDEX IF NOT EXISTS
  keyframes_context_idx ON keyframes (profile_id, context) WHERE context <> '';` and the api AND worker restarted (the
  worker reads `keyframes` with `SELECT *`, so an old worker fails on the new column).
- **Verified** against Postgres with the fake generator (nothing spent): pictures reappear after close and reopen, a new
  request replaces the old one and its pictures, one row per place. Not looked at: the end-picture dialog.

## Thai voice samples (built 2026-11-28)

The voice-over plan is in the 2D / Thai voice section (research, candidates, order of work). This is its
step "listen before choosing": Settings → **Thai voice samples**. The owner keeps or replaces a Thai text (a
~300-character educational paragraph is the default), ticks candidate voices, confirms the price, and each
voice speaks the SAME text, with an audio player per voice. Nothing is saved (fal keeps each file at least
7 days); a voice that fails (ElevenLabs may refuse Thai) shows its own error and costs nothing.
- Registry `studio/voices.go` (`VoiceCandidates`): MiniMax Speech 2.8 HD ($0.10 per 1K characters) with the
  three Thai system voices from MiniMax's own list (`Thai_female_1_sample1` "Confident Woman",
  `Thai_male_1_sample8` "Serene Man", `Thai_female_2_sample2` "Energetic Woman"), MiniMax 2.8 Turbo ($0.06)
  with two of them, ElevenLabs v3 and Multilingual v2 (default voice Rachel, `language_code` "th"; $0.10).
  A 400-character text on four voices is a few cents.
- `generate.FalVoice` (`generate/voice.go`) builds the body per family: MiniMax 2.8 takes the text in
  `prompt`, `language_boost: "Thai"`, `output_format: "url"` (the default is hex) and
  `voice_setting.voice_id`; ElevenLabs takes `text`, `voice`, `language_code`. The reply holds `audio.url`
  and, for MiniMax only, `duration_ms`. `FakeVoice` (AI_FAKE_FAL=1) returns a second of silence as a data URI.
- API: `GET /voice/candidates` (voices, prices, limits), `POST /voice/samples` `{text, candidates[]}` →
  `{results[{key,label,ok,audioUrl,durationMs,costUsd,error}], chars, totalCostUsd}`; 20–1500 characters, at
  most 12 voices (with `customVoices`); the daily spending limit is checked first (402), the voices run at once.
- **Heard by the owner (2026-11-28, same Thai text):** **MiniMax 2.8 misread Thai a lot** (HD and Turbo,
  the Thai system voices); **ElevenLabs v3 read it without a mistake, accent acceptable** (voice Rachel,
  `language_code: "th"` accepted on fal, no duration in the reply). The ElevenLabs **Multilingual v2 model
  does not support Thai**; the voices **Aria and Brian read Thai but not well** (first reported the other way
  round, corrected by the owner), and all three were removed. After hearing every voice the owner KEPT four:
  **Rachel, Sarah, Roger and Chris** (ElevenLabs v3; Charlotte, Daniel and George were dropped). MiniMax stays supported in `generate/voice.go` but is
  not offered. **Chosen model: ElevenLabs v3** ($0.10 per 1K characters). The four voices are the choices a narrator is picked from (likely per profile, to decide).
- **Choosing among voices that differ:** ElevenLabs' official per-voice descriptions (gender, age, accent,
  tone) were NOT reachable (help centre 403, voice library is script-rendered), so none is invented here; the
  authenticated `GET /v2/voices?category=premade` would return them. The screen instead lets the owner
  (1) try any other voice by typing a name or an ElevenLabs voice id, or clicking one of fal's example names
  (`studio.CustomVoice`: letters, digits, space, `_`, `-`; spoken in v3; up to 12 voices per request),
  and (2) write a note under each voice they heard (kept in the browser's localStorage, key
  `acmp.voiceNotes`).
- **Deadline:** ElevenLabs' docs say its **Default voices (the names fal lists: Rachel, Sarah, Roger…) expire
  on 2026-12-31** and are replaced by "Infinity" voices (marked ∞ in the Voice Library, "an infinite notice
  period"). Those docs give no Infinity names or ids, no API or Thai statement for them, and fal's `voice`
  field page says nothing about ids or library voices. So a narrator chosen among the Default voices works
  only until then; **before building on one, test an Infinity / library voice id through the custom field**
  (and keep the narrator as a setting, not code, so it can be swapped). Voice Library voices are not
  available to ElevenLabs free-tier API users.
  Samples are not counted in the daily spend or the dashboard (like the Draft and translations), though fal
  credits drop.

## Narration and the voice-over of a shot (built 2026-11-28)

For clips with a narrator (the 2D educational ones): the clip is silent, the Thai narration is spoken by a TTS
and joined in the editor. Order: write the narration → speak it → set the shot length from the audio → pictures
→ clips (a clip's length fixes its price, so the audio comes first; a picture does not depend on it).
- `video_shots.narration_th` (Thai, ≤ 1500 characters): what the narrator says over the shot. Plain Thai, no
  English twin (ElevenLabs reads Thai directly); never sent to a picture or video model, so it never affects the
  OK (approval). Saved with the rest of the plan (Save, or when the voice is made).
- `shot_audio` (one row per shot, replaced when spoken again): the MP3 bytes in Postgres like pictures (the fal
  link expires after at least 7 days; move to R2 when it exists), the voice key, the exact text spoken and
  `duration_ms`. **The duration is approximate**: fal's ElevenLabs reply carries none, so it is worked out from the
  size of the 128 kbps CONSTANT-bitrate MP3 we ask for (`output_format: mp3_44100_128`,
  `generate.ApproxMP3DurationMs`, about ±0.1 s). MiniMax would return a real `duration_ms` (used when present).
- **Narrator voice = per profile, and changeable:** `profiles.narrator_voice` (a key from `studio/voices.go`, or
  `custom:<name>` for a voice the owner named; "" = none), set in the profile form ("เสียงพากย์ · Narrator
  voice": the kept voices, "none", or "other voice…" with a name/id) or by "ใช้เป็นเสียงพากย์ของ Profile…" under a
  voice heard in Settings → Voice. Changing it later is fine: shots already spoken keep their audio until
  spoken again. The voice of a video's shots is its profile's (`videos.narrator`). ElevenLabs' Default voices
  expire 2026-12-31 (see above), so the narrator is data, not code. (A first version of this PR had one global
  `narratorVoice` setting; the owner asked for per profile, and it was removed.)
- **Settings is now vertical tabs** (top tabs on a narrow screen): Keys, AI models, Spending (one form, one Save
  button in each, all panes rendered so a tab never opened keeps its values) and Voice (the voice samples, not part
  of the form; Enter in its text boxes does not save the settings).
- API: `POST /videos/{id}/shots/{shotId}/voice` (speaks the saved narration with the narrator; 422 without
  narration or narrator; the daily limit is checked first, 402; returns the shot), `GET …/voice/audio` (the MP3),
  `DELETE …/voice`. The shot DTO has `narrationTh` and `voice {voice, text, durationMs, sizeBytes, createdAt,
  current}` (`current` = the narration is unchanged since the audio was made).
- Screen (shot card): a Thai narration box with the characters and an ESTIMATE of the time
  (`lib/narration.ts`, `SPEECH_CHARS_PER_SECOND = 11`, a guess to calibrate on real audio) and a warning when it
  will not fit the shot; "สร้างเสียง" (confirms with the price, saves the plan first, replaces the old audio); a
  player with the real length; "ตั้งความยาวช็อตเป็น N วินาที ตามเสียง" (the shortest length the video model takes that
  holds the audio plus 0.5 s; not saved until Save); "ลบเสียง". `scripts/narration.smoke.mjs` checks the helpers.
- Existing DBs need `ALTER TABLE video_shots ADD COLUMN narration_th text NOT NULL DEFAULT '';`, `ALTER TABLE profiles ADD COLUMN narrator_voice text NOT NULL DEFAULT '';` and `CREATE TABLE
  shot_audio …` (see `db/schema.sql`). Restart the api.
- **Not done / unverified:** a real voice made from a narration (the first one also tests that fal returns an
  https MP3 link that `FetchAudio` can read, and that the 128 kbps duration is right), the characters-per-second
  guess, (Draft writing the narration and the voice link in the editor list were built later, see their sections),
  and voices longer than ~1500 characters. Voice-over costs are not in the daily spend or the dashboard
  (like the Draft and translations), though the daily limit is checked before speaking.

## Explainer draft — the Thai narration written with the shots (built 2026-11-28)

"Draft with AI" has a fourth format, **Explainer** (`scriptwriter.ModeExplainer`, "ให้ความรู้"), for the 2D educational
clips with a narrator. What the owner's first narrated video showed was missing: Draft knew nothing about narration, so the
owner wrote the Thai by hand and the shot lengths were guessed.
- **The narration is written first and sets the length.** Every shot comes back with `narrationTh` (saved to
  `video_shots.narration_th`, no English twin). The shot's seconds = the shortest length the profile's video model takes that
  holds the narration plus 0.5 s (`studio.SecondsForNarration`, same 11 characters/second guess as the screen's
  `lib/narration.ts` — adjust BOTH after real audio is measured). In this format the "seconds" box means the **longest** a shot
  may be (default 8 s, `studio.ExplainerSeconds`), and the request tells the model the character budget that fits it
  (`studio.NarrationBudget`: 8 s → 82 characters). A narration that fits no allowed length keeps the longest, the response says
  how many (`tooLongShots`) and the screen warns. The video's total length is the sum of the real shot lengths.
- **Rules the model is given** (`scriptwriter/modes.go`, `explainerRules`): hook → one point per shot → recap → one line of
  caution when the topic touches health/money/safety; each narration starts with a Thai word, never a loanword (the voice takes
  its accent from the first words — the owner's finding on "แคลอรี่ ดีฟิซิท", a hypothesis not confirmed by ElevenLabs' docs),
  loanwords in the middle/end after Thai context and spelled the same way every time; Thai letters only, no Latin letters, no
  digits, numbers spelled out; no invented statistics or sources; no commands as medical/financial advice; the narration never goes
  into picture or motion prompts. `flatRules` (2D) now also says how to show an idea with no words: quantity by size/count of
  simple shapes, comparison side by side or on a balance, change by an arrow, a food or body part by one icon.
- **Enforced, not just asked:** `parseWith` refuses a reply whose narration is empty, holds Latin letters or digits, or does not
  start with a Thai letter (`narrationProblem`); the existing one retry tells the model what was wrong (each try is paid).
  The shot card shows ⚠ lines for the same things (`narrationWarnings`). A loanword written in Thai letters cannot be
  detected, so a line that starts with one is only avoided by the prompt.
- No schema change (`narration_th` already exists); `CreateShotWithPlan` takes it as `$9`.
- **An explainer of ONE shot tells the whole story (2026-12-03).** Found on the owner's "นาฬิกาแห่งโลก" (Omni, 1 shot, 15 s asked): the structure above spreads hook / points / recap over several shots, so with one shot the model wrote only the hook question (64 characters → a 7 s clip that never gave the answer). Now `explainerOneShotRules` (system) and the request say the one narration carries hook → answer with one or two facts → a closing sentence (+ the caution line when needed), using 80–95% of the budget (15 s: about 127–151 characters). `shortNarration` in `draftFrom`: a one-shot narration under 60% of its budget is asked once more, told how many characters it has and needs; the second answer is kept as it is, and if that call fails or is unusable the first draft is kept (never lost, both answers are paid for). Several shots are unchanged (a short line is a short shot by design). **Verified:** unit tests (`explainer_one_shot_test.go`: the rule only for one-shot explainers, the target in the request, the retry with its reason and the longer answer kept, the short draft kept when the retry is short again, not JSON or errors, no retry for several shots), `go test ./...`. **Not tried on a real model** (does it now answer the question inside the shot, and how often it needs the second ask).
- **Verified:** unit tests (budget, lengths, parser, retry, fake LLM) and the dialog end to end on the fake LLM (4 shots of
  6, 8, 5, 6 s; the warnings on an English-first line). **Not verified against a real model:** that it follows the rules (Thai
  letters only, starts with a Thai word, stays within the budget), the quality and accuracy of the narration (facts must be
  checked by the owner), what a draft costs (more tokens than before: narration in Thai), and the 11 characters/second guess.
- The profile "Calorie Deficit" has **sound on** (Kling with audio is ~1.5x the price of silent and its audio is Chinese/English
  only): a narrated 2D profile should normally have the sound switch off.

## Shot card sections and playing a clip with its narration (built 2026-11-28)

- The shot card (`app/profiles/[id]/ShotCard.tsx`) is four numbered boxes (`Section`): **1 Pictures** (start / end),
  **2 Prompts** (motion, picture, end picture), **3 Narration** (text, voice, audio), **4 Clip** (length, Generate,
  the newest attempt and its player). One **Save** sits under all of them with an "unsaved changes" note. No data or
  API change.
- **Play with sound:** `ShotPlayer.tsx` shows the take's `<video>` (normal controls, muted while a narration exists)
  and a hidden `<audio>` of the shot's voice-over that follows it: it starts, pauses and seeks with the video (checked
  on screen: audio within ~3 ms of the video after a seek). Without a voice-over it is the plain clip player. If the
  narration changed after the audio was made, it says the old audio is what is heard. The clip's own sound (a profile
  with sound on) is muted on purpose: it is Chinese/English, not the narration. Drift is not tracked after a start, only
  re-aligned at each play/seek. Playing every shot in a row is built too (see "Play the whole video and hand the clips to the editor").

## Tooltips and the credit popover (built 2026-11-29)

- **Tooltips were black on black:** antd draws tooltip text with `colorTextLightSolid`, which this theme sets to black
  (text on the tungsten primary button). `providers.tsx` now gives `Tooltip` its own `colorBgSpotlight` and
  `colorTextLightSolid` (dark bubble + light text on paper; grey bubble + chalk text on black). Anything else antd
  draws with that token on a dark fill would have the same problem; none was found.
- **Credit in the menu bar** (`app/CreditsBadge.tsx`) is a button; clicking it opens a popover with the balance, "เติมเครดิตที่ fal"
  (`https://fal.ai/dashboard/billing`, the page fal's docs/FAQ send people to for adding credits), "เปิดเว็บ fal.ai"
  (`https://fal.ai/dashboard`) and a refresh. Both open in a new tab. **No deeper link to a top-up dialog is known to exist**
  (none is documented), so the first button lands on the Billing page; a signed-out visitor is asked to sign in by fal.
  Not seen with the owner's fal account, so whether Billing opens straight to the add-credit control is unverified.

## "ให้ AI แก้ช็อตนี้" — rewrite one shot's prompts from a sentence (built 2026-11-29)

For a shot that came out wrong, the owner types one sentence of what it should show (Thai or English) instead of
editing three prompts by hand. A button at the top of the shot card's Prompts box opens a small dialog.
- `POST /videos/{id}/shots/{shotId}/revise` `{instruction}` → `{picturePrompt, picturePromptTh, endPicturePrompt,
  endPicturePromptTh, prompt, promptTh, costUsd, model}`. **Saves nothing:** the screen puts the three pairs into the shot's
  boxes (so Save is lit) and keeps what was there for "ย้อนกลับ". `scriptwriter.Writer.Revise` uses the same LLM route
  and `scriptModel` as Draft; the system prompt is `systemFor(profile style + cast)` (all the studio's rules, incl. the 2D
  ones) plus a "rewrite ONE shot, reply with this JSON" task. The user prompt carries the instruction, the shot's current
  prompts, its narration, the previous/next shots' starting pictures (context only, not rewritten), the channel and the cast.
  `picturePrompt` must be complete (it states the background; the stored text may start with the scene sentence copied to every
  shot, whose stray object/negative the model drops). An end picture is kept only when the shot has a next shot. One retry,
  told what was wrong (Thai letters in an English field, a missing Thai twin, empty prompt), costs added.
- The dialog button says "ไม่กี่เซ็นต์ที่สุด" (an estimate: fal bills per token, known only afterwards; the toast shows the real
  cost). Not counted in the daily limit or the dashboard (same as Draft and translations).
- **Does not touch pictures:** a picture already made for the shot stays; the toast says to press Change to make a new one from
  the new prompt. Fake mode (`AI_FAKE_FAL=1`) returns a fixed revision.
- **Verified:** unit tests (request, prompt, parser, retry), and on screen with the fake model: boxes updated, Save lit, undo
  restored the exact texts, nothing saved. **Not verified with a real model:** that it follows the instruction and the 2D rules
  (the owner's case: the character stands on the scale with a stomach icon on it and a food icon on that).

## Play the whole video and hand the clips to the editor (built 2026-11-29)

Frontend only, no API or schema change.
- **"▶ เล่นทั้งวิดีโอ"** (`PlayAll.tsx`, beside "Clips for your editor"): a dialog plays every shot's take in order, each with its
  voice-over (the clip is muted while a voice-over plays), moves on when both the clip and the voice have finished, shows the
  narration, "Shot n / N", the total seconds, and has previous / play-pause / next / restart. Shots with no take yet are skipped
  (it says how many); a shot with narration but no voice-over says so. Nothing is joined or saved: it is the clips' own fal links
  plus the stored narration audio one after the other, so a short gap between shots (the next clip loading) is expected.
- **"Clips for your editor"** (`ClipList.tsx`) now also lists each shot's **voice-over download** (the MP3 is a file in this app,
  served with the session cookie, so it is downloaded here, not linked from text; its length and whether the narration changed
  since are shown), flags a narration with no voice-over, and has **"Copy plan"** and **"Download plan (.txt)"**: title, shots made,
  and per shot the seconds, clip link, voice-over length and narration, in order. "Copy all links" stays.
- **"⬇ Download all (.zip)"** (`GET /videos/{id}/export.zip`, `videos/export.go`): one zip with a **`video/`** folder
  (`shot-01.mp4` …, the take in use), an **`audio/`** folder (`shot-01.mp3` …, the voice-overs) and a **`plan.txt`** (order, seconds,
  narration, and a NOTE for anything that could not be downloaded). It is built by the Go backend with the standard library
  (`archive/zip`, no new dependency) and **streamed**: each clip is read from fal as it is written out, so nothing is stored (the
  old "never store full videos" rule held when this was written; since 2026-11-30 clips may be stored with an expiry, and the zip will then read the stored copy first) and nothing is held in memory but the small audio files. Media are stored, not re-compressed.
  A clip fal no longer serves (links last at least 7 days) is skipped and noted in `plan.txt`, so the zip stays valid; a shot
  with no clip and no voice-over has no entry; 404 when nothing at all can be downloaded. The browser downloads it by opening
  the link (session cookie), so it starts at once and takes as long as the clips take. Spends nothing.
  **Verified:** unit tests (folders, contents, stored method, plan text, failed clip skipped, write error stops) and against
  the real dev stack: 200, `application/zip`, ~3.7 MB for the 2-shot video with `video/shot-01.mp4`, `audio/shot-01.mp3`, … and `plan.txt`.
  Not checked: the saved file name in a browser's download dialog (the header carries the video title, Thai-safe), and a very large video.
- The play/pause button shows **⏸ หยุด / ▶ เล่น**.
- **Verified on screen** (2 real shots with voice-overs): the dialog plays shot 1 with its voice, moves to shot 2 by itself, ends
  paused; the plan text is right. **Not verified:** Safari/iOS autoplay rules, and the gap between shots on a slow connection.
  **Not built:** captions (SRT) from the narration, a single JOINED video file (joining needs ffmpeg: ask first).

## Workflow: idea → draft → cast → scene → shot pictures → (owner presses) clips (built 2026-11-29, realistic profiles first)

A semi-manual pipeline around a draft, meant to be automated later. **Any fal or google profile can start one since PR 5 (every style; only realistic was tried
on real models), and since 2026-12-02 it starts from the single "Draft with AI" dialog (the tick "ทำต่อทีละขั้น (Workflow)") or from a video's own page**; the text
below was written for the first version (realistic only, its own "New workflow" button) and is kept for the steps. Merged by the owner after their review (2026-11-29).
- **Start:** (first version) Videos tab → "New workflow" (realistic profiles only): an idea / topic / synopsis, format (general or film), shots, seconds →
  confirm (a few cents of AI writing) → `POST /videos/draft` (an ordinary video) then `POST /workflows {profileId, videoId, idea}` → the
  page `/profiles/{id}/workflow/{wid}`. Videos made by a workflow show a "Workflow" button in the list and cards.
- **The page** is five numbered steps; the first unfinished one is **current** and its frame has a light running round it
  (`.acmp-flow-step.is-current`, a conic gradient animated with `@property`; steady for `prefers-reduced-motion`). Each paid step asks
  with the price first; nothing runs unless pressed. Everything is saved on the server, so the page can be left and reopened.
  1. **Idea & draft** (done at creation).
  2. **Caster:** `POST /workflows/{id}/propose-cast` (LLM, `scriptwriter/proposals.go`) proposes 1–4 subjects (hero / costar / prop / place,
     name, an English note, an English picture prompt + Thai) that the story needs and the profile does not already have; "make pictures" =
     2 candidates per member via `POST /keyframes` (context `wf:<wid>:cast:<i>`); the owner ticks members and picks one candidate each;
     "add to cast" creates the members on the VIDEO's cast (first version: on the profile; see "The cast belongs to the video") and attaches the chosen picture
     (`POST /profiles/{id}/cast/{castId}/images/existing`, a picture that is already stored); or skip (the profile's own cast is used).
  3. **Scene:** options = the draft's own scene + (optionally) 2 AI-proposed places (`propose-scenes`); 1 picture each (context
     `wf:<wid>:scene:<i>`, the place only); the owner picks one: its text becomes the video's scene (`PUT /videos/{id}/scene`) and its
     picture is kept as the reference of the same place for every shot.
  4. **Shot pictures:** after the price is confirmed, the page works while it is open (a 3 s timer, `PicturesStep.tsx`): each round
     reads the requests, assigns finished pictures to their shots (`PATCH` shot) and asks for what is ready. The order is the pure planner
     `lib/workflowPictures.ts` (smoke test `scripts/workflowPictures.smoke.mjs`): a starting picture per shot made from scene text + shot prompt
     with the scene picture and the cast as references; a shot the draft **chains** (the previous shot has an end prompt) starts from that end
     picture and costs nothing; an end picture is made from its shot's starting picture (`sameCamera`); a failed request is never retried by
     itself (a retry asks again). Requests use contexts `shot:<id>:start|end`, so the per-shot picture dialog shows them too. The approval is
     used up when everything is made or on "pause"; a refusal (the daily limit) pauses it.
  5. **Generate all shots:** the end of the workflow, **waits for the owner**: after the clip price it marks every shot that has a prompt and a
     starting picture OK and queues one attempt each (`POST /videos/{id}/generate`); progress is followed in the video itself.
- **Storage:** table `workflows` (profile, video (UNIQUE, SET NULL), idea, `state jsonb`); the server only stores the state (≤ 64 KB, an
  object) and does the LLM proposals; the screen is the state machine (`WorkflowState` in `lib/types.ts`). `keyframes.context` also allows
  `wf:<uuid>:cast|scene:<n>` and the orphan sweep drops those of a deleted workflow. Deleting a workflow keeps its video and pictures.
- **The cast can be edited before its pictures are made (2026-11-29, owner: the AI proposed a foreign badminton player and there was no way to change it).** Each member card in
  the Caster step has "✎ แก้พรอมต์": its name, its picture prompt in Thai (what the owner edits; say "Thai man, 50, …") with "แปลเป็นอังกฤษ" (`POST /videos/translate`, kind picture; a fraction of a cent),
  the English prompt the picture model gets (editable by hand; refuses Thai letters; Save is blocked while the Thai has changed and the English has not been translated or edited), and the note
  (English, ≤150 chars, refuses Thai letters). Saving changes only the saved proposal; **"สร้างรูปใหม่ (≈ price)" on the card makes new candidates for that ONE member** (asks first; the
  others keep theirs) and "ให้ AI เสนอใหม่" proposes the whole cast again. The proposal prompt now says **people are Thai by default** unless the idea or the channel notes name another origin, and to
  say so in both the picture prompt and the note (`scriptwriter.castSystem`, with a test). Verified in fake mode on a throwaway workflow (edit, translate, save, new pictures for one card only; deleted);
  the rule's effect on a real model is NOT yet seen (a proposal costs cents: the owner can press "ให้ AI เสนอใหม่").
- Existing DBs need `CREATE TABLE workflows …` and its index (see `db/schema.sql`), and the api restarted.
- **Verified** only with the fake model and fake image generator (nothing spent): the whole path on a throwaway realistic profile (draft, cast
  proposed, pictures made and chosen, members added with their pictures, scene options and pictures, a scene chosen and saved on the video, five
  shot pictures with shot 2 starting from shot 1's end picture, the clips queued); unit tests for the proposals' parsing and the planner.
  The test profile was deleted (nothing left in the DB). **Not verified with real models:** the quality of the proposals (does the cast fit the
  story, do the reference pictures look like one person across shots), whether the scene picture and cast references keep the shots consistent,
  the real prices, and the timer on a slow connection. Known limits: the picture step only advances while its page is open (moving it into the
  worker is the step to full automation); the scene and cast pictures are made without an end-to-end review step; a shot that starts from a pasted
  link gets no end picture; non-realistic styles and product videos are not wired.

## Several places in one video, and the Workflow plans them (built 2026-11-29)

Owner's request after the Caster step: a short film may happen in more than one place; the Workflow's AI should propose the places, the owner chooses and edits them.
- **Data:** `video_scenes` (video, position, `name`, `scene` English, `scene_th`, optional `image_id` = a picture of the place; max 8 per video; removed with the video) and
  `video_shots.scene_id` (NULL = the video's own scene `videos.scene`, so every older video works as before). Deleting a place sends its shots back to the video's scene
  (`ON DELETE SET NULL`). `GET /videos/{id}` now also returns `scenes`; a shot has `sceneId`. API (`videos/scenes.go`): `POST /videos/{id}/scenes`, `PUT|DELETE …/scenes/{sceneId}`,
  `PUT /videos/{id}/shot-scenes {assignments:[{shotId, sceneId}]}` ("" = the video's scene; changing a shot's place does NOT clear its OK).
- **Video page:** below the Scene box a "หลายฉาก · More places" panel (add / edit Thai+English / delete a place, `ScenesPanel.tsx`) and, above each shot card, a "ฉากของช็อต N" list when the video has places.
  The picture dialog uses THAT shot's place: its text goes in front of the picture prompt, the place's picture is the first reference (ticked), and "same scene as" lists only shots of the same place (`lib/scenes.ts` `sceneOfShot`).
- **Workflow scene step (rewritten):** `POST /workflows/{id}/plan-scenes` (`scriptwriter/sceneplan.go`; LLM, a few cents, saves nothing) returns 1–4 places and, per shot, which place it happens in (validated: one number per
  shot, every place used, English without Thai letters, Thai twin with Thai; a bad reply is retried once). The screen shows the places as cards (tick the ones to use, ✎ edit with Thai↔English translate, add one by hand,
  make a picture per place or for all, ≈ price asked first), a table "ช็อตไหนอยู่ฉากไหน" (default = the AI's), then "ใช้ N ฉากนี้": one place = the video's scene (as before, its picture kept in `state.scene.imageId`);
  several = one `video_scenes` row each (earlier rows are deleted first) with every shot assigned. State additions: `scene.selected`, `scene.assign`, `scene.seq`, option `name` / `k` (the picture request is
  `wf:<id>:scene:<k>`, `k` < 100, new numbers on every re-plan so no old picture shows under a new place). Older states (`chosen`) still read.
- **Shot pictures follow the shot's place** (`PicturesStep`): text and picture of its own place; one reference slot is kept free when any place has a picture.
- **The Caster no longer proposes places** (`proposalRoles` has no `place`, the prompt says so; a test): the places are this step's job, and a cast "place" would put a second, different picture of the place in every shot. For
  a workflow whose scene step is done, a cast member with the role `place` is left out of the shot pictures.
- Existing DBs need `CREATE TABLE IF NOT EXISTS video_scenes (…)` (see `db/schema.sql`) and `ALTER TABLE video_shots ADD COLUMN IF NOT EXISTS scene_id uuid REFERENCES video_scenes (id) ON DELETE SET NULL;`, api AND worker restarted.
- **Verified** (fake model, nothing spent): unit tests (plan prompt/parser/retry/fake model, scene validation, cast never a place) and, on a throwaway realistic profile against Postgres: the plan (2 places, shots 1–2 / 3–4)
  on screen, "use" saved 2 scene rows and the assignment, the shot pictures of shots 3–4 were requested with the park text and shot 1 with the court text, the video page shows the panel and each shot's list. Test rows deleted.
  **Not verified:** a real model's plan (does it split places sensibly, does it stay at one place for a one-place story), a real scene picture as the reference of a shot, editing a place after pictures exist,
  and the picture dialog's per-place prefix on screen (type-checked and read, not clicked).

**Found on the owner's first real film (2026-11-29) and fixed:** the Workflow's Caster only proposes members the profile lacks, and once it was done the shot pictures carried ONLY those
members plus the style reference, dropping the profile's own lead ("มะลิ"): so "the lead character" had no face and a close-up of her came back as the co-star. Now `pickCastIds` always includes the profile's
lead (after the style reference), and a picture prompt that frames the lead tightly (`isCloseOnLead`: "close framing / close-up … lead character") sends only the lead + style reference. The Caster step also lists who the
profile already has. The same film's shot 2 asked for bottles "on the floor behind her shoulder" in a face close-up and the model put them ON her shoulder: the standing prompt now says a tight frame never lists floor-level
or far-away things, and `promptLint` warns (`picture-closeup-floor`). Not tried on a real model after the fix (the owner re-makes shots 1–2 to see).

## The cast belongs to the video, not the profile (PR 1 of 5, backend only, built 2026-11-29)

Owner's direction: a Profile is an account with an identity and a job (its style, look, narrator voice, tone, channels); it makes MANY different films, so WHO appears is chosen per
film (the video / its Workflow), never fixed on the profile. Found by an audit the same day: the cast hung on the profile everywhere (schema, Caster step, Draft, shot pictures, picture dialog).
Plan, each a small PR from `main`: **1 this one** (data + API), 2 the style frame leaves the Cast (a profile Look), 3 Draft / revise / review / Workflow / `pickCastIds` read the VIDEO's cast,
4 screens (a Cast panel in the video editor with "import from the library"; the profile's Cast tab becomes the library + style), 5 a profile `default_format` (film / product / explainer / general) and Workflow for 3d/2d.
- **Data:** `cast_members.video_id` (nullable, `ON DELETE CASCADE`). `video_id` NULL = the profile's **library** (what existed before, so every old row stays valid); set = that video's own cast. A video
  member keeps `profile_id` too (the video's profile), so `POST /keyframes` (`ListCastMembersByIDs`, by profile) and the picture routes accept it unchanged. Max 8 members per video (`studio.MaxCastMembers`).
- **The profile queries see the library only** (`ListCastMembers`, `ListCastPictures`, `CountCastMembers`, `CreateCastMember` position): Draft, the Workflow and the Cast tab behave exactly as before this PR. Nothing reads the video cast yet (PR 3).
- **API** (`videos/cast.go`): `GET /videos/{id}/cast`, `POST /videos/{id}/cast {role,name,note}`, `PATCH|DELETE /videos/{id}/cast/{castId}` (a member of another video is a 404),
  `POST /videos/{id}/cast/import {castId}` copies a LIBRARY member into the video: same role/name/note and the SAME stored pictures (linked, `CopyCastImages`, in one transaction); removing the copy keeps
  the library's member and picture (`DeleteImageIfUnused` sees the other link). A member of a video is not importable. **Pictures of a video member use the profile's routes**
  (`/profiles/{id}/cast/{castId}/images`, `…/images/existing`, `DELETE …/images/{imageId}`): they only check the member belongs to the profile. Deleting a video removes its cast and, like its shots'
  pictures, the pictures nothing else uses (`ListVideoImageIDs` now includes them).
- Existing DBs need `ALTER TABLE cast_members ADD COLUMN IF NOT EXISTS video_id uuid REFERENCES videos (id) ON DELETE CASCADE; CREATE INDEX IF NOT EXISTS cast_members_video_id_idx ON cast_members (video_id) WHERE video_id IS NOT NULL;`
  and api AND worker restarted (`SELECT *` on `cast_members`).
- **Verified** against a THROWAWAY Postgres database made from `schema.sql` (dropped afterwards; the owner's dev DB was not touched): `TestVideoCastAgainstPostgres` (runs only with `TEST_DATABASE_URL`):
  create goes to one video and the other video and the library do not see it, cross-video update/delete 404, bad role 422, import links the picture, importing a video's member 404, deleting the copy keeps the library's
  picture, the 8-member limit, deleting the video removes its cast; plus table tests for the input. `go test ./...` passes. **Not verified:** a picture request that ticks a video member (by construction the
  same query as before), and the dev DB (the `ALTER` above is not applied yet).

## The style frame is the profile's look, not cast (PR 2 of 5, backend only, built 2026-11-29)

An example frame of the profile's drawing style is identity (like look notes), not who appears in a film. It stays stored as the profile's library member with the role `style` (so a picture request ticks it exactly as before) but now has its own place:
- `GET /profiles/{id}/style-frame` (`{styleFrame: null}` or `{castId, imageId}`), `PUT` (multipart `file`, JPG/PNG up to 4 MB; makes it THE frame and replaces the old one, whose stored picture is removed if nothing else uses it) and `DELETE` (`profiles/style_frame.go`). One frame per profile; a refused file changes nothing.
- **A video's cast never holds one:** `POST /videos/{id}/cast` refuses the role `style` (422) and `/cast/import` refuses a style member (404). The profile's own `/cast` routes still accept `style` so the present Cast tab keeps working until PR 4.
- No schema change: nothing to `ALTER`. Restart the api. Nothing in the screens uses the new route yet (PR 4).
- **Verified** against a THROWAWAY database (dropped): `TestStyleFrameAgainstPostgres` (none → set → replace keeps one member and removes the old picture → a non-picture is refused → delete), and the video cast test now checks the refusals; `go test ./...` passes (the two integration tests run only with `TEST_DATABASE_URL`).

## Screens and AI now use the VIDEO's cast (PRs 3 + 4 of 5, built 2026-11-29)

The owner saw after PRs 1–2 that nothing had moved on screen; this makes the direction real.
- **Backend readers:** Draft, "ให้ AI แก้ช็อตนี้", "ตรวจด้วย AI" and the Workflow's cast proposal read the VIDEO's cast (`castNotes(videoID)`, `ListVideoCastMembers`), not the profile's. `POST /videos/draft` takes `castIds` (library members of the profile; none = a film with no recurring cast): they are told to the writer and copied into the new video (`copyIntoVideo`, `libraryMembers` validates: not a video's member, not the style frame). A video made without a draft starts with an empty cast.
- **Video page:** a "นักแสดงในเรื่องนี้ · Cast of this video" box (the same `CastSection` with `videoId`: add, edit, pictures, remove, and "ดึงจากคลังของช่อง…" to copy a library member in). The picture dialog (`PictureModal` → `KeyframePicker`, `videoId`) offers THAT video's cast plus the profile's style frame (ticked by default like before); without a video (the Generate dialog of a template clip) it still offers the library.
- **Draft box:** the library as tick boxes "ใครอยู่ในเรื่องนี้" (nobody ticked by default). **Workflow:** the Caster adds the chosen members to the VIDEO (`createVideoCastMember`) and has a library import box; shot pictures use the video's cast (`pickCastIds`: its hero is the lead) + the style frame. **The profile's tab is now "คลังตัวละคร · Cast library"** (recurring subjects to import; its text says so).
- **Behaviour change to know:** a profile's library is no longer put into every film by itself: the owner ticks who is in each film (Draft box, Caster import, or the video's Cast box). Existing videos have an EMPTY cast until the owner imports someone (the picture dialog then shows the style frame only).
- No schema change (PR 1's `video_id`); restart api (and worker). **Verified:** `go test ./...`, the integration test against a throwaway DB now also covers `libraryMembers` (a video's member, the style frame and an unknown id are refused), `tsc` clean, eslint shows only errors that were there before (`useWorkflow.ts`, `VideosSection.tsx`, `ShotCard.tsx`). **NOT verified on screen:** the new Cast box, the Draft tick boxes, the Caster import and the picture dialog (the owner's api was not restarted from this branch; checked by type and reading only). PR 5 (profile `default_format`, Workflow for 3d/2d) is not built.

## A profile's main format, and the Workflow for every style (PR 5 of 5, built 2026-11-29)

A profile is an account with a job (kids' 3D clips, satirical realistic short films, minimal Shopee product clips). The identity already held style, look, narrator and tone; this adds the job itself and opens the Workflow to every style.
- **`profiles.default_format`** (`general` default, `film`, `product`, `explainer`: a scriptwriter mode, checked by the API with `scriptwriter.ValidMode`; left out = general): set in the profile form ("งานหลักของช่อง · Main format", fal profiles) and returned as `defaultFormat`. It only decides where the **Draft box** and the **Workflow box** START (the Workflow knows general and film, so product or explainer start as general there); each film still chooses its own format.
- **The Workflow is no longer realistic-only** (`workflows.hasWorkflow`: any known style, fal profiles). Its AI prompts name no style word (the studio adds the style), so one pipeline serves 3d, 2d and realistic; the "New workflow" button shows on every fal profile. **Only realistic was tried on real models**; 3d and 2d (do the cast and scene pictures keep the look, does the Caster's plain-background reference suit a cartoon) are unverified. Product videos are still not wired into the Workflow.
- Existing DBs need `ALTER TABLE profiles ADD COLUMN IF NOT EXISTS default_format text NOT NULL DEFAULT 'general';` BEFORE the api is restarted (`SELECT *` on `profiles`), then restart api AND worker. **Verified:** table tests for the field, an integration test (`TEST_DATABASE_URL`, throwaway DB, dropped) that creates a profile without the field (general), edits it to film, is refused for an unknown value and reads it back from the table; `go test ./...`, `tsc` clean. **Not verified on screen:** the form field, the modal defaults and the button on a 3d/2d profile.

## A shot's picture carries only who it names (built 2026-11-29)

Found on the owner's first Workflow (the 3D bear brushing teeth): shot 1's picture prompt never mentioned the germ, but the picture had one, because the shot pictures sent EVERY cast member of the film as a reference and the image model draws what it is given. Now `castForShot` (`lib/workflowPictures.ts`, used by `PicturesStep`) sends the style frame and the lead always and any other member (co-star, prop) only when that shot's picture prompt names it, in the Thai twin or the English (`isNamedIn`: the whole name, each part of it, and the name without a leading น้อง/พี่/คุณ/เจ้า/ลุง/ป้า/ตัว). A close-up of the lead still sends the lead and the style frame only. Someone the prompt does not name can be ticked in that shot's own picture dialog (it already ticked only the hero and the style frame). Frontend only; no schema change. **Verified:** the smoke test (`scripts/workflowPictures.smoke.mjs`, new cases incl. a Thai name with its title dropped) and `tsc`. **Not verified with real pictures:** a rerun of the bear film; if the scene text itself mentions the germ, it is the scene, not the references. A member named only by a pronoun or a nickname the prompt does not repeat is left out: tick it by hand.

**Lead rule (owner asked, 2026-11-29: a scene may have only supporting characters):** the lead is no longer sent to every shot. It goes when the picture prompt names it ("the lead character" in English, or its name) and also when the prompt names NO other member (an unnamed protagonist is still the lead); it stays out when the shot names only other members (a co-star-only shot gets no lead face). The first sentence of this section ("the lead and the style frame always") is replaced by this. Smoke test cases added.

## Long shots, one camera per shot, and what fal says about multi-shot (built 2026-11-29)

Owner's question: can one long shot hold "bear walks to the sink, looks down startled, leans in, CUT to the germ's point of view"? Answer built into the rules, goal = fewer shots to fix by hand:
- **Draft rules** (`scriptwriter/prompt.go`): a motion prompt is one continuous action told as ordered visible beats, and how many a clip holds follows its length (about 2.5 s a beat: two in 4 to 5 s, three in 6 to 9 s, four in 10 s or more; a longer shot gives each beat room, it is not a reason to cram), ending on a held pose. **A shot is ONE take from ONE camera position:** another view (the other side, a point of view, a detail, a new place) ends the shot and becomes the NEXT shot with its own picture; never "cut to" inside a motion prompt. The reviewer (`review.go`) uses the same scale (a long shot with ordered beats is fine; a cut or second viewpoint inside one shot is a `camera` finding), and `promptLint` warns `motion-cut` on "cut to / switch to / the view changes / point of view / POV". Tests keep the draft and reviewer wording in step.
- **Kling 4.0 `multi_prompt` (read from fal's page 2026-11-29, NOT built, not tried):** `multi_prompt` is a list of `{prompt (required), duration (int, default 5)}`, "the video duration is the sum of the shot durations", `start_image_url` is still the only picture (plus optional `middle_image_urls` up to 8 keyframes and `end_image_url`). The page does NOT say: the maximum number of items, what top-level `duration` does when it is set, whether each item may have its own picture, or how a cut or a new angle is expressed (there is no shot-type field), so whether it makes a REAL cut to a view that is not in the start picture is unknown. **Seedance 2.0 (and Fast) have no multi-shot field** (only an example prompt with "Cut scene to…", not a documented feature). Next step if wanted: a PoC script of one 8 s Kling 4.0 clip with two items from the bear's start picture (about $1.26 at 720p), to see whether it cuts; only then wire `multi_prompt` into `planKling4` (a shot would need an ordered list of beats-with-seconds).

**PoC result, Kling 4.0 `multi_prompt` (owner said go, 2026-11-29; script, not the app; fal request 01a22824-5576-7c21-a542-b6fb7dc3b4ab; expected cost 8 s x $0.157 = $1.256, the real bill NOT looked up yet):** the owner's bear start picture (sleepy bear at the sink, 768x1344 JPEG uploaded to fal's CDN), `duration: 8`, `resolution: "720p"`, no top-level `prompt`, `multi_prompt` = two items of 4 s: (1) "lifts its paw toward the toothbrush holder, freezes with wide startled eyes, then leans forward over the sink… Static camera, no zoom." (2) "Cut to a low camera inside the sink looking straight up: the bear's big furry face leans down over the rim… close to the camera." fal accepted it at once (200), 279 s to render, output **720x1280, 8.04 s**. **It really cuts:** frames of the played clip show the first ~4 s as the start picture's view (the bear startled at the sink), then a HARD CUT to a view from inside the sink looking up (faucet and lamp above, the sink's round rim) and the bear's face leaning down over the rim, wide-eyed, same face and fur as in the picture. So one start picture + a prompt per beat gives a cut to a view that is NOT in the picture, and the bear stayed recognisable. Not judged: how often it holds the character across cuts, whether the 4 s split is honoured exactly (read by eye: the cut came at about 4 s), whether it works for a cut to a place with a different cast member, the real bill, the total `duration` rule (sent as the sum), item limits. **Next if wanted: a shot may carry an ordered list of beats with seconds (sent as `multi_prompt` for Kling 4.0 only) so a "cut to the germ's view" needs no extra shot and no extra picture.**

## Shots told as beats: one clip that cuts between views (Kling 4.0 multi_prompt, built 2026-11-29)

Owner's goal: fix as few shots as possible. After the PoC (above) a shot can be a list of BEATS, each with a prompt and seconds, that ONE clip cuts between from ONE starting picture: "the bear leans over the sink" then "Cut to a low camera inside the sink looking up at its face" needs no second shot and no second picture.
- **Data:** `video_shots.beats` and `generations.beats` (jsonb, `'[]'` = an ordinary shot). A shot's beats are `[{prompt (English), promptTh, seconds}]`; while a shot has beats its `seconds` is their sum and its `prompt` / `promptTh` their texts joined (the server sets both when beats are saved, so lists, the reviewer, checks and the plan file still work). An attempt copies the beats with the style wording added (`[{prompt, seconds}]`, `SetGenerationBeats` after `CreateGeneration`).
- **Limits (cautious: fal does not state them):** two to four beats (`videos.MinBeats/MaxBeats`), each 3 to 15 s, at most 30 s in all; **no end picture** with beats (not tried; the generate call refuses it); only on a model with `VideoModel.MultiPrompt` (Kling 4.0; `GET /studio/pricing` returns `multiPrompt`). Another model refuses a beats shot at generate time (422 `beats`), so switching a video's model back to Kling v3 does not silently lose the cuts. A talking (lip-sync) shot ignores beats.
- **API:** `PATCH /videos/{id}/shots/{shotId}` takes `beats` (left out = unchanged: an older screen that sends only a prompt and seconds cannot put them out of step; `[]` = back to an ordinary shot; a bad list is a 422 on `beats`, nothing saved). The shot DTO always has `beats` (an array). `generate.Request.Beats` makes `planKling4` send `multi_prompt: [{prompt, duration}]`, `duration` = the sum and no top-level `prompt` (the PoC's request shape).
- **Draft:** for a video on a model that can cut, the system prompt gets `multiPromptRules` (not for an explainer: narration sets the length): a shot may come back with `beats` (two to four, a later one starting "Cut to …") instead of `motionPrompt`, only when the story cuts to another view of the same moment; most shots stay ordinary. `parseWith` checks them (English without Thai letters, 3 to 15 s each, at most 30 s, no end picture on that shot; one retry as for any bad draft) and `POST /videos/draft` stores them. Without `MultiPrompt` beats are not read and the standing rule stays: a new view is the next shot.
- **Screen (shot card):** on a video whose model can cut, "✂ แยกเป็นหลายจังหวะ" in the Prompts box turns the motion into beat 1 plus an empty beat 2; `BeatsEditor.tsx` edits each beat (seconds, Thai, "แปลเป็นอังกฤษ" button, English the model gets), add (up to 4), delete (down to 2) and "กลับเป็นคลิปปกติ". The Clip box then shows the total instead of a length box; the price follows the total; Generate is blocked while a beat is empty or has Thai in its English, the model cannot cut, or the shot has an end picture. "ให้ AI แก้ช็อตนี้" still rewrites the pictures only (the beats are edited in their own box).
- Existing DBs need `ALTER TABLE video_shots ADD COLUMN IF NOT EXISTS beats jsonb NOT NULL DEFAULT '[]'; ALTER TABLE generations ADD COLUMN IF NOT EXISTS beats jsonb NOT NULL DEFAULT '[]';` BEFORE the api is restarted, then restart api AND worker.
- **Verified:** unit tests (beat rules, the shot's length and prompt from beats, the Kling 4.0 request body, draft parsing of beats and its refusals, rules offered only to a model that can cut), `TestShotBeatsAgainstPostgres` (throwaway DB, dropped: save, kept when left out, a bad list refused, planned as one 9 s clip priced 9 x 0.157, refused with an end picture and on Kling v3, cleared back to ordinary), the smoke test of `lib/beats.ts`, `go test ./...`, `tsc`. **NOT verified:** the screen (the beats box, the split button, the price line) and a real clip made through the app from saved beats (the PoC was a script), a real Draft that writes beats (does it use them only when the story needs them), the real bill of a beats clip, the item limit and minimum beat length (3 s is a guess), beats with an end picture, a cut to a place with a different cast member.

**Camera in beats, and the reviewer (owner, 2026-11-30: "Draft still gets 'static camera, no zoom', it should conflict"):** the standing rule ends every motion prompt with "Static camera, no zoom.", which after a "Cut to a low camera…" beat contradicts the new position. `multiPromptRules` now says a shot told as beats does NOT end with that one sentence: EVERY beat ends with ONE camera clause about that beat only (beat 1, the picture's view: "Static camera, no zoom."; a cutting beat holds its new position: "Held still at this angle."; never both a move and a hold, never one camera sentence at the end covering all beats). The reviewer would also have flagged every beats shot (the joined text holds "Cut to"): `ReviewShot.Beats` shows such a shot as its beats, `reviewTask` says a "Cut to" opening a later beat is intended and NEVER a `camera` finding, and each beat is judged on its own seconds and its own camera clause. Ordinary shots are unchanged: still "Static camera, no zoom." by default. **Not built, owner has not decided:** a per-video / per-profile camera setting (static / gentle move) so ordinary shots are not always static. Verified: prompt tests (clause wording, the reviewer's text for a beats shot and an ordinary one), `go test ./...`. Not tried on a real model.

## Camera movement is a setting per video, default gentle (built 2026-11-30)

Owner: static camera should be the exception (mostly products), so the default is a gentle move. It is WORDING for the script helper, not a model field: it decides the camera sentence written for each shot.
- **Data:** `videos.camera` ('gentle' default, 'static') and `profiles.default_camera` (what a new video starts on); `studio.CameraGentle/CameraStatic/DefaultCamera/ValidCamera` (`studio/camera.go`). `POST /videos` and `POST /videos/draft` take `camera` (left out = the profile's default; an unknown value is a 422 `camera`, never changed quietly); `PUT /videos/{id}/camera` changes it later (only what the helper writes FROM NOW ON: shots already written keep their sentence). The profile form has "กล้อง · Camera", the Draft, New video and Workflow boxes and the video page have `CameraField`; a **product** Draft starts on static unless the owner picked by hand.
- **Gentle rules** (`scriptwriter.gentleCameraRules`, added to the system prompt only when the video is gentle; Draft, "ให้ AI แก้ช็อตนี้" and the reviewer all get the video's setting): about two shots in three get ONE slow push-in ("Very slow, slight push-in toward the [subject]; nothing else about the camera changes."); "Static camera, no zoom." stays for a shot that chains (it has an end picture: same camera), a wide shot whose action across the frame is the point, a shot of 3 s or less and a closing shot that holds an image. **Only the push-in**: a pull-back, pan, tilt or orbit shows what is not in the starting picture (the model would invent it). Beats (previous section): a beat may use its own push-in instead of "Static camera, no zoom." / "Held still at this angle." when the video is gentle.
- Existing DBs need `ALTER TABLE videos ADD COLUMN IF NOT EXISTS camera text NOT NULL DEFAULT 'gentle'; ALTER TABLE profiles ADD COLUMN IF NOT EXISTS default_camera text NOT NULL DEFAULT 'gentle';` BEFORE the api is restarted, then restart api AND worker. **Existing videos become 'gentle'** (their shots stay as written; only a later "แก้ช็อตนี้" or review reads the setting): switch an old video to static on its page if that is wanted.
- **Verified:** unit tests (the setting, `resolveCamera`, profile validation, the prompts: gentle rules only for a gentle video, none for static or empty, beats text), an integration test on a throwaway DB (create without camera takes the profile's default, an explicit value wins, unknown refused with no video made, PUT changes it, the list carries it), the whole suite with `TEST_DATABASE_URL` set, `tsc`. **NOT verified:** the screens, and whether a real model follows the gentle rules (does it push in on about two shots in three, keep static on chained shots) and whether Kling 4.0 / v3 / Veo / Seedance carry out "Very slow, slight push-in" well and without inventing things at the edges: judge on one real draft.

## The video keeps the topic it was drafted from (built 2026-11-30)

Owner: show the Topic typed in "Draft with AI", read-only. Before, Draft used it to write the shots and kept only the title (the Workflow kept its idea on its own row; the pasted source material is still not kept).
- `videos.topic` (text, '' = made by hand or before this): `POST /videos/draft` stores the trimmed topic with the video (the Workflow's draft too: it sends its idea as the topic); `GET /videos/{id}` returns `topic`; the video page shows it above the model box in a read-only, scrollable box (hidden when empty). Not editable on purpose: changing it would not change the shots.
- Existing DBs need `ALTER TABLE videos ADD COLUMN IF NOT EXISTS topic text NOT NULL DEFAULT '';` BEFORE the api is restarted, then restart api AND worker. Optional, once: videos made by a Workflow can take their idea as the topic: `UPDATE videos v SET topic = w.idea FROM workflows w WHERE w.video_id = v.id AND v.topic = '';` (older plain drafts have no stored topic and stay empty).
- **Verified:** `TestDraftKeepsTheTopicAgainstPostgres` (stub drafter, throwaway DB: the trimmed topic comes back on the draft reply and on GET, a video made by hand has none), the whole suite with `TEST_DATABASE_URL`, `tsc`. **Not verified:** the box on screen.

## PoC of Gemini Omni 1.2 Flash (2026-12-01; scripts, not the app; owner's own Google key, read from the User environment variable `GEMINI_API_KEY`, never printed)

Plan and what is next: `docs/plan-clip-storage-and-gemini-omni.md`. Two paid runs, about **$1.26** in all (cost counted from the `usage` tokens the API returns: video output tokens x $12 per million
plus input tokens at $1.50 per million; the real Google bill was NOT looked up). Tests 3 (audio) and 4 (Thai speech) were not run: the owner heard the sound of test 1 and will do a "realistic person speaking Thai" PoC himself.
- **The call works as the docs say:** `POST https://generativelanguage.googleapis.com/v1beta/interactions`, header `x-goog-api-key`, body `{model: "gemini-omni-1.2-flash", background: true, input: [image parts then a text part],
  response_format: {type: "video", aspect_ratio: "9:16", duration: "10s", resolution: "720p"}}`; images are `{type: "image", data: <base64>, mime_type}` with NO role field (the text says "image 1 is the first frame; images 2-4 are Soju");
  the answer is `{id, status: "in_progress"}`, poll `GET /v1beta/interactions/{id}` until `completed`; the video is base64 in `steps[].content[]` (item `type: "video"`, `data`); `usage` has `output_tokens_by_modality` (video tokens: **5,792 per second at 720p**, as the docs said) so the app can record its own cost without a billing lookup.
  **Render time 41-43 s** for 8-10 s clips (Kling 4.0 took 200-280 s). A 10 s 720p clip is about 2.9 MB.
- **Test 1, a character that enters mid-clip (Soju shot 2):** start picture = the under-the-table view with NO cat + 3 pictures of Soju as references, 10 s, 9:16. **Owner's verdict: the cat is right (same cat as the references), it jumps down as asked.** The
  light CHANGED when the clip cut to the front door, although the prompt said one continuous shot (the model made its own cut). Audio: sound of the environment, no music (even though the prompt said "No music" only: the sound itself cannot be switched off).
  $0.70 (57,920 video tokens). This is the problem that Kling cannot solve (it has only the start picture): Omni's reference pictures solve it.
- **Test 2, a cut inside one clip written as timecodes** (`[0-4s] ... [4-8s] Hard cut to a low camera inside the sink ...`, the bear start picture): **owner's verdict: the cut is real, the bear is the same bear, the timing is right.** Cutting is about as good as Kling 4.0
  `multi_prompt` (2026-11-29), but **Omni shows emotion in the face better**. 8 s, $0.56 (46,336 tokens).
- **Size of the output, bill, SynthID:** the real pixel size was not measured (9:16 was asked); the SynthID mark is stated by the docs for every clip; the Google bill was not read.
- **The owner's OWN PoC, a Thai product review in ONE clip (2026-12-01, by hand in Google AI Studio with `gemini-omni-1.2-flash`, so the same model and account the app would call; not run by the assistant, the clip was not seen by the assistant):**
  a prompt of three timed shots (0-3 s hook: a woman films a selfie at a riverside cafe and holds up a purple TYESO thermos bottle; 3-7 s she turns the bottle to show the push-open lid, the silver band and the logo; 7-10 s she smiles and puts the bottle on a wooden table), a Thai line in each
  shot (24 words in all, including a price said in words), and a reference picture of the product. **Owner's verdict: satisfying, the cuts are good, the bottle does not change, the face does not change, the Thai speech works.** This is the first evidence that **Omni can make a whole product review
  (cuts + product consistency + Thai speech + lip-sync) in one 10 s clip, about $0.70**, which would change the earlier decision to shelve product videos (the Meta AI app is free but has no API; this has one). Not judged: the pronunciation of the price and numbers, whether the printed logo/text stays exact, whether the real product is shown truthfully (an advertising rule), whether the same quality comes back on the next tries (one sample), and the cost on the real bill.
- **Decision input:** Omni is worth building as a model (P3 in the plan): cheaper than Kling 4.0 ($0.07/s against $0.157/s), much faster, takes reference pictures of the characters, cuts inside one clip with timecodes, better faces/emotion.
  **Still unknown:** Thai speech (the owner's own PoC), whether the unwanted cut/lighting change of test 1 can be prevented by the prompt ("same lighting, same room, no cuts"), how often it holds the character over several clips, the real bill, rate limits.

## Stored clips: a copy of each finished clip, with an expiry (built 2026-12-01, P1 of the Omni plan)

The worker downloads a finished clip while fal's link still lives and keeps a copy on disk (`internal/clipstore`, behind the small `Store` interface; `DiskStore` is the only implementation).
- **The owner chooses the folder:** Settings -> **Storage** ("Folder for clips", a full path on the machine that runs api + worker, e.g. `D:Clips`; saving a folder that cannot be created or written is refused at once). Order: the setting `clipStoreDir`, else env `CLIP_STORE_DIR`, else `./data/clips` (git-ignored). Read fresh on every clip: **no restart to change it**. Each clip records its own ABSOLUTE path (`generations.stored_path`), so moving the setting never loses an earlier clip; old files stay where they are until they expire (move them by hand if wanted).
- **Expiry:** `clipRetentionDays` (Settings -> Storage, empty = 30, 1-365) applies to clips stored from then on; `POST /generations/{id}/keep {days}` renews (the shot card and the Generations row have "ต่ออายุ"). The worker deletes files past their time at start and every 6 h (`generations.ExpireStoredClips`): the file goes, `stored_path` is cleared, `stored_until` stays (so the screen says "ไฟล์ที่เก็บไว้หมดอายุแล้ว") and the row, prompt, cost and the provider link stay.
- **Serving:** `GET /generations/{id}/video` (session cookie, Range supported): 404 never stored, **410** expired or file missing. The attempt/generation JSON has `storedUrl` (only while it exists), `storedUntil`, `storedExpired`; the screen plays `clipSrc(attempt)` = the stored copy, else fal's link (shot card, Compare takes, Play-all, Generations). The zip export reads the stored file first. Deleting a clip deletes its file.
- A failed copy is only logged: the clip stays a success with its fal link. Limit 300 MB a clip. Clip links for the editor ("Copy all links", plan.txt) still list fal's link.
- **Existing DBs need** `ALTER TABLE generations ADD COLUMN IF NOT EXISTS stored_path text NOT NULL DEFAULT '', ADD COLUMN IF NOT EXISTS stored_until timestamptz;` BEFORE api and worker are restarted (`SELECT *`). Clips made before this are not stored.
- **Verified:** `internal/clipstore` unit tests (put/open/delete, bad names, size cap, folder from the setting, days); `TestStoredClipAgainstPostgres` (throwaway DB, dropped: copy into the folder chosen in the settings table, serve + Range 206, DTO, renew, a bad days value 422, expiry job + 410 + not renewable, never stored 404, delete removes the file); `go test ./...`, `tsc`. **NOT verified:** the Storage tab and the note on the shot card on screen, a real fal clip being copied (the test used a local server), Windows paths with spaces, no backup/quota of the folder (later: show its size).

## Gemini Omni 1.2 Flash as a video model (built 2026-12-01, P3a + the spoken line of P3b; not yet run through the app with real money)

Owner's call: trust the prompt of his own PoC (a 10 s Thai UGC product review, 3 timed shots, a Thai line per shot, one product picture) and connect the model instead of a second PoC.
- **Key:** Settings -> Keys -> "Google (Gemini) API key" (`geminiApiKey`, entered in the app, read fresh on every clip, never in chat).
- **Registry (`studio/models.go`):** `gemini-omni-1.2` "Gemini Omni 1.2 Flash (720p)", wire `omni`, 3-15 s (default 10), $0.07/s (estimate: 5,792 tokens/s x $12/M; the Google bill is NOT read yet), 9:16 or 16:9 only, sound fixed on, `MultiPrompt` (beats), no end picture, new fields `Google` (not on fal: no fal price check, no fal request id), `ReferenceImages` 5, `SpokenLines`. `GET /studio/pricing` returns `google`, `referenceImages`, `spokenLines`. (Since the Generator restructure below, a google profile's clips are stored with `provider = 'google'`, and the limit and dashboard count both.)
- **Generator (`generate/gemini_omni.go`):** `POST /v1beta/interactions` (`background: true`, `input` = first frame, reference pictures, ONE text part; `response_format {type video, aspect_ratio, duration "Ns", resolution}`), polls every 5 s up to 20 min, the video arrives as base64 -> `Result.Data`. Errors are plain sentences (429 = too many requests or prepaid balance used up, 403 = check the key, a text-only answer = what Google said). Cost = video output tokens x $12/M + input tokens x $1.50/M from `usage` (read loosely; falls back to seconds x 5,792), saved in `generations.cost_usd` (no fal billing lookup).
- **The prompt it writes (`OmniPrompt`):** "Image 1 is the first frame of the clip. Images 2-4 show "Name", the lead character (note). Image 5 shows ... Keep each of them looking exactly like its picture(s)." then, for a shot told as beats, timecodes: `[0-3s] <beat> The person says in Thai: "<line>"` / `[3-7s] ...` and "Hard cut between the timed parts; no cut inside a part."; for an ordinary shot the prompt and the shot's narration as the spoken line. The wording of the spoken-line sentence is my guess shaped on the owner's storyboard (he pasted it as Thai shots with ภาพ / บทพูด); if Omni reads it badly, change `OmniPrompt` only.
- **Reference pictures (`generations/omni.go`):** the pictures of the VIDEO's cast (lead first, then others, then props; up to 3 per member, 5 in all; the style frame is not sent). Which members are in THIS shot is now `video_shots.cast_ids` (see "Who is in each shot decides the pictures"; NULL = everyone, so keep a video's cast small). **A catalog product is linked to a video (`videos.product_id`, see "the review format … a product linked to a video") and its first 2 pictures go as references; the old way (a "prop" in the cast) still works.**
- **Spoken lines:** a beat has `say` (Thai, <= 200 characters, no digits: write numbers in Thai words, e.g. ร้อยเจ็ดสิบสี่บาท; Latin brand names are allowed); the beats editor shows a "🗣 พูด" box only on a model with `spokenLines`. A shot without beats speaks its narration (`narration_th`) on Omni.
- **Result storage:** there is no fal link. The runner keeps the bytes in the clip store (see "Stored clips"), sets `output` to the route `/generations/{id}/video` and `stored_until`; if they cannot be kept the attempt is marked failed (the money is spent: the log says so). `clipSrc` plays it. After expiry the clip is gone for good (there is no provider link to fall back to).
- **Verified:** unit tests (the prompt, a fake Google: request body and polling, errors, cost shapes, spoken-line rules) and `TestOmniClipAgainstPostgres` (throwaway DB, dropped): the Runner sends the first frame, the cast picture and the timecoded prompt with the Thai line to a FAKE Google, keeps the bytes, and the row ends succeeded with route output, stored copy and cost (its provider was 'fal' when this was written; since the Generator restructure it is 'google'). `go test ./...`, `tsc`. **NOT verified:** a real call (the exact JSON of `usage`, the field names `steps[].content[]` were taken from the PoC script), the screen, a clip made through the app, the real bill.

- **Settings are grouped by provider (2026-12-01):** tabs **fal.ai** (API key, billing key), **Google** (Gemini key, optional balance), AI models, Spending, Storage, Voice.
- **Credits in the menu bar:** one framed pill with **fal** (as before) and **Gemini** (shown once a Google key is saved). Google has no known balance API, so Gemini shows the balance the owner TYPES in Settings -> Google minus what the app recorded spending on Gemini clips after it was typed (`GET /credits/gemini`, settings `geminiBalanceUsd`, `geminiBalanceAt` stamped by the server; marked ~ as an estimate); with no balance typed it shows "ใช้ $X" (recorded spend). Not seen on screen yet; `TestGeminiCreditAgainstPostgres` covers the arithmetic.

## The Generator decides the video models: text, fal, google (PR 1 of the restructure, built 2026-12-01)

Gemini works differently from fal (its own key and bill, clips come back as bytes, reference pictures, spoken lines), so a profile now names its generator and the video model follows it. **The fal generator is frozen: its code paths, models and request shapes did not change** (`TestFalModelsAreFrozen` lists the six fal models in order).
- **Providers:** `generate.Providers()` = text, fal, **google**; `generate.MakesVideo(p)` (fal or google) replaces the old "is fal" gates in videos, workflows and picture requests (pictures for a google profile are still made by fal's image models: a fal key is needed). Clips made from a PROMPT TEMPLATE (`POST /generations`) stay fal-only: a google profile generates text there.
- **Registry:** `VideoModel.Provider` (`studio.ProviderFal` when empty, `ProviderGoogle` for Gemini Omni; replaces the `Google` flag), `studio.ModelsFor(provider)`, `FirstModelFor`, `ModelProviderProblem`. `GET /studio/pricing` returns `provider` per model.
- **A model must belong to the profile's generator:** creating or editing a profile (a google profile with no model starts on Gemini Omni; fal starts on Kling v3; text accepts any because it only stores one), creating or drafting a video, and changing a video's model all answer 422 `videoModel` for a model of the other generator. Omni under a fal profile is no longer possible to pick; a video that already had it (none in real use) still runs.
- **Money:** an Omni attempt keeps `generations.provider = 'google'` (it was forced to 'fal' before); the daily limit and the dashboard queries now count `provider IN ('fal', 'google')`.
- **Screens:** Profile form: Generator (Text / fal.ai video / Google video) then the Video model list of THAT generator (changing the generator resets the model to its first); `VideoModelField` (New video, Draft, Workflow, the video page) lists the models of the chosen model's generator. Explainer, 3d/2d styles and every other option stay as they were (to be reviewed in PR 2: sound, narrator voice and the end-picture box are still shown for google profiles).
- **Verified:** unit tests (frozen fal list, one google model, provider rules), `TestGoogleGeneratorAgainstPostgres` (throwaway DB, dropped: create google/fal profiles with and without a model, both mismatches refused, switching a profile), `TestOmniClipAgainstPostgres` (now a google profile; the limit sees the clip), `go test ./...`, `tsc`. **NOT verified:** the Profile form on screen, a real google profile end to end.
- **PR 2 (2026-12-01): what Omni does not use is hidden by the MODEL's capability, not the generator's name.** Profile form: a model that speaks inside the clip (`modelSpeaks`, mirrors `SpokenLines`) shows no narrator voice and no default-sound switch (a note says why). Shot card: no End picture column when the model has no end picture (`endPicture` from pricing), the narration box becomes "บทพูด · Spoken line" with no voice-over buttons or player, no talking-shot switch (`lipsyncModels` not passed). Backend: `POST …/voice` and `PUT …/lipsync` answer 422 for such a video; its attempts are `talking: true` (`playsOwnSound`: a lip-sync model OR a model with `SpokenLines`), so Play-all and the zip plan use the clip's own sound and never lay a voice-over over it. Explainer, 3d/2d and the rest are unchanged. Not seen on screen.
- **PR 3 (2026-12-01): the review format, handheld camera and a product linked to a video** (closes gaps 1-3 of the audit below).
  - **Draft format "รีวิว · Review (UGC)"** (`scriptwriter.ModeReview`; shown only for a model whose people speak, i.e. `SpokenLines`; also a profile `default_format`): ONE shot, whatever "shots" the request says, told as 2-4 timed beats that add up to the seconds asked for (at most the model's longest length, 15 s on Omni); each beat has `motionPrompt` + Thai twin + `say`, the Thai line spoken in it. `reviewRules` (modes.go): hook, show/turn the product (the product MAY be turned to show the lid, band and logo: the model gets its real pictures), close with the catalog price; claims only from the owner's note; the price only as the catalog `price_thb`, said in Thai words. Enforced by the parser (`sayProblem`: not empty, <= 200 characters, has Thai letters, no digits or symbols; no beats = refused; total over the model's maximum = refused; one retry as for any draft). The brief gives the product's price (`ProductNote.PriceTHB`). The Kling "Cut to" beat rules are NOT added to a review. Requires a product (like the Product format) and a speaking model (422 `mode` otherwise).
  - **Camera `handheld`** (`studio.CameraHandheld`; Camera field now has three options; a review starts on it unless the owner chose): `handheldCameraRules` replaces the static/push-in sentence with "Handheld phone footage, slight natural shake; nothing else about the camera changes." for every shot.
  - **Product linked to a video** (`videos.product_id`, set by a Product or Review draft, or by `PUT /videos/{id}/product {productId}`, "" = unlink; the video page has a product box for a model that takes reference pictures): `omniReferences` sends the product's first 2 pictures right after the lead character and before co-stars and props (label "<name>", the product), so the product no longer has to be added to the cast by hand. The beats' `say` is stored with the beats (`video_shots.beats` jsonb: no schema change).
  - **Existing DBs need** `ALTER TABLE videos ADD COLUMN IF NOT EXISTS product_id uuid REFERENCES products (id) ON DELETE SET NULL;` BEFORE the api is restarted (`SELECT *`), then restart api AND worker.
  - **Verified:** parser/prompt/rules unit tests (a good review, six refusals, handheld and review rules reach the model, no Kling beats rules, the brief needs one shot and a product, the fake model), `TestReviewDraftAgainstPostgres` (throwaway DB, dropped: 3 shots asked -> ONE, handheld, MaxSeconds 15, catalog price given to the writer, product linked, beats and `say` stored, link/unlink, unknown product 422, a review on a fal profile 422), `TestOmniClipAgainstPostgres` (the product picture goes second, before the cast prop), `go test ./...`, `tsc`. **NOT verified:** a real review draft from a real model (does it keep to the rules and write natural Thai lines that fit their beats), the screens, a real Omni clip from such a draft, and the exact wording of the spoken-line sentence in `OmniPrompt`.
  - **Workflow for a review (2026-12-01, owner: "add cast, add product, make the start picture myself" was the gap):** "New workflow" has a third format **รีวิวสินค้า · Review (UGC)** (only on a model whose people speak): pick a product, the draft is the review draft above (one shot, beats with lines, camera handheld), the product is linked to the video, and the workflow state keeps `format: "review"` (set by the screen right after `POST /workflows`; saved with `PUT /workflows/{id}/state`). The page then has **4 steps**: 1 draft, 2 **คนรีวิว · Reviewer** (`propose-cast?format=review` asks the LLM for EXACTLY ONE hero, a believable everyday Thai person unless said otherwise, never a prop or the product; the library import and skip stay), the scene step is **not shown** (the draft's own place is used), 3 **the first frame** (the usual picture step, one picture: it gets the video's product pictures, the first 2, as `productPictureIds` next to the reviewer, so the bottle in the frame is the real one) and 4 **generate** (priced from the model; the credit named is Google's for Omni). Nothing else in the Workflow changed (general and film are as before).
  - **Verified:** unit tests (the review cast prompt asks for exactly one and the ordinary one is unchanged; `parseCast` keeps one), `TestReviewWorkflowAgainstPostgres` (throwaway DB, dropped: a workflow on a google profile, the review format kept in the state, `?format=review` gives the proposer Review + Max 1 and no flag stays ordinary), `go test ./...`, `tsc`, eslint (no new problem). **NOT verified:** the screens (the modal, the 4-step page), a real reviewer proposal, a real first-frame picture with the product's pictures (how well the model keeps the bottle: the owner's own eyes), the two-shot or longer review (a review is one shot).
  - **Status (2026-12-01, owner): Draft with AI (Review) and the Workflow (Review) are usable as they are.** What is left below is an IMPROVEMENT BACKLOG, to pick up only if it proves needed: it is not blocking.
  - **Caster step of a review (owner's tries, 2026-12-01):** the cast already in the film is shown as tags with a thumbnail (first picture) and a ✕ (removes it from THIS film only, the library stays); "＋ ดึงจากคลังของช่อง" opens a dialog of cards (picture, name, role), several can be picked at once, one already in the film (same name and role) is greyed; the AI button has a ✨ and a gradient; the "skip" buttons now say "ไม่ต้องสร้างเพิ่ม / ใช้ Cast ที่มีอยู่" (it uses the film's own cast, the lead still goes into every picture). Screens not clicked through by the assistant.
  - **Single take, and beat limits per model (owner's try with Soju and a bag of toys on Omni, 2026-12-01: he had to set shots = 1 and 15 s by hand, and beats were capped at 4):**
    (1) `studio.VideoModel.MaxBeats` / `MinBeatSeconds` (0 = the cautious defaults 4 beats / 3 s, which are Kling 4.0's guess; **Gemini Omni 8 beats / 2 s**, also a guess: only 2–4 beats were ever tried on it; change the two numbers in `models.go` to move the limit); `VideoModel.BeatLimits()`; `GET /studio/pricing` returns `maxBeats` / `minBeatSeconds`.
    `videos.normalizeBeats` only checks the widest limits any model has (8 / 2 s), the model's own limits are checked by `beatsFitModel` when a shot is saved (`PATCH`) and when its clip is queued (422 `beats`); the beat editor, "split into beats" and the shot's Generate check read the model's limits (`lib/beats.ts` `beatRulesFor`), the writer's prompts are filled with them (`beatLimitsIn`: the ordinary beats rules say "two to N").
    (2) **Draft format "คลิปเดียวยาว · Single take"** (`scriptwriter.ModeSingleTake`, `singletake`): for a model that can cut inside a clip (`MultiPrompt`: Omni, Kling 4.0; 422 `mode` otherwise). ONE shot, whatever "shots" says; the clip is as long as the model's longest length unless a length is asked (15 s on Omni); told as timed beats (hook, turn, payoff), a later beat that changes the view starts "Hard cut to", a character may enter later, picture prompt = the FIRST FRAME only, no end picture. A Thai line (`say`) per beat is OPTIONAL and only read for a model that speaks (`Brief.Speaks`); the same `sayProblem` rules apply when there is one. The cast of the video and its reference pictures are used as in any Omni clip.
    (3) **New workflow has the same format** (state `format: "singletake"`): steps = draft, Caster (the ordinary one, not "exactly one reviewer"), first frame, generate; no scene step.
    **Verified:** unit tests (parser limits per model, lines optional and only for speaking models, prompts carry the limits, the fake model), `TestSingleTakeAgainstPostgres` (throwaway DB, dropped: 4 shots asked becomes ONE of 15 s, the writer gets Omni's limits, 8 beats of 2 s saved and 9 refused, Kling v3 refused), `go test ./...` with `TEST_DATABASE_URL`, `tsc`; eslint shows only the 6 errors that were there. **NOT verified:** a real model writing a single take (does it use 5–8 beats sensibly, keep the room and light), whether Omni really cuts on 2 s parts, the screens, and the per-model limits themselves.
  - **P4 and the Explainer on Gemini Omni (built 2026-12-01).**
    (1) **Who is in each shot:** `video_shots.cast_ids uuid[]` (NULL = the whole cast of the video, as before; `{}` = nobody; ids of the VIDEO's own cast members). `PUT /videos/{id}/shots/{shotId}/cast {castIds: [...] | null}` (a member that is not in this video's cast is a 422; it never touches the approval); the shot DTO has `castIds`; removing a cast member takes its id out of every shot's list. **Omni sends only the named members' pictures** (`generations/omni.go` `inShot`; the video's product still goes). On a model with reference pictures the shot list has a "ใครอยู่ในช็อต N" picker (ทุกคน / เลือกเอง + ticks, `ShotCastPicker.tsx`) above the shot card.
    (2) **Draft:** for such a model (`Brief.Refs`) with a cast, the writer is told (`castShotRules`) to give each shot `"cast"`: the names of who appears at any moment, spelled as in the CAST list, and that a character with reference pictures may ENTER the clip later (the starting picture need not show them); `knownNames` keeps only real names (a stranger is dropped, never guessed; a reply without `cast` keeps the whole cast) and the handler stores the ids of the video's copies. **The reviewer** ("ตรวจด้วย AI") gets `refsReviewNote` for such a video: a character missing from the starting picture but entering later is not a finding.
    (3) **Explainer on Omni:** allowed. `videos.voiceover` (set by a Draft in the Explainer format on a model whose people speak) makes Omni read the shot's narration as an UNSEEN NARRATOR'S voice-over ("An unseen narrator reads this in Thai as a calm voice-over; no person on screen speaks…"), not as a person's line (`generate.Request.Voiceover`, `OmniPrompt`). The shot card calls it "บทพากย์ในคลิป · Voice-over"; there is still no separate TTS voice-over for such a video, and Play-all uses the clip's own sound. The narration length rules are unchanged (the 11 characters/second guess is the same; Omni's real speech speed is NOT measured).
    Existing DBs need `ALTER TABLE video_shots ADD COLUMN IF NOT EXISTS cast_ids uuid[]; ALTER TABLE videos ADD COLUMN IF NOT EXISTS voiceover boolean NOT NULL DEFAULT false;` BEFORE the api is restarted, then restart api AND worker.
    **Verified:** unit tests (`knownNames`, the rule only for reference models with a cast, parsing keeps known names, `OmniPrompt` voice-over vs person) and `TestShotCastAgainstPostgres` (throwaway DB, dropped: an explainer draft on Omni stores the writer's names as the video's own ids, `[]` stays a list, PUT with null / a list / a library member refused, deleting a member empties it from the shot, `voiceover` is true), `go test ./...`, `tsc`. **NOT verified:** a real model naming the cast sensibly, a real Omni clip with only the shot's members (does leaving someone out stop them appearing), whether Omni reads a narration as an off-screen voice without drawing a speaking person, its real speaking speed, the new picker on screen.
  - **Beats in every shot (built 2026-12-01; owner: "film + split into beats", "explainer + split into beats", so fewer start pictures are paid for).** A draft option `beatShots` (`POST /videos/draft`; a checkbox "แบ่งแต่ละช็อตเป็นหลายจังหวะ" in the Draft box and the New workflow box, shown for a model that cuts inside a clip: Omni, Kling 4.0, and for the formats that are not one clip already: general, product, film, explainer). It is refused with 422 `beatShots` on another model and ignored by review / single take (beats already). The writer is told (`beatShotsRules`, after `multiPromptRules`) that EVERY shot has two to the model's limit of beats adding up to the shot length asked for, that a new view is a later beat ("Hard cut to …") and only a new place or time needs a new shot, and that the picture prompt is the FIRST view only; the parser refuses a shot without beats (one retry as usual) and an empty `endPicturePrompt` is forced. **Explainer + beats:** the narration still sets the shot's length (`beatTarget`: the length its narration needs, raised to what the beats' minimum needs, rounded up to a length the model takes) and `fitBeats` rescales the writer's beat seconds to it (proportions kept, every beat at the model's minimum); the narration is read over the WHOLE shot (on Omni by the unseen narrator: `OmniPrompt` writes the timed beats and then the voice-over sentence; before, a shot with beats dropped the narration). The fake model (`AI_FAKE_FAL=1`) answers three beats per shot when asked. Existing DBs need nothing.
    **Verified:** unit tests (`fitBeats` totals and minimums, `beatTarget`, the parser refuses a shot without beats and rescales an explainer's beats to its narration, the rules appear only when asked, `OmniPrompt` with beats + voice-over), `TestBeatShotsAgainstPostgres` (throwaway DB: shots stored as beats, off by default, ignored by single take, Kling v3 refused), `go test ./...`, `tsc`. **NOT verified:** a real model writing beats in every shot (does it still start new shots only for new places, are the beats sensible), whether Omni reads a narration over several timed parts without a person speaking, the screens.
  - **Still open from the audit:** the reviewer ("ตรวจด้วย AI") learning spoken lines (digits, claims, a price that must match the catalog). `cast_ids` and the Explainer on Omni are built (above); **owner (2026-12-01): the Omni voice-over of an Explainer works well.** **The Workflow has the Explainer format too (2026-12-01):** New workflow offers it like Draft (the seconds box is the longest shot); the draft call is the same one, so the narration, the voice-over flag and the beats option behave as in Draft. Frontend only (`WorkflowModal.tsx`); not clicked through on screen.

### Audit: can Draft with AI and the Workflow make the owner's product-review prompt? (2026-12-01)
What the prompt needs: ONE 10 s clip, 3 timed parts with a hard cut, a handheld selfie look, a Thai spoken line per part (the last holds the price in words), the real product from a reference picture, the first frame (woman holding the purple bottle at a cafe).
- **Works by hand now (video on the Omni model):** one shot, "split into beats" (3 beats of 3/4/3 s), a line in each beat, the product as a cast prop with its pictures, a first-frame picture (made with the picture dialog from the product pictures, or uploaded). The generator turns that into the owner's shape.
- **Draft with AI, Product format: does NOT produce it.** Its product rules contradict the prompt: "benefit through ACTION, never a spoken claim", "no label/logo close-up, no hands turning the product" (the prompt turns it to show the lid, band and logo), "last shot a calm static product shot", one person walking in everyday moments, several shots each needing its own picture. It never writes `say` (the beats parser does not know it), never gets the price (the catalog has it), writes beats only for a "Cut to another view" (not three timed parts of one selfie), allows beats up to 30 s (Omni takes 15), and forces a camera sentence ("Static camera, no zoom." or a push-in) where the prompt wants a shaky handheld.
- **Workflow: does NOT cover it.** Product videos are not wired (known); its Caster invents AI cast pictures instead of using the product's real ones, and it makes a picture per shot.
- **Gaps to close, in the order I would do them (each small):** (1) a Draft format "Review / UGC" for a model with `spokenLines`: ONE shot, 2-4 beats, a `say` per beat (Thai, numbers in words, only claims from the product note and the catalog price), seconds <= the model's limit, handheld/selfie wording, no "static camera" rule; (2) link a catalog product to a video (`videos.product_id`) so its labelled pictures go as references without a cast prop and Draft is given name, note and price; (3) a camera setting `handheld`; (4) `video_shots.cast_ids` (who is in the shot); (5) the Workflow's product path (skip the Caster, use the product's pictures, make only the first-frame picture); (6) reviewer ("ตรวจด้วย AI") rules for spoken lines (digits, claims, a price said aloud must match the catalog).

## Profile screens: home of big buttons, compact inner pages, cast to library (built 2026-12-01)

- **Profile page:** its home (no `?tab=`) is five huge gradient buttons (Videos, Generations, Prompt templates, Cast library, Channels); each opens an inner page (`?tab=<key>`) with a "← กลับ" button and one more breadcrumb step (Profiles > name > Videos). The home has the same "← กลับ", back to the list of profiles (2026-12-03). **Every "← กลับ" sits ABOVE the breadcrumb** (profile home, inner pages, an open video, the Workflow page); on an open video it goes back to the Videos list (`?tab=videos`) and the breadcrumb's "Videos" is a link; the old "← All videos" link in the video editor is gone. Inner pages show a compact header (`ProfileSlate compact`: colour bar, name, three badges, ⓘ popover for niche/updated/notes, Edit). **Delete profile lives at the bottom of the Edit dialog.** Old `?tab=` links still work; a link without `?tab=` now shows the home, not Videos. The Workflow page's breadcrumb is Profiles > name > Videos > Workflow.
- **Cast of a video <-> the profile's library:** `POST /videos/{id}/cast/{castId}/to-library` copies a member made in a video into the library (pictures linked; 409 if the library already has the same role + name, 422 over 8). Importing a library member into a video also returns 409 for a duplicate (same role + name). The Cast box shows "เก็บเข้าคลัง" / "อยู่ในคลังแล้ว" and greys library members already in the film. No schema change.
- **Lists:** Layout (List | Cards) and Size (Default | Small) are separate choices on Profiles and on a profile's Videos (keys `acmp.profiles.size` / `acmp.videos.size`; default Cards + Small). A video card: click opens it, "▶ เล่นวิดีโอ" plays all shots (`PlayAllModal`), no Open/Delete buttons (delete inside the video). "New profile" is in the toolbar. "New workflow" has the AI gradient.
- **Verified:** `go build`, `tsc`; **not** clicked through on screen, no Go test for the new endpoint.

## A call name for each cast member (built 2026-12-02)

Owner: two characters of the same kind (two sisters) cannot be told apart by "the lead character" and "another character", so every cast member may carry its own **call name**: the English words all the English prompts use for it ("the older sister").
- **`cast_members.call_name`** (text, '' = none; existing DBs: `ALTER TABLE cast_members ADD COLUMN IF NOT EXISTS call_name text NOT NULL DEFAULT '';` BEFORE the api is restarted, then restart api AND worker; applied to the dev DB). English only (Thai letters, quotation marks, a backslash, a line break and more than 60 characters are a 422 on `callName`: `studio.CallNameProblem`), and **unique within one cast** (a library, or one video's cast; case and end spaces ignored; two members with none never clash): create/update answer 422 `callName`, import into a video and "save to the library" answer 409 when the words are taken in the target. The call name is copied with the member (import, to-library, Draft's library ticks).
- **Who reads it:** the writer (`scriptwriter.CastNote.Call`: the CAST list shows `| call name in the English fields: "…"`, and `castRules` says a member with a call name is ALWAYS written with exactly those words, in picture AND motion prompts; a member without one is written as before), the picture step (`studio.CastRef.Call`, `studio.MemberPhrase`: `Picture 2 is "ดอกไม้", the younger sister (note).` instead of the role's words), Omni's reference labels (`omniLabel`), the cast assigner (told to match by call names) and the screens (`memberNamedIn` counts the call name as naming the member, so a shot's picture carries only the sister the prompt names).
- **Screen:** the cast form (video's cast and library) has "คำเรียกในพรอมต์ · Call name (optional)" with a pattern check; the member's card shows it as a tag.
- **NOT built:** no automatic call name for a member made by hand. (The Workflow's Caster proposes them since 2026-12-04: see "The Caster proposes call names and takes real photos".)
- **Verified:** unit tests (the check, `MemberPhrase`, the picture prompt, the writer's prompt, Omni's label), `TestCastCallNameAgainstPostgres` and `TestLibraryCallNameAgainstPostgres` (throwaway DB, dropped), the picture-planner smoke test (two sisters told apart), `go test ./...`, `tsc`; the form and its Thai-letter message on screen. **NOT verified with a real model:** that a writer given two similar characters keeps the two call names apart and that the picture model draws the right sister from them.

## Who is in each shot decides the pictures, for every model (built 2026-12-02)

Found on the Voyager explainer: a prop (the caster spacecraft) was left out of the shot pictures because the code looked for its Thai NAME in the English picture prompt ("spacecraft"), and the picture dialog ticked only the hero. Other systems (see the research of 2026-12-02: LTX Studio `@Elements`, the "Lights, Camera, Consistency" paper's per-scene character list, MicroDrama AI) bind assets to shots as DATA, not by searching text. So `video_shots.cast_ids` (the list "ใครอยู่ในช็อต N" edits; NULL = not set) is now the one source for every model:
- **Pictures read it.** The Workflow's shot pictures (`PicturesStep`) send the shot's own list (plus the style frame) when it is set, and only fall back to `castForShot` (name / note-noun guess) when it is NULL. The picture dialog (`KeyframePicker` prop `shotCastIds`, threaded from `VideoEditor` through `PictureModal`) ticks exactly the shot's list when set; NULL keeps the old default (hero, style frame, members the prompt names).
- **The picker "ใครอยู่ในช็อต" shows for every model with a cast** (before: only models with reference pictures); "ทุกคน" is now "อัตโนมัติ" (NULL).
- **Draft writes the list for every model** (`Brief.ShotCast`, always true from `POST /videos/draft`; `castShotPictureRules` for a model without reference pictures, `castShotRules` unchanged for Omni): the names the owner ticked in the Draft box become each shot's ids.
- **`POST /videos/{id}/assign-cast {all?}`** (`videos/assigncast.go`, `scriptwriter/castassign.go`): the script model reads each shot's picture, motion and narration and the video's cast and answers who is in each shot (names checked against the cast, a stranger dropped, an empty list is a valid answer; one retry); saved as `cast_ids`. By default only shots with NULL are filled (what the owner set by hand is never overwritten); `all: true` redoes every shot. A few cents, not in the daily limit; the cost comes back. Buttons: "✨ ให้ AI จัดว่าใครอยู่ในช็อตไหน" on the video's Cast box, and a warning with the same button in the Workflow's shot-pictures step while shots are NULL (the Workflow drafts BEFORE the cast exists, so this is where the assignment happens).
- No schema change. Restart api. **Verified:** unit tests (parser, prompt, rules per model, fake model), `TestAssignCastAgainstPostgres` (throwaway DB: AI answer saved, hand-set shot untouched, `all` redoes it, stranger dropped, no cast = 422, the writer is asked for per-shot cast on a fal draft), `go test ./...`, `tsc`. **Not verified:** a real model's assignment, the buttons and the picture dialog's ticks on screen.

## Omni clips: reference pictures or the picture made for the shot (built 2026-12-02)

**SIMPLIFIED 2026-12-02 (owner's decision after the real tries below): `video_shots.clip_refs` has only TWO values now: `auto` (the shot's first frame; the cast's references go along too when the clip is 10 s or less, none above) and `refonly` ("รูปอ้างอิงล้วน (reference to video)": no first frame, the references with `task = reference_to_video`, the opening scene told in words, any length). The old `frame`, `refs` and `task` values were removed (the dev DB rows were moved to `auto`; the constraint is `CHECK (clip_refs IN ('auto', 'refonly'))`; existing DBs: `UPDATE video_shots SET clip_refs = 'auto' WHERE clip_refs IN ('frame','refs','task'); ALTER TABLE video_shots DROP CONSTRAINT IF EXISTS video_shots_clip_refs_check, ADD CONSTRAINT video_shots_clip_refs_check CHECK (clip_refs IN ('auto', 'refonly'));`). The paragraphs below are the record of how we got here; where they name `frame` / `refs` / `task` they describe what was removed. `refonly` is NOT yet proven across two shots (place and character continuity rests on text), see its RESULT.**

Found on the Voyager explainer: a 14 s Omni clip with the first frame plus ONE reference picture (the caster spacecraft) was refused by Google as `INVALID_ARGUMENT` (the reply carries an `errors: [{code, message}]` list, not `error`, and the message does not say which argument); the same shot with the first frame alone was made (owner, real try). Google's docs (read 2026-12-02): two pictures over 10 s are refused as a first/last-frame pair, there is NO role field (the model infers each picture's role from the prompt, or from an optional `generation_config.video_config.task`: `text_to_video`, `image_to_video`, `reference_to_video`, `edit`, `extend`; it "adds strict constraints"), reference IMAGES are stated as "up to 6 across all durations", and a single image goes up to 15 s. **`task: reference_to_video` was NOT tried** (it may drop the locked first frame; needs a paid test).
- **`video_shots.clip_refs`** (`auto` default | `frame` | `refs`), `PUT /videos/{id}/shots/{shotId}/clip-refs {mode}`, shown under "ใครอยู่ในช็อต" for a model that sends references: **auto** = the cast's pictures go along with the first frame when the clip is 10 s or less, and above that the first frame ALONE (the spacecraft is already drawn in the first frame, made with the cast's picture); **frame** = always the first frame alone; **refs** = always the references (the generator refuses over 10 s, `generate.OmniMaxSecondsWithReferences`, with a clear message before asking Google; that limit is one observation + the docs, not a measured rule).
- The failed-interaction reader now reads Google's `errors` list and drops the echoed input pictures from the message/log. Existing DBs need `ALTER TABLE video_shots ADD COLUMN IF NOT EXISTS clip_refs text NOT NULL DEFAULT 'auto' CHECK (clip_refs IN ('auto', 'frame', 'refs'));` BEFORE the api is restarted, then restart api AND worker.
- **Verified:** `TestOmniClipRefsChoiceAgainstPostgres` (throwaway DB: auto at 7/10/14 s, frame, refs), the generator guard test, `go test ./...`, `tsc`. **Not verified:** the picker on screen, a real clip with `refs` at 10 s, `task: reference_to_video`.

**The `reference_to_video` experiment is in the app (built 2026-12-02, NOT yet tried with real money):** a fourth `clip_refs` value, `task` ("ทดลอง: บังคับโหมดรูปอ้างอิง" in the picker): the shot's references go along with the first frame AND the request gets `generation_config.video_config.task = "reference_to_video"` (`generate.Request.Task`, `omniRequestBody`); the 10 s guard does not apply to it. Existing DBs need `ALTER TABLE video_shots DROP CONSTRAINT IF EXISTS video_shots_clip_refs_check, ADD CONSTRAINT video_shots_clip_refs_check CHECK (clip_refs IN ('auto', 'frame', 'refs', 'task'));` (applied to the dev DB). **RESULT of the owner's real try (2026-12-02, Voyager shot 1, 14 s, `task`, first frame = the spacecraft beside Earth on dark blue, one reference picture = the spacecraft alone on a beige background; Google AI Studio's own log showed both pictures and the prompt arriving as sent):** Google ACCEPTED it (14 s with a reference is not refused in this mode, $0.975) but **the clip came out as a MIX: the beige background of the reference picture was used too, i.e. the first frame is NOT kept as the start of the clip in this mode** (the model treats both pictures as subject references). The voice-over was not heard yet. Verdict: not worth it as it is; keep `auto` (references up to 10 s, first frame alone above) for long clips; a reference picture on a plain or matching background and/or a prompt line "use Image 2 only for the object's design, never its background" are untested ideas (≈ $0.98 a try). Original checklist, kept: what to look at in a try (a 14 s shot with a reference picture): is it accepted (a refusal is free), does the clip START from the shot's first frame, does the reference look right, is the voice-over unchanged. If it works, make it the choice for long clips with references; if the first frame is ignored or it is refused, record that here and keep `frame`. Tests: `TestOmniTaskIsSentAndLiftsTheTenSecondGuard`, the `clip_refs` DB test.

**Second experiment, built 2026-12-02, NOT yet tried with real money: `clip_refs = refonly` ("ทดลอง: รูปอ้างอิงล้วน (ไม่ส่งเฟรมแรก)").** The idea (owner's goal: skip the first-frame picture and its cost): NO first frame is sent; only the shot's references (cast members and the video's product) go, with `task = reference_to_video`, and the opening scene is told in words (`Request.NoFirstFrame`, `Request.Opening` = the shot's place + its picture prompt, `Runner.openingText`; the prompt says "The clip opens on this scene: …", names the pictures from Image 1, and adds "use the pictures only for how these subjects look, never for their background", the leak seen in the first try). Refused up front when the shot has no cast member or product. The 10 s guard does not apply. Suggested try: a SHORT clip (5 s ≈ $0.35; shorten the shot so the voice-over is cut, only the look matters). Look at: does the scene match the opening text, is the character right, does the background leak, how steady are character and place across two shots (needed before it could be a one-click path). DB constraint now allows `refonly` (applied to the dev DB; new DBs from `schema.sql`).
**RESULT of the owner's real tries (2026-12-02, Voyager shot 1, 5 s then 3 s):** accepted and made; Google AI Studio's log showed ONLY the caster picture and the text going out (no first frame). The first clip's Earth looked like the old start picture, so the picture prompt was changed in the dev DB to a RED RINGED PLANET (the old text is saved in the session scratchpad `shot1_picture_prompt_backup.txt`, and is the "blue circle with green patches representing Earth" version) and the owner generated again: **the clip showed a red planet and the SAME spacecraft as the caster picture.** So in this mode the opening scene follows the TEXT (the Earth that looked like the start picture was only the same words drawn again in the same flat style), nothing of a start picture leaks, and the caster is kept: it works as a no-first-frame path. NOT yet known: whether a place and a character stay the same across two shots (the text is the only link between shots), how it does with people (faces), the real voice-over, longer clips. The next test for a one-click path would be two shots in a row with the same place text and the same caster.

## One dialog for Draft with AI and the Workflow (built 2026-12-02)

Owner asked to check the overlap: both dialogs called `POST /videos/draft` with ~70% the same fields (formats, model, shape, camera, beats, shots, seconds), so every format or option had to be changed twice, and the Workflow dialog lacked what Draft had (title, source material, library cast ticks, the Product format).
- **One dialog, "✨ Draft with AI"** (`DraftModal.tsx`): the old "New workflow" button and `WorkflowModal.tsx` are gone. A checkbox **"ทำต่อทีละขั้น (Workflow)"** (off by default): when ticked, after the draft the dialog creates the workflow around the new video (`createWorkflow`, idea = the topic; for a review or a single take it also saves `format` in the workflow state, as before) and opens its page; unticked, the video opens as before.
- **A workflow can be started later from any video:** the video page has "✨ ทำต่อทีละขั้น (Workflow)" (or "เปิด Workflow" when it already has one) next to Delete video (`VideoEditor.openOrStartWorkflow`: looks the video up in `listWorkflows`, creates one with the video's topic or title as the idea).
- **`videos.mode`** (text, '' = made by hand or before this): the format the draft was written in, stored by `POST /videos/draft` and returned as `mode` on the video; the "start later" button reads it to set the workflow's `format` for a review or a single take. Existing DBs need `ALTER TABLE videos ADD COLUMN IF NOT EXISTS mode text NOT NULL DEFAULT '';` BEFORE the api is restarted (applied to the dev DB), then restart api AND worker. Workflows created before keep their own state `format`.
- **Verified:** `TestDraftKeepsTheTopicAgainstPostgres` also checks the mode (none = '', film = 'film'), `go test ./...` with a throwaway DB, `tsc`; eslint shows only the two problems that were there (`VideosSection.tsx`). **Not verified on screen:** the checkbox, the new button, and that a workflow started from a video page opens with the right steps. The product format still starts a workflow as the general one (the Workflow does not know it).

## How the channel tells a story: tone and pacing on the profile (built 2026-12-02)

Owner: a video should be recognisably from the same channel, and look (style, look notes, style frame) is not enough: the channel's **way of telling** must be stored too. Two free-text fields on the profile, in the owner's own words and any language (Thai is fine):
- **`profiles.story_tone`** ("โทนการเล่าเรื่อง": the voice, how it talks to the viewer, humour, word choice) and **`profiles.story_pacing`** ("จังหวะการเล่า": rhythm, how fast the hook lands, how many ideas a shot holds, how long the lines are, where the peak and the close fall). At most 1000 characters each (422 `storyTone` / `storyPacing`). The profile form (fal / google profiles) has both boxes after Look notes; the description box is now for audience and do/don't.
- **`PATCH /profiles/{id}` leaves them alone when the fields are not sent** (pointers on the server: an older screen cannot blank them); sending "" clears them. Other profile fields keep their old "send everything" behaviour.
- **Who reads them:** every prompt that tells the model about the channel (`scriptwriter.channelBlock`, one helper now instead of four copies): Draft, "ให้ AI แก้ช็อตนี้", "ตรวจด้วย AI" and the Workflow's proposals get `TONE of its storytelling …` and `PACING of its storytelling …` lines; when either is set the system prompt adds `storyStyleRules` (follow them in the narration, the spoken lines and the rhythm of shots and beats, and **they never override a length, a count, a character limit or a rule about what the models can do**: one take per shot, no text in pictures, the narration rules). A channel with neither reads exactly as before.
- Existing DBs need `ALTER TABLE profiles ADD COLUMN IF NOT EXISTS story_tone text NOT NULL DEFAULT '', ADD COLUMN IF NOT EXISTS story_pacing text NOT NULL DEFAULT '';` BEFORE the api is restarted (applied to the dev DB), then restart api AND worker.
- **Not built (ideas the owner has not picked):** an example script of the channel's best video sent as a few-shot, a fixed opening and closing structure per channel, a catchphrase; the reviewer does not check that a draft follows the tone.
- **Verified:** unit tests (the prompts of draft, rewrite, review and proposals carry both lines, the rules appear with either one alone, no change without them), `TestStoryStyleAgainstPostgres` (throwaway DB: set, left out keeps, one of two, clear, too long refused, create with), the real api (a throwaway profile kept its tone through an update that did not send it, then deleted), `go test ./...`, `tsc`, the two boxes on the Edit dialog. **NOT verified with a real model:** whether Draft really changes its voice and rhythm with a written tone and pacing (judge on one real draft of a channel with and without), and how it ranks a pacing against the Explainer's character budget.

## Redraw a real photo in the profile's style (built 2026-12-03)

Owner: the picture step had no way to say "here is a real photo, make it 3D Pixar" (a picture request carries only cast, product, scene and style pictures, all told to be kept exactly as they are). Now a request may carry a **source photo**:
- `POST /keyframes` takes `sourceImageId` (a stored picture, uploaded with `POST /images`). It goes FIRST among the references (stored in `keyframes.extra_image_ids`, no schema change) and the stored prompt is `Recipe.RestylePrompt`: "Picture 1 is a real photograph, used only as the source. Redraw it completely in the style described at the end… keep its composition, camera angle, poses, objects… change only how it is rendered" + the cast (numbered from 2) + the owner's notes + the style's own wording (`KeyframeSuffix`, with the profile's look notes). The description becomes **notes and may be empty**. Refused (422 `sourceImageId`) for a **realistic** profile (the photo is already the look), with `sceneImageIds` or `sameCamera`, or for an unknown picture.
- **Cleanup:** discarding a request now also removes the pictures it carried when nothing else uses them, and `DeleteImageIfUnused` looks at `keyframes.extra_image_ids / cast_image_ids`, so a photo used by a newer request is kept; a photo uploaded and never used in a request still stays (there is no delete-image route, same old gap as other uploads).
- **Screens, both from one component (`KeyframePicker`):** (1) a shot's start picture dialog has "แปลงจากรูปจริง · Redraw a real photo (optional)" (3d and 2d profiles only, not for an END picture); with a photo the scene pictures are hidden, the description is "Notes (optional)", the confirmation says the photo will be redrawn and gets no scene text. (2) The Cast tabs (library and a video's cast) have "สร้างจากรูปจริง…" on each member: a dialog (`restyleOnly`: the photo is required, no scene, other cast or product goes along), pick a candidate, "ใช้รูปนี้" attaches it to the member (`attachCastImage`) BEFORE the dialog closes. The photo is shrunk in the browser first (`lib/photo.ts`, longest side 2048 px, JPEG) so a phone photo does not travel as a huge data URI.
- **Verified:** unit test of the prompt, `TestRestyleFromPhotoAgainstPostgres` (throwaway DB, dropped: the photo is the one reference, 3d wording and notes in the stored prompt, realistic / scene pictures / unknown photo refused, no photo and no prompt refused, dropping one of two requests keeps the photo and dropping the last removes it), `go test ./...`, `tsc`, eslint on the changed files; on screen with the fake generator (throwaway profile, deleted): the cast dialog, upload, candidates, picking one attached it to the member, the source photo and the unpicked candidate were removed. **NOT verified:** a real model (does nano-banana / Seedream edit keep composition and identity while changing the style, is "no result looks like a photograph" strong enough, how a real person's face comes out), the shot picture dialog on screen (same component, not clicked), the Workflow's Caster (does not offer it yet), a photo above 8 MB after shrinking (not possible by size) or HEIC.
- **Not built:** redrawing a product picture for the catalog; a "strength" choice (stay close to the photo vs loose).

## Spoken lines must fit their beat (built 2026-12-03)

Found by the owner on a real single take (video "น้ำบนดาวอังคาร", Omni, 15 s, 5 beats of 3, 3, 3, 4, 2 s, each with a Thai `say`): the voice stopped at "พบน้ำเกลือเล็กน้อยบน…" when the clip ended. The writer had given lines of 36, 53, 62, 77 and 60 characters (288 in all, every non-space character counted as `studio.SpeechChars` does), about 26 s of speech at the studio's 11 characters a second, in a 15 s clip; the last beat held 60 characters in 2 s. The prompts only said "3 to 4 spoken words per second" and the parser only checked a line is at most 200 characters, so nothing compared a line with its beat (only the Explainer's narration had a character budget).
- **Measured, one sample (the owner's clip):** Omni got through about 251 of the 288 characters in 15 s, i.e. about **16.7 characters a second when squeezed** (it speaks fast to catch up and still lost the end). So 11 is a safe floor for Omni, not its natural speed; the natural, unhurried rate is still NOT measured (a clip whose lines clearly fit would tell). The budget below keeps 11.
- **Parser (`scriptwriter.fitBeatsToSay`, in `readBeats`: review and single take):** the writer's beat seconds are only a guess, so each beat with a line gets at least what its line needs (`studio.BeatSaySeconds` = characters / 11 + 0.3 s pause before the cut, rounded up, never under the model's minimum beat), taken from the beats with the most room so the clip's length does not change. Lines that cannot fit even then are flagged (`Shot.LinesTooLong`) and shortened by the model inside Draft (see "Draft shortens lines that do not fit their time"; before 2026-12-03 the whole draft was refused and retried). Beats with no line are untouched; no line at all = no change.
- **Prompts:** the review and single-take spoken-line rules now carry a SPEECH SPEED paragraph with numbers (about 10 characters a second: 3 s ≈ 28 characters, 4 s ≈ 38, 5 s ≈ 48; a 15 s clip about 140 characters in all) instead of "words per second".
- **Screen (beats editor, models that speak):** under each line "N ตัวอักษร ≈ X วินาที" (red when the beat is too short), a warning with "ปรับเวลาตามบทพูด" when any line overflows (`lib/beats.ts` `fitBeatsToSay`, the same rule: lengthens short beats from roomy ones; if the lines need more than the clip has it says how many characters fit). It only warns: Generate is not blocked.
- **Not changed:** a video drafted before this keeps its lines; the owner shortens them by hand (the shot rewrite "ให้ AI แก้ช็อตนี้" rewrites pictures only, not lines: an AI "shorten my lines to fit" button would be the next step). The Explainer's narration budget is unchanged.
- **Verified:** unit tests (`say_fit_test.go`: fit with room, fitting lines untouched, no lines, the owner's real lengths refused with the message, a drafted single take refitted or refused, the prompts carry the speed), the smoke test of `lib/beats.ts` (`scripts/beats.smoke.mjs`), `go test ./...`, `tsc`. **NOT verified:** a real draft (does the writer now stay inside the budget without a retry, are 28 characters in 3 s still natural Thai), the editor warning on screen, a real Omni clip whose lines were fitted.

## Draft shortens lines that do not fit their time (built 2026-12-03)

Owner: "I want the AI to polish the lines from the Draft". Automatic dubbing systems (research read 2026-12-03: VideoDubber, Amazon's verbosity control, isochrony-aware MT) write, measure the time the speech needs, and ask for a shorter version; Draft now does the same instead of failing the draft or leaving the cutting to the owner.
- **Where:** `scriptwriter.tighten` (`tighten.go`), called by `draftFrom` right after a draft parses. It sends ONLY the lines that do not fit, each with its own budget, to the same LLM (`scriptModel`): (1) the spoken lines (`say`) of a shot told as beats whose lines cannot be said in the beats' seconds even after the seconds are moved between beats (`Shot.LinesTooLong`, set by `readBeats`; review and single take, any mode with lines); (2) an **explainer narration that needs a longer shot than the owner's longest** (the Draft box's seconds; before, such a shot was silently made longer, up to the model's longest).
- **Budgets:** at 10 characters a second (`tightenCharsPerSecond`, a little under the 11 the result is checked at): a beat's line = (seconds − 0.3) × 10 (3 s → 27), a narration = (longest − 0.5) × 10 (8 s → 75). The prompt (`tightenSystem`) says: keep the main point, the fact, the product name and a price; cut filler, repetition and a second example; keep the speaker's voice and the channel's tone/pacing (`channelBlock`); never move content between lines or add a claim; Thai words for numbers; a narration Thai letters only and starting with a Thai word.
- **Checks:** every new line must pass `sayProblem` / `narrationProblem`, and the shot must then fit (`fitBeatsToSay` moves seconds between beats again; a narration's shot length is worked out again with `Shot.setNarration`, beats rescaled). Shots that pass are changed; the rest are asked once more, told which line is how many characters over (2 tries in all, each a fraction of a cent, added to the draft's cost). A shot that still does not fit keeps the writer's lines and its flag; a provider error is logged and the draft is kept. Draft never fails because of a long line.
- **API/screen:** `POST /videos/draft` also answers `tightenedShots` (shots the AI shortened) and `longLineShots` (still too long); the Draft dialog says "AI เกลาบทพูดให้สั้นลง… N ช็อต" or warns to cut by hand. The fake model (`AI_FAKE_FAL=1`) answers a tightening call with short lines (its drafts never need one). No schema change.
- **Verified:** unit tests (`tighten_test.go`: the owner's Mars lines 36/53/62/77/60 in 3/3/3/4/2 s are sent with budgets 27…17 and the answer fits in 15 s, a too-long answer is retried with the reason, two failures keep the draft flagged, a provider error keeps it, a line with digits is sent back, no call when the lines fit, an explainer narration of 129 characters shortened to fit 8 s while a fitting one is not sent, the fake answers every id), `go test ./...`, `tsc`. **NOT verified with a real model:** whether its shortened Thai lines stay natural and keep the point, and how often the first answer already fits.

## Video cards and saving a picture from its preview (built 2026-12-03)

- **Video card** (Videos list, Cards): the title is ONE line under the picture (a longer one ends in … and shows whole in a tooltip); the date is a glass chip in the cover's top-right corner in its shortest form ("Today", "Yesterday" by the browser's calendar day, else "3 Dec"; `formatRelativeDay`) with the full date and time in a tooltip (`formatFull`; `PortraitCover` prop `corner`); the shot count and the length sit on a see-through black band laid over the bottom of the picture (40% black, the picture blurred behind it; `PortraitCover` prop `meta`), shots on the left, seconds on the right. That band replaces the stripe band under the picture on video cards only; the Profiles cards keep their stripe. The owner picked this look among stripe, slate, solid-colour and glass designs.
- **Play and Workflow buttons** (video card and list row, 2026-12-03; same place as before, new look): round-ended pills, play in tungsten with a play icon, Workflow outlined with a node icon (`.acmp-card-btn`, `.acmp-play-btn`, `.acmp-flow-btn` in `globals.css`; inline SVG, no icon package); on a Small card each is a round icon with a tooltip. Pointing at one switches the card's own hover off.
- **Download in the picture preview:** every enlarged picture (`ZoomableImage`, `ZoomLink`: a shot's start/end picture, cast pictures, Caster and Workflow candidates, scene pictures, product pictures) has "⬇ ดาวน์โหลด" next to the zoom/rotate buttons. The API is another origin, so the picture is fetched with the session cookie and saved from a blob (`lib/download.ts`); names like `shot-01-start.jpg`, `cast-<name>.jpg`; a pasted link another site refuses to hand over opens in a new tab instead.
- **Profile card** (Profiles, Cards): the same glass band shows a video-camera mark and the profile's number of videos (`GET /profiles` returns `videoCount`, query `CountVideosByProfile`; only in the list); clicking the band opens the profile's Videos page (`?tab=videos`), the rest of the card opens the profile as before. The List view has the same count as a pill (`.acmp-video-pill`, its own column; on a phone under the name) that opens Videos. On Default-size cards (profiles and videos) the band is taller (34 px, 13 px text; `PortraitCover` prop `bigBand`). The stripe band under the picture is gone from profile cards too (a profile with no picture still shows its stripe). Needs the api restarted (no schema change). Verified on screen: counts match the DB, the band opens Videos. **Hover on the band** (2026-12-03): the band turns tungsten with dark text and a "ดูวิดีโอ ›" label slides in (`.acmp-glass-band.is-link`), and the card's own hover (shadow, pointer) is switched off while the band is hovered (`:has()`), so it is clear the click opens Videos, not the profile; the List view's video pill turns tungsten on hover the same way.
- Frontend only, no schema change. **Verified:** `tsc`, the cards on screen (Small and Default), the download of shot 1's start picture produced `shot-01-start.jpg` from a blob. **Not looked at:** the preview's button by eye (the screenshot tool did not capture the preview layer), light mode, a picture from a pasted link.

## The sound of a place and music, for Gemini Omni clips (built 2026-12-03)

Owner, on the Mars explainer: the background sound was different in each of the 4 shots. Omni always makes sound and our prompt said nothing about it, so every clip picked its own music and ambience. What others do (searched 2026-12-03; creator guides, nothing official from Google): say the sound in the prompt, the SAME sentence for every clip of a series (Veo guides call it an "Audio Style Card"); Omni has no audio switch and no negative prompt, so "no music" goes in the prompt; then lay one music/ambience bed over the whole video in the editor.
- **Every Omni prompt now ends with a sound paragraph** (`generate.OmniSound`): `Sound: <the place's sound>. Keep this ambience steady for the whole clip.` + `No music and no sound effects that are not part of the scene.` With no sound written: a narrated video (voiceover) gets "apart from the narrator's voice, only a faint, quiet room tone", others "only the natural sounds of what is seen, kept quiet and steady".
- **The sound belongs to the PLACE, not the shot** (owner: a market scene needs its crowd sound, in step with the picture): `videos.scene_sound` / `scene_sound_th` (the video's own place) and `video_scenes.sound` / `sound_th` (each extra place). A shot in a place of its own takes that place's sound, never the video's (another place); empty = the default above (`Runner.shotSound`). Edited in the Scene box and in each "More places" card ("เสียงของฉาก", Thai + English, translate kind `sound`), shown only for a model that makes its own sound (pricing `provider == "google"`). `PUT /videos/{id}/scene` and the scenes routes take `sound` / `soundTh` (left out = unchanged; English without Thai letters, at most 300 characters).
- **Draft writes it:** for Omni (`Brief.Sound`) the writer adds `sceneSound` / `sceneSoundTh` (`soundRules`: one sentence of the place's steady background and loudness, no music, no one-off effect, no speech; faint for a narrated video). A sound with Thai letters in the English is dropped (the default is used), never a failed draft. The Workflow's multi-place plan does not write sounds yet (set them in the cards).
- **Music only in a one-clip video:** `videos.music` (default off). A checkbox "ใส่เพลงในคลิป" in the Draft box and on the video page, shown only for Review and Single take on Omni; `POST /videos/draft` `music` and `PUT /videos/{id}/music {music}` refuse it (422 `music`) for any other format, because several shots would each get different music. On: the prompt asks for soft background music quieter than the voices. Music cannot be taken out of a clip afterwards.
- Existing DBs need `ALTER TABLE videos ADD COLUMN IF NOT EXISTS scene_sound text NOT NULL DEFAULT '', ADD COLUMN IF NOT EXISTS scene_sound_th text NOT NULL DEFAULT '', ADD COLUMN IF NOT EXISTS music boolean NOT NULL DEFAULT false; ALTER TABLE video_scenes ADD COLUMN IF NOT EXISTS sound text NOT NULL DEFAULT '', ADD COLUMN IF NOT EXISTS sound_th text NOT NULL DEFAULT '';` BEFORE api and worker are restarted (`SELECT *`; applied to the dev DB).
- **Verified:** unit tests (the sound paragraph for each case and at the end of both prompt shapes, parsing keeps/drops the sound, the rules only for Omni, the input checks), `TestSoundAndMusicAgainstPostgres` and `TestShotSoundAgainstPostgres` (throwaway DB, dropped: draft keeps the sound, music refused for several shots and kept for a single take, a scene saved without sound keeps it, a place keeps its own, a shot in a place without a sound does not take the video's), `go test ./...`, `tsc`, eslint; on screen (throwaway video, deleted): the music tick and the scene sound saved, the place card's sound box, the Draft checkbox shown for Single take and hidden for Explainer. **NOT verified with real clips:** whether Omni keeps the ambience alike across shots with the same sentence, whether "No music" is obeyed every time, and how the music of a one-clip video sounds (about $0.07/s to try).

## Text in pictures, a profile switch (built 2026-12-03)

Owner: the studio's "no text in any picture" rule should give way so a picture can carry Thai text (an explainer's label, a number, a title). A switch per profile, **`profiles.picture_text`** (default off = the original rule), "ตัวอักษรในภาพ · Text in pictures" on the profile form (fal/google profiles); `PATCH` leaves it alone when not sent.
- **Image model:** `studio.Recipe.WithText(true)` (keyframes and template clips) replaces the 2D "No text or letters anywhere in the picture." with "Text only where the description asks for it: exactly the words it gives in quotation marks (Thai letters drawn exactly as given), large, clear and correctly spelled; no other text…", and adds that sentence to 3d/realistic pictures. Off changes nothing.
- **Writer:** `Brief.PictureText` (Draft, "ให้ AI แก้ช็อตนี้", "ตรวจด้วย AI") adds `pictureTextRules`: it overrides every no-text rule above it; at most one short text per picture (about four words or a number), only where a word says what a shape cannot, never the narration; written as `the text "<exact words>" in big, bold, clear letters` + where it is; Thai letters only INSIDE the quotes; no text in motion prompts (the motion keeps it still). The Workflow's cast reference pictures still hold no text.
- **Thai inside quotes is allowed in an English picture prompt** (`hasThaiOutsideQuotes`, Go and `lib/promptPair.ts`): the picture dialog, the prompt boxes of kind picture/end picture, "ให้ AI แก้ช็อตนี้" and the translator (picture kinds keep their quotation marks and are checked only outside them) accept it; a motion prompt still holds no Thai at all. This applies to every profile (a no-text profile still tells the image model "No text").
- Existing DBs need `ALTER TABLE profiles ADD COLUMN IF NOT EXISTS picture_text boolean NOT NULL DEFAULT false;` BEFORE the api is restarted (applied to the dev DB), then restart api AND worker. Turned ON for "Space 101" at the owner's request.
- **Verified:** unit tests (`WithText` for every style, the quoted-Thai check, the rules only when allowed, translation keeps quoted Thai in a picture and refuses Thai in a motion prompt, a wrapped answer is unwrapped), `go test ./...`, `tsc`; the switch saved on screen. **NOT verified with real models:** how well nano-banana / Seedream spell Thai (likely the weak point: make 3–4 candidates), whether Omni/Kling keep the text readable while the clip moves, and whether the writer uses text sparingly.

## Fitting the shots to the cast (built 2026-12-03)

Found on the owner's explainer "เล่าเรื่องกำเนิดของมนุษย์…": shot 1 never showed the Earth although the Earth was in the cast, because the draft was written BEFORE the cast existed (or without a call name) and nothing ever went back to put a member into the prompts. Three parts:
- **Draft gives call names:** a Draft with ticked library members that have no call name asks the writer for one in the same call (`Brief.NameCast`, `callNameRules` "CALL NAMES TO GIVE"; reply field `callNames: [{name, call}]`); it is saved on the VIDEO's copy of the member (the library is not changed), skipped when invalid or taken. The video then records the cast it was written for.
- **The video knows when its cast changed:** `videos.cast_sig` = a short sha256 over the sorted `id|role|name|call name` of the cast (the style frame left out; no cast = ''). Draft and the fit store it; `GET /videos/{id}` returns `castStale` (the cast now differs: a member added, removed, renamed or given another call name). The video page then shows **"Cast เปลี่ยนหลังเขียนบท"** in the Cast box with **"✨ ปรับบทตามนักแสดง"** (asks first, a few cents) and **"ไม่ต้อง บทใช้ได้แล้ว"** (records the cast as fitted, free).
- **`POST /videos/{id}/fit-cast {dismiss?}`** (`videos/fitcast.go`, `scriptwriter/fitcast.go`): the script model reads every shot (picture, end picture, motion or each beat's motion, narration, length) with the cast and SAVES: call names for members without one, the rewritten prompts of the shots that need a member (shown as part of what the shot already shows, named by its call name; everything else the shot says is kept; an end picture only if the shot has one; beats keep their count, seconds and spoken lines; the shot's own prompt is the beats joined), and `cast_ids` of EVERY shot. Narration, lines, lengths and pictures already made are never changed (the toast says to press Change for a new picture). The reply is checked like a draft (English without Thai outside quotes, a Thai twin, every unnamed member named, call names unique; one retry). 422 without a cast or shots; not in the daily limit (like Draft).
- **Workflow:** the Caster runs the fit by itself when the film's cast differs from the one the draft was written for, after "เพิ่มเข้า Cast + ปรับบท (ไม่กี่เซ็นต์)" or "ไม่ต้องสร้างเพิ่ม" (the step says so); a failure says to retry on the video page.
- Existing DBs need `ALTER TABLE videos ADD COLUMN IF NOT EXISTS cast_sig text NOT NULL DEFAULT '';` BEFORE the api is restarted (applied to the dev DB), then restart api AND worker. **Older videos with a cast show the banner once** (their signature is empty): fit or dismiss.
- **Verified:** unit tests (parser and its refusals, the prompt and system, Draft's call-name rule only when someone lacks one, the fake model), `TestFitCastAgainstPostgres` (throwaway DB: draft names the copy and is not stale, a member added makes it stale, the fit saves the new call name and never replaces one, rewrites beats keeping seconds and lines, sets who is in each shot, dismiss clears without a model call, no cast refused), `go test ./...`, `tsc`, eslint; on screen in fake mode (throwaway video and workflow, deleted): the banner, the fit and its toast, dismiss, and the Workflow's skip running the fit. **NOT verified with a real model:** that it puts a member into a shot naturally (the Earth inside the clock face) without changing what the shot is about, and what it costs (all shots are sent: more tokens than a review).

## Omni voice-over says only its words; clock hands as directions (built 2026-12-03)

Found on the owner's "นาฬิกาแห่งโลก" (Omni explainer, one 15 s shot, generation 3cbd1759): (1) after the 155-character narration the clip carried more speech that was not in the text (an unclear "คำตอบ…"); (2) the picture prompt said "the clock hands point near the twelve" and the picture came back at ten past ten.
- **Voice-over** (`generate.omniVoiceover`, both shapes of `OmniPrompt`): after the quoted narration the prompt now says the narrator says exactly these words once, in order, nothing else (no other or repeated words, no added sentence), and when they are finished no one speaks again, only the background sound continues to the end. A person's line (`The person says in Thai`) is unchanged. Likely cause, not proven: Omni speaks about 12–17 characters a second, so a narration that fills the 11-a-second budget ends early and the model filled the rest.
- **Clock rule** (standing prompt, picturePrompt line; Draft, rewrite, review and fit-cast all read it): a clock, watch or dial whose reading matters is never given a time ("midnight", "near twelve"); the writer says where each hand points ("both hands point straight up at the 12 mark…"). Image models default to 10:10 (product photos), so even then make 3–4 candidates and pick.
- **Verified:** unit tests (`TestVoiceoverSaysTheWordsOnceAndNothingElse`, `TestPicturePromptsGiveClockHandsAsDirections`), `go test ./...`. **NOT verified with real models:** whether Omni now stops talking after the narration, and whether nano-banana / Seedream follow hand directions. The existing video's shot 1 prompt was not changed (the owner edits it and remakes the picture).

## Director's rules for every draft (built 2026-12-04)

Borrowed (as rules, nothing copied) from the film-directing guide of Lemo-Opuscar (`DIRECTOR.md`, MIT; a Claude Code skill that draws films in code, read 2026-12-04; the owner tries the skill itself in another session). Added to the standing prompt (`scriptwriter/prompt.go`), so Draft, "ให้ AI แก้ช็อตนี้", "ตรวจด้วย AI" and the fit to the cast all read them:
- **Room for captions:** the main subject, faces and what must be seen sit in the upper two-thirds of the picture, plain floor/ground/background along the bottom fifth (the owner lays Thai captions there), written as a placement, not a negative.
- **Framing for a reason:** never three shots in a row of the same framing (wide / medium / close-up / insert); chained shots keep theirs. At the hook, the turn and the payoff the subject fills at least a third of the frame's height, clear of the edges; never a thing on a background of its own colour.
- **Story:** one subject, one goal or question, one turn; the hook already shows something happening; the last shot echoes the opening (and may still loop); one **signature shot** at the peak keeps its full length; in four or more shots the amount of action varies, with **one breath** (a calm shot, one small movement) before the turn; cut extras (one idea readable at thumbnail size).
- **Faces as what they do** ("eyebrows raised and drawn together"), never a mood word alone: eyebrow direction separates worried from angry.
- Not taken over (left for later, owner's choice): sound rules (a silence before the peak, a sound for every visible action, J/L cuts in the editor), a facts table of every claim with its source, caption hold times for SRT, a colour logic (one accent with one meaning) for the look notes.
- No schema change; restart the api. **Verified:** `TestStandingPromptCarriesTheDirectorRules` (the four writers), `go test ./...`. **Not verified with a real model:** whether drafts now vary framing, keep the bottom free and place a signature shot and a breath; whether picture models keep the bottom fifth clear (judge on the next real draft).

## The Caster proposes call names and takes real photos (built 2026-12-04)

The Workflow's Caster step (`CastStep.tsx`) had two gaps: the members it created had no call name (so two of a kind could not be told apart until the fit to the cast named them), and it could not start a member from a real photo.
- **Call names:** `castSystem` asks for `callName` per member (English, two to four words starting with "the", what it is in this story, every member different, two of a kind told apart: "the older sister" / "the younger sister"); the existing cast is listed with its call names so they are not reused. `parseCast` keeps a call name only when it passes `studio.CallNameProblem` and is not the same as an existing member's or an earlier proposal's; otherwise it is left empty (never a failed proposal). `POST /workflows/{id}/propose-cast` returns `callName`; the card shows it as a tag, "✎ แก้พรอมต์" edits it (English, no quotes), and "เพิ่มเข้า Cast" saves it on the video's member.
- **From a real photo ("📷 จากรูปจริง…" on each card):** on a **realistic** profile the uploaded photo IS the member's picture (free; `fromPhoto` in the state, so "สร้างรูปให้ N รายการ" skips it); on **3d / 2d** the image model redraws it in the profile's style (`POST /keyframes` with `sourceImageId`, the same restyle as the Cast tab, the card's own context, `CANDIDATES` = 2 candidates, the price on the OK button). Optional notes (English) say what to change. The photo is shrunk in the browser first (`lib/photo.ts`).
- No schema change; restart api AND worker (the fake model now answers with call names).
- **Verified:** unit tests (`cast_callname_proposal_test.go`: call names kept, a duplicate / one taken by the existing cast / Thai letters / none left empty; the prompt asks for them and lists taken ones), `go test ./...`, `tsc`, eslint; on screen in fake mode (throwaway realistic profile, deleted): the tags, a real photo used as is (free, "make pictures" counted 1 member instead of 2), both members saved with their call names and pictures; the same profile switched to 3d: the photo redrawn (restyle prompt, 2 candidates in the card); a second proposal got no call names because the cast already had them. **NOT verified with a real model:** how well it picks call names, and the redraw of a real face. Known gap (older than this): deleting a profile does not remove a source photo a picture request carried (one orphan picture row; removed by hand in the test).

## Code films: finished films made outside the app (phase 1 built 2026-12-04)

Films made with the Lemo-Opuscar Claude Code plugin (picture rendered in code, sound mixed, subtitles burned in, mastered at −14 LUFS) live in folders on the owner's machine (e.g. `H:\Workspace\opuscar-project\mars-water\`: `<name>.mp4`, `poster.jpg`, `subtitles_<lang>.srt`, `TREATMENT.md`, `FACTS.md`, `CREDITS`, `build.sh`). Phase 1 = import, watch, post; **no AI call and no rendering in the app**. Phase 2 (built 2026-12-04, last bullet) rebuilds a film from the app: the worker runs `sh build.sh` in the folder and records log / loudness / readcheck as a new version. Phase 3 (built 2026-12-04, last bullet) = edit requests from the web run Claude Code headless in the folder (Anthropic key, counted in the daily limit), then rebuild.
- **Its own tables, not a kind of Video** (a Video is shots + fal clips): `code_films` (profile, `folder` unique per profile, `title`, `status` 'ready'; phase 2 adds building/failed) and `code_film_versions` (one per import; phase 2: one per rebuild, `source` 'build'): the mp4's path, name, size, `duration_ms`, `width`, `height` (read from the MP4 header in Go, `codefilms.ReadMP4`: no ffprobe, no dependency), the poster bytes, the srt, TREATMENT, FACTS and CREDITS as text, and empty `build_log`, `loudness_lufs`, `readcheck` for phase 2.
- **Import from the browser** (works the same when the app is deployed): the profile's home has a sixth button **Code films** (`?tab=films`, a film is `&film=<id>`); "📁 นำเข้าฟิล์มจากโฟลเดอร์" opens a folder picker and `lib/codeFilm.ts` `pickFilmFiles` sends only the top-level files (the finished `<folder>.mp4`, else the largest top-level mp4; never `out/video.mp4`, the picture without sound). `POST /code-films` (multipart `profileId`, `folder`, `video`, optional `poster`, `srt`, `treatment`, `facts`, `credits`; ≤ 300 MB): the same folder again = **a new version** of the same film. The title comes from TREATMENT's `# … — Treatment` heading. The browser cannot tell the folder's full path, so Settings → **Code films** has `codeFilmRoot` (e.g. `H:\Workspace\opuscar-project`); the film page shows root + folder (phase 2 builds there).
- **The mp4 is kept with NO expiry** (owner's decision 2026-12-04: finished work; the original stays in the owner's folder) in the clip store's folder (`film-<random>.mp4`, see "Stored clips"; the clip expiry job does not touch it). Deleting a film (or its profile) removes its files; the owner's folder is never touched.
- **Watch** (`CodeFilmView.tsx`): the player (`GET /code-films/{id}/versions/{vid}/video`, Range; `?download=1` downloads), the poster in the usual picture viewer (`ZoomableImage`: zoom, download), length, size, version picker, logline, downloads of the mp4 and the srt, tabs for posts, FACTS (its links listed), CREDITS, subtitles, TREATMENT and versions. `GET /code-films?profileId=` (cards with the poster), `GET/PATCH/DELETE /code-films/{id}` (PATCH renames). **"📂 เปิดโฟลเดอร์"** beside the folder: `POST /code-films/{id}/open-folder` opens codeFilmRoot + folder in the file manager of the machine the api runs on (Explorer / Finder / xdg-open, `openfolder.go`); shown only when that folder exists there (`sourceDirExists`), so a cloud deploy hides it (404 when asked anyway, 422 without a root).
- **Post** (`PostFilmModal.tsx`, `POST /youtube/publish-film {filmId, versionId, channelId, title, description, privacy, synthetic}`): the button is "โพสต์…" and the dialog first picks one of the PROFILE's channels (any platform). A channel connected to YouTube (Channels → Connect) gets the automatic upload: it must belong to the film's profile; the existing uploader sends the stored mp4. Any other channel (TikTok…, or YouTube not connected) gets a post-it-yourself kit: download the mp4, copy the title, copy the description (no other platform is integrated). `GET /code-films/{id}/post-draft` proposes the title and a description = logline + "แหล่งอ้างอิง · Sources" (every link in FACTS) + CREDITS **without the lines holding a path on the owner's machine** (`PublicCredits`), cut to YouTube's 5000 bytes. The tick "altered or synthetic content" is sent as `status.containsSyntheticMedia` (YouTube Data API, settable on insert since 2024-10-30); it starts ticked unless Settings → Code films says "ไม่ติ๊ก" (`youtubeSynthetic` = "off"). **Captions are not sent** (owner's choice: the subtitles are burned in; sending the srt would need the `youtube.force-ssl` scope and a reconnect of every channel). A film upload is a `youtube_uploads` row with `code_film_version_id` instead of `generation_id` (exactly one of the two, CHECK `youtube_uploads_one_source`) and `synthetic`; the dashboard counts it like any upload.
- Existing DBs need the block at the end of `db/schema.sql` (the two `CREATE TABLE`s, then `ALTER TABLE youtube_uploads ALTER COLUMN generation_id DROP NOT NULL, ADD COLUMN IF NOT EXISTS code_film_version_id uuid REFERENCES code_film_versions (id) ON DELETE CASCADE, ADD COLUMN IF NOT EXISTS synthetic boolean;`, the CHECK and the index; it can be run twice) and the api restarted. **Applied to the dev DB 2026-12-04.**
- **Verified:** unit tests (`ReadMP4` on built headers v0/v1 and on the owner's real file: 60 000 ms, 1080×1920 = ffprobe; title, logline, sources, public credits, draft within the limit; on the owner's real folder no local path reaches the draft; `metaProblem`, the synthetic field only when chosen), `TestCodeFilmAgainstPostgres` (throwaway DB: refusals leave no file, import, Range, poster, srt, draft and its setting, re-import = v2, the one-source CHECK, delete removes the files), `scripts/codeFilm.smoke.mjs`, `go test ./...`, `tsc`. On the dev stack: **mars-water imported into "Space 101"** (v1), played and seeked on screen, the tabs, the import dialog (with a simulated folder pick: `out/video.mp4` ignored, "จะเพิ่มเป็นเวอร์ชันใหม่"), the post form (with a throwaway channel and fake connection, deleted; nothing was uploaded), phone width. **NOT verified:** a real post (no profile has a connected YouTube channel yet; the owner connects one in Channels, then posts), YouTube accepting `containsSyntheticMedia` on a real insert, the native folder dialog (Chrome asks "upload N files?" for a folder), a large film through the deployed proxy (the Caddyfile sets no body limit; Caddy has none by default).
- **Phase 2, rebuild from the app (built 2026-12-04).** "🔨 Build ใหม่" on the film page runs the film's own `build.sh` on the machine that runs api + worker; a success becomes a NEW version (source `build`). Owner's choices 2026-12-04: `sh` found by itself with a setting to override, a 30-minute limit, the folder may be edited during a build but the version is then flagged.
  - *What `build.sh` is:* `sh build.sh` in the film folder runs the Lemo-Opuscar library (`LIB`, default `/c/Users/Apira/lemo-opuscar`: node, ffmpeg 7+, its `.venv` python): sound events, picture → `out/video.mp4`, `mix.py` → `out/mix.wav`, `mux.sh` (−14 LUFS master) → `<folder>.mp4`, `srt.py` → `subtitles_th.srt`, `readcheck.mjs` (lines not starting `OK` are problems), a poster frame, then `done: …`. `VOICE=1` also re-voices the narration with edge-tts (network, free) and runs a Thai speech check. It spends no money.
  - *API:* `POST /code-films/{id}/build {voice}` → 202 with the film (status `building`); 422 without a film root, when the folder is not on this machine (so a cloud deploy refuses), without `build.sh`, or when no `sh` is found; **409 while a build of this film runs** (one marked building for more than 35 min is taken as dead). `GET /code-films/{id}/build` = `{status, log, error, voice, startedAt, finishedAt}`, the small reply the page polls. The film DTO has `build`, a version has `folderChanges`.
  - *Worker job `codefilm:build`* (`codefilms/build.go`, asynq, never retried, 3 h queue timeout): builds run **one at a time** (a mutex: each renders with several processes). The shell: Settings → Code films → **Shell** (`codeFilmShell`), else `sh` on PATH, else Git for Windows' `bin\sh.exe` (`FindShell`; WSL's `bash.exe` is never used: it would build in Linux without the owner's node/ffmpeg). Env `VOICE=0|1`, cwd = codeFilmRoot + folder. **Time limit 30 min** (`BuildLimit`): the whole process tree is stopped: on Windows build.sh runs in a **Job Object** (kernel32 through `syscall`, no new dependency; `taskkill /T` was tried and left Git Bash's children alive), elsewhere in its own process group. The output (stdout + stderr) is kept capped at **128 KB, its END** (`logTail`), pushed to `code_films.build_log` every 2 s for the live log. Lines are read as they come: the master loudness is the `    I:   -14.0 LUFS` line `mux.sh` prints (`loudness_lufs`, null if not printed), readcheck problems are the `BAD …` and `readcheck: NOT CHECKED …` lines build.sh lets through (`readcheck`, "" = passed; `--  … passing` lines are not problems).
  - *Result:* exit 0 → the folder's files are read with the SAME rules as the browser import (`FilesFromDir` mirrors `lib/codeFilm.ts` `pickFilmFiles`; the import and the build share `saveVersion` in `version.go`) and stored as a version with its log, loudness, readcheck and `folder_changes` (source files whose size/time changed DURING the build: everything but `out/`, `stills/`, top-level `.mp4` / `.srt` / `poster.*`, `vo/` when VOICE=1, and caches); status `ready`. Any failure (non-zero exit, time limit, no mp4, unreadable mp4) → status `failed`, `build_error` says why, the log stays on the film, no version. A worker that starts marks builds left `building` as failed. A film deleted during its build stores nothing.
  - *Screen:* `CodeFilmBuild.tsx`: a "Build จากโฟลเดอร์" card under the film's details (only when `sourceDirExists`): the button (asks first: the folder's mp4, poster and srt are overwritten, no money), the tick "อัดเสียงพากย์ใหม่ (VOICE=1)", the status tag, the live log (polled every 2 s, follows the end unless scrolled up), the error and the last log afterwards. The status row and the film card on the list show building / failed. The selected version shows "ความดัง · readcheck" and a warning when the folder changed during its build; the versions tab has loudness and readcheck columns and a build version expands to its readcheck lines, changed files and log.
  - Existing DBs need the phase 2 block at the end of `db/schema.sql` (`ALTER TABLE code_films ADD COLUMN IF NOT EXISTS build_log, build_error, build_voice, build_started_at, build_finished_at` and `ALTER TABLE code_film_versions ADD COLUMN IF NOT EXISTS folder_changes`) BEFORE api and worker restart. **Applied to the dev DB 2026-12-04.**
  - **Verified:** unit tests (`build_test.go`: loudness and readcheck from the real mars-water output lines, the log cut keeps the end on a whole line, the snapshot ignores build outputs and sees an edit, `FilesFromDir` picks like the browser, `FindShell` with a setting), `TestCodeFilmBuildAgainstPostgres` (throwaway DB, dropped; a fake build.sh run by Git Bash: the 422s, 409 during a build, a success stored as `build` with loudness −13.6, a readcheck line and `film.js` changed during it, a failure with exit code 3 keeping its log and adding no version, the time limit stopping `sleep 30` in 2 s with no process left, the restart sweep), `go test ./...`, `tsc`. On the dev stack (api + worker from the branch): **mars-water rebuilt from the app (VOICE=0) in 43 s → v2, source build, −14.0 LUFS, readcheck passed, no folder change; `mars-water.mp4`, `poster.jpg` and `subtitles_th.srt` were rewritten byte-identical to before** (the build is deterministic); the live log, the versions tab and a throwaway failing film (deleted) on screen, phone width. **NOT verified:** a VOICE=1 build (edge-tts + the Thai speech check), a real 30-minute timeout of the real library, the owner's own 'ACMP worker' window finding Git Bash without the dev shell's PATH (it should: the fallback is `Program Files\Git\bin\sh.exe`).
- **Phase 3, edit a film by asking Claude Code (built 2026-12-04).** Owner's choices 2026-12-04: the Anthropic API key is typed in Settings, Claude may only edit files, at most $2 a request, model Sonnet. The film page has a card "✨ สั่งแก้ฟิล์มด้วย Claude" (`CodeFilmEdits.tsx`, under the Build card, only when the folder is on this machine): the owner writes what to change ("ทำ hook ให้สั้นลง"), confirms (the price cap is in the question), and the worker runs Claude Code in the film's folder, then the phase 2 build; the result is a new version (source `edit`) carrying the request, Claude's reply, its cost, the files changed and the log.
  - *Settings → Code films:* `anthropicApiKey` (never in chat; only this key reaches Claude: `ANTHROPIC_AUTH_TOKEN`, `CLAUDE_CODE_OAUTH_TOKEN` and the variables of a Claude session around it are removed, so the owner's own Claude login is never used or billed), `codeFilmClaude` (path of `claude`, else found on PATH; npm's `claude.cmd` is replaced by the `claude.exe` beside it), `codeFilmEditModel` (default `sonnet`), `codeFilmEditBudgetUsd` (default 2, 0.1–20). Without a key or a `claude` the card says what is missing (`editReady` / `editProblem` on the film).
  - *How Claude runs* (`codefilms/claude.go`): `claude -p <request> --output-format stream-json --verbose --restricted --tools Read,Edit,Write,Glob,Grep --permission-mode acceptEdits --max-turns 40 --max-budget-usd <budget> --model <model> --add-dir <LIB> --settings <deny Edit/Write in LIB> --append-system-prompt <rules>` with cwd = the film folder (the prompt goes RIGHT after `-p`: `--add-dir` and `--tools` take several values and would swallow it). `--restricted` takes away the shell and web tools and ignores the user's and the project's settings (no hooks, plugins or MCP); LIB (the Lemo-Opuscar library, read from build.sh's `LIB=${LIB:-…}`) can be read, not changed. 15 minutes at most, the whole process tree stopped (the Job Object of phase 2). The rules (`editSystem`) say: do the edit without asking (nobody can answer), change only this folder and never out/, stills/, the mp4, poster or srt (build.sh writes them), keep film.js a pure function of time with its timeline and VO table consistent, narration in vo/lines.json (`say` in Thai words), no fact FACTS.md does not support, update TREATMENT.md when the structure changes, reply in Thai. The stream is kept as the edit's log (tool calls one line each); the session id, model, turns, cost (`total_cost_usd`) and reply come from it; an error result (budget or turns used up) is a Thai sentence.
  - *A follow-up* ("คุยต่อจากคำสั่ง #N", ticked by default after an edit) continues the same Claude conversation (`--resume <session>`), so "อีกนิด" is understood.
  - *Undo:* before Claude runs, the folder's source (everything but out/, stills/ and the build outputs; vo/ included) is zipped into the edit row (`code_film_edits.snapshot`, removed with the film). A Claude run that fails puts the folder back. A build that fails keeps Claude's change in the folder (the error says so: ask again or revert). **"↩ Revert"** on an edit (done or failed) puts the folder back as it was BEFORE that edit (later edits are undone too), rebuilds and makes a new version (source `revert`); free; only files whose bytes differ are rewritten and files the snapshot does not hold are removed.
  - *Voice:* when Claude changed vo/lines.json the build runs with VOICE=1; when that build changed vo/dur.json, a second short Claude pass in the same conversation (with what is left of the budget) updates the VO table in film.js, then it builds again.
  - *Locks and money:* one job at a time per worker (the build mutex); the film's status is `editing`, then `building`; a build or edit asked meanwhile is 409. The daily spending limit is checked with the cap before queueing (402) and counts an edit at its real cost, or at its cap while it is queued or running (`SpendCodeFilmEditsSince`). Not in the dashboard's spend.
  - *API:* `POST /code-films/{id}/edits {request, parentId?}` (≤ 4000 characters; 422 `request` / `key` / `claude` / `folder` / `parentId`) and `POST /code-films/{id}/edits/{editId}/revert` → 202 `{edit, film}`; `GET /code-films/{id}/edits` (the history, newest first) and `GET …/edits/{editId}` (with the log). Worker job `codefilm:edit`; a worker that starts marks edits left running as failed.
  - Existing DBs need the phase 3 block at the end of `db/schema.sql` (`CREATE TABLE IF NOT EXISTS code_film_edits …`) BEFORE api and worker restart. **Applied to the dev DB 2026-12-04.**
  - **Verified** with a fake `claude` (`internal/codefilms/testdata/fakeclaude`, a Go program that prints stream-json and edits film.js / vo/lines.json by keywords): unit tests (the arguments and the environment, LIB from build.sh, the stream reader, zip and restore incl. bad names and unchanged files), `TestCodeFilmEditAgainstPostgres` (throwaway DB, dropped), `go test ./...`, `tsc`. On the dev stack (api + worker from the branch, a throwaway copy of mars-water, deleted): the card without a key, the Settings fields, edit #1 (Claude changed film.js, the build failed at once with the renderer error above, the change kept), follow-up #2 (same session resumed, built → v3), revert of #2 (film.js back to before #2 → v4, source revert), revert of #1 (only film.js rewritten). **NOT verified:** a real `claude` (the exact stream-json shapes of 2.1.335 were read from its help and docs, not from a real run), the real cost and how well Sonnet edits a film, the VOICE=1 path and the second pass, the 15-minute limit on a real run, `--restricted` really refusing a path outside the folder.
  - **Or the Claude login of this machine (built 2026-12-04, owner's request: use his Claude Pro, not an API key).** Settings → Code films → "Claude ที่ใช้แก้ฟิล์ม": **Anthropic API key** (default) or **ล็อกอิน Claude ของเครื่องนี้ (Pro/Max)** (`codeFilmClaudeAuth` = `apikey` | `login`). In login mode the app gives claude NO credential (the same inherited variables are removed and no key is added: `claudeEnv("")`), so claude uses the login stored for this Windows user by `claude auth login` (run once in PowerShell; the api and worker run as the same user). Readiness asks `claude auth status --json` (`loggedIn`, `authMethod`; cached 30 s) and the film page / POST say "not signed in: run `claude auth login`" until it is; `GET /code-films/claude-auth` (fresh check) feeds a status line with "ตรวจอีกครั้ง" in Settings. **Money:** an edit records `code_film_edits.auth`; a login edit skips the daily limit and is not counted in it (`SpendCodeFilmEditsSince` counts `auth = 'apikey'` only); its `cost_usd` is Claude Code's API-equivalent estimate, shown as "มูลค่าประมาณ $x (โควตา Claude)"; `--max-budget-usd` stays as a cap on how much quota one request uses. A usage-limit or not-signed-in error result is turned into a Thai sentence that says what to do (`claudeAccountReason`). It shares the quota the owner uses for Claude itself. Existing DBs need `ALTER TABLE code_film_edits ADD COLUMN IF NOT EXISTS auth text NOT NULL DEFAULT 'apikey' CHECK (auth IN ('apikey', 'login'));` (**applied to the dev DB 2026-12-04**) before api and worker restart. **Verified:** unit tests (no credential in login mode, the setting, parsing the status loosely, the error mapping), `TestCodeFilmEditLoginAgainstPostgres` (throwaway DB, fake claude: not signed in → problem and 422; signed in → ready with no key, the edit runs under a $0.01 daily cap, stored as login, the fake saw no key, not counted; the usage-limit message), `go test ./...`, `tsc`; the branch api against the dev DB with the REAL `claude auth status` (this machine is not signed in): `GET /code-films/claude-auth` and mars-water's `editProblem` say so and POST is a 422 (nothing queued). **NOT verified:** the Settings radio and status line on screen (the owner's api was running main), a real signed-in `claude -p` (whether `--restricted` keeps reading the stored login, the real shape of a signed-in status and of a usage-limit result), how much quota an edit uses.
  - **First real edit (owner, 2026-12-05, login mode, mars-water edit #1, "ทำเวอร์ชั่นภาษาอังกฤษ ทั้งเสียงพากย์และซับไทเทิล").** Read from the edit's log and the folder (the assistant only read, ran nothing).
    - *Login mode works for real:* signed in with `claude auth login`, no key passed, `auth = 'login'`; 58 turns, Claude Code's estimate ≈ $0.84 (quota of the subscription, nothing billed). So `--restricted` does keep reading the stored login.
    - *What Claude did:* it REPLACED the film's language instead of adding one: `vo/lines.json` is now English (each line `"voice": "en-US-AriaNeural"`, `"lang": "en"`), the Thai lines were kept in `vo/lines.th.json`, and the Lemo-Opuscar speech check `tools/asr_th.py` (in the folder) now passes `language=L.get('lang','th')` to Whisper. The subtitles are English but the file is still named `subtitles_th.srt` (build.sh's name).
    - *Why it failed:* the VOICE=1 build voiced all 16 English lines (edge-tts), then `tools/asr_th.py` (faster-whisper large-v3-turbo, pass mark `ASR_TH` = 0.85, compares what it heard with the line's `say` / `text`, exits 1 on a miss; build.sh runs with `set -e`) failed 2 lines: v6 0.808 and v13 0.792, because **Whisper writes numbers as digits while `say` spells them out** ("forty-five kilometers"). The voice is right: a false alarm. The fix is the per-line `"asr"` field, an exact override of the heard text (compared case-sensitively with spaces and punctuation stripped): v6 `"asr": "Jezero Crater is 45 kilometers wide."`, v13 `"asr": "between 11 and 20 kilometers down."`; then the VO table in `film.js` must follow the new `vo/dur.json` (the second Claude pass never ran because the build failed). The edit is marked failed and, as designed, Claude's change stays in the folder (Revert #1 brings the Thai sources back; the app's earlier versions still hold the Thai film).
    - *Improvements this suggests (NOT built, owner has not picked):* put the speech check's failing lines (and readcheck's `BAD` lines) into the build error, not only the log; tell Claude in `editSystem` that a VOICE=1 build runs the speech check, that numbers are heard as digits and that the `asr` field is the override; a second language as its OWN folder (e.g. `mars-water-en`, imported as its own film) so the first film is not overwritten, and the srt named after its language.
  - **A cover image beside the poster (built 2026-12-08, owner's request).** A Comet Chalk film ships `cover.jpg`, the 1080×1920 Shorts cover that build.sh draws from `cover.js` (newer folders: earth-one-day, mars-history; mars-water has none), next to `poster.jpg` (a frame of the film). Now it is imported, kept and shown like the poster: `code_film_versions.cover` / `cover_type` (JPG or PNG, ≤ 8 MB, a bad one is a 422 on `cover`), the form field `cover` of `POST /code-films`, `GET /code-films/{id}/versions/{vid}/cover`, `coverUrl` on the film summary and the version. Both ways in pick it by the same rule: the browser (`pickFilmFiles`) and a rebuild/edit (`FilesFromDir`) take a top-level `cover.jpg|jpeg|png` (never `cover.js`, which is source). The folder-change check ignores the cover picture (build.sh writes it) but not `cover.js`; Claude's edit rules say the same. The film page has a "Cover" row (zoom and download as `<folder>-cover`); the import dialog lists it; the list card shows the cover (the poster for a film that has none), and the player uses it as its first frame. **The film page no longer has a Poster row (owner, 2026-12-08)**: the poster is still imported and stored, only the row is hidden. Existing DBs need `ALTER TABLE code_film_versions ADD COLUMN IF NOT EXISTS cover bytea, ADD COLUMN IF NOT EXISTS cover_type text NOT NULL DEFAULT '';` (the last block of `schema.sql`; **applied to the dev DB 2026-12-08**) BEFORE api and worker restart. Older versions have no cover: re-import or rebuild the film. **Verified:** unit tests (the picks, `cover.js` ignored), `TestCodeFilmAgainstPostgres` (throwaway DB, dropped: import with a cover, served as image/jpeg, a re-import without one has none), the smoke test of `lib/codeFilm.ts`, `go test ./...`, `tsc`. **NOT verified:** the Cover row and the import line on screen, a rebuild that really picks up a `cover.jpg` drawn by build.sh.

## Explicitly OUT of scope (still not built)

- TikTok / Instagram integration — after YouTube is solid
- AI-automated prompt suggestions that act on their own (auto-picking which provider/prompt to run
  — item 1e only stores the *setting*, it does not trigger anything
  automatically yet). **The script helper is the owner-approved exception** (2026-11-27): Draft, rewrite one shot and the reviewer only suggest, the owner decides, nothing is saved or spent without a click)
- Multi-language pipeline

## Conventions

- Go: standard project layout (`cmd/`, `internal/`), table-driven tests,
  `gofmt`/`golangci-lint` clean
- Commit small, working increments — don't batch multiple features into one
  commit
- Explain Go idioms briefly when introducing something non-obvious — I'm
  learning Go as we go
- Ask before adding a new external dependency
- UI: stick to Ant Design components — don't introduce Tailwind, shadcn/ui,
  or hand-rolled CSS for screens that antd already covers
- PRs target `main` directly (no stacked PRs — they mis-merge when the parent
  merges first)
