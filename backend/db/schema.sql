-- Database schema. This file is the single source of truth for the DDL:
--   * docker-compose mounts it as a Postgres init script for local dev
--   * sqlc reads it to type-check queries and generate Go models
--
-- When a real migration tool is added later, its first migration should match
-- this file exactly.

CREATE TABLE IF NOT EXISTS profiles (
    id          uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    name        text        NOT NULL,
    niche       text        NOT NULL,
    description text        NOT NULL DEFAULT '',
    -- Which Generator this profile defaults to (see internal/generate).
    -- Stores the setting only — nothing reads it automatically yet.
    provider    text        NOT NULL DEFAULT 'text',
    -- Which video style its clips use ('3d', later '2d', 'realistic'). The name
    -- only: what a style means lives in internal/studio. Checked by the API, not
    -- here, so adding a style needs no schema change. Used by fal profiles.
    video_style text        NOT NULL DEFAULT '3d',
    -- Which video model makes its clips ('kling-v3', 'veo-3.1', ...). The name
    -- only: ids, lengths and prices live in internal/studio (models.go). Checked
    -- by the API, not here. Used by fal profiles.
    video_model text        NOT NULL DEFAULT 'kling-v3',
    -- Ask the model for sound too. Off by default: Thai narration is added
    -- separately, and sound costs more.
    video_audio boolean     NOT NULL DEFAULT false,
    -- This profile's OWN look, in English (line, colours, how things are drawn): added
    -- to every picture prompt of the profile, whatever the style. Each 2D profile
    -- has its own; the style recipe only holds what all flat drawings share.
    look_notes  text        NOT NULL DEFAULT '',
    -- The voice that speaks this profile's narration (a key from internal/studio
    -- voices.go, or 'custom:<name>' for a voice the owner named); '' = none chosen.
    -- Checked by the API. Changeable at any time: shots already spoken keep their
    -- audio until they are spoken again.
    narrator_voice text     NOT NULL DEFAULT '',
    -- The kind of film this profile mostly makes (general, product, film or explainer: a scriptwriter
    -- mode). Only the format the Draft and Workflow boxes START on; each film still chooses its own.
    default_format text     NOT NULL DEFAULT 'general',
    -- How the camera behaves in the clips of its videos ('gentle' = a slow small push-in on most shots,
    -- 'static' = no movement), the default a new video starts on; each video chooses its own.
    default_camera text     NOT NULL DEFAULT 'gentle',
    -- How this channel tells a story: the tone (voice, humour, how it talks to the viewer) and the pacing
    -- (rhythm: how fast it moves, where the hook, the peak and the close fall). Free text in any language,
    -- read by the script helper (Draft, rewrite one shot, the reviewer) so every video sounds like the channel.
    story_tone  text        NOT NULL DEFAULT '',
    story_pacing text       NOT NULL DEFAULT '',
    -- Pictures may hold short text (a label, a number, a title; Thai allowed) that the prompt asks for in
    -- quotation marks. Off = no text anywhere in a picture (the studio's original rule).
    picture_text boolean    NOT NULL DEFAULT false,
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now()
);

-- A channel is one distribution target under a profile (a YouTube channel, a
-- TikTok account, ...). Phase 1 only stores the record — no platform APIs yet.
-- Deleting a profile removes its channels.
CREATE TABLE IF NOT EXISTS channels (
    id          uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    profile_id  uuid        NOT NULL REFERENCES profiles (id) ON DELETE CASCADE,
    name        text        NOT NULL,
    platform    text        NOT NULL,
    handle      text        NOT NULL DEFAULT '',
    description text        NOT NULL DEFAULT '',
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS channels_profile_id_idx ON channels (profile_id);

-- Reusable prompt templates associated with a profile. `body` is the template
-- text; Phase 1 stores it verbatim (no variable substitution yet).
CREATE TABLE IF NOT EXISTS prompt_templates (
    id          uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    profile_id  uuid        NOT NULL REFERENCES profiles (id) ON DELETE CASCADE,
    name        text        NOT NULL,
    body        text        NOT NULL,
    description text        NOT NULL DEFAULT '',
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS prompt_templates_profile_id_idx ON prompt_templates (profile_id);

-- A picture the owner uploaded from their computer, used as the starting image
-- of an image-to-video clip. Kept in Postgres for now (small JPG/PNG, capped
-- by the API); move to object storage when R2 exists. Never video.
CREATE TABLE IF NOT EXISTS images (
    id           uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    content_type text        NOT NULL,
    size_bytes   integer     NOT NULL,
    data         bytea       NOT NULL,
    created_at   timestamptz NOT NULL DEFAULT now()
);

-- The cover picture of a profile, shown beside the colour stripe in the Profiles list
-- and cards (a stored picture; NULL = none). Added here because profiles comes before
-- images in this file. The picture is deleted when replaced or removed, and with the
-- profile, only if nothing else uses it.
ALTER TABLE profiles
    ADD COLUMN IF NOT EXISTS cover_image_id uuid REFERENCES images (id) ON DELETE SET NULL;

-- A profile's cast: the recurring characters, objects and places its pictures
-- keep the same (the "Look" tab). Each member has a role, a name (used in the
-- prompt so the image model knows which picture is who), an optional note
-- ("red kit", "cap open") and 1-4 pictures of itself. The owner ticks which
-- members appear when a picture is made. Removed with the profile. (This
-- replaced profile_reference_images, where the pictures were one flat list.)
CREATE TABLE IF NOT EXISTS cast_members (
    id         uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    profile_id uuid        NOT NULL REFERENCES profiles (id) ON DELETE CASCADE,
    -- hero = the lead character, costar = another character (person, animal),
    -- prop = an object, place = a location, style = an example frame of the
    -- profile's drawing style (its line, colours; never its content).
    role       text        NOT NULL CHECK (role IN ('hero', 'costar', 'prop', 'place', 'style')),
    name       text        NOT NULL,
    note       text        NOT NULL DEFAULT '',
    position   smallint    NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS cast_members_profile_id_idx ON cast_members (profile_id);

CREATE TABLE IF NOT EXISTS cast_member_images (
    cast_id  uuid     NOT NULL REFERENCES cast_members (id) ON DELETE CASCADE,
    image_id uuid     NOT NULL REFERENCES images (id) ON DELETE CASCADE,
    position smallint NOT NULL CHECK (position BETWEEN 1 AND 4),
    PRIMARY KEY (cast_id, position),
    UNIQUE (cast_id, image_id)
);

-- One request to make keyframe pictures (the starting image of a clip) with an
-- image model. Like a generation it is created pending and finished by the
-- worker; the pictures it made are in keyframe_images. `prompt` is exactly what
-- was sent (the profile's style wording already added). Removed with its profile.
CREATE TABLE IF NOT EXISTS keyframes (
    id         uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    profile_id uuid        NOT NULL REFERENCES profiles (id) ON DELETE CASCADE,
    prompt     text        NOT NULL,
    -- Key of the image model chosen (internal/studio), e.g. 'nano-banana'.
    model      text        NOT NULL,
    -- The shape of the pictures asked for (the video's); each is cut to exactly it when stored.
    aspect     text        NOT NULL DEFAULT '9:16',
    -- How many pictures were asked for, and how many reference pictures went
    -- with the request (0 = made from the text alone).
    count      smallint    NOT NULL,
    reference_count smallint NOT NULL DEFAULT 0,
    -- Pictures of the SAME scene to keep (the other shots of a video), sent
    -- before the profile's reference pictures; reference_count includes them.
    -- Not a foreign key: a picture deleted meanwhile is just skipped.
    extra_image_ids uuid[] NOT NULL DEFAULT '{}',
    -- The cast members' pictures that went with the request (the ones the owner
    -- ticked), sent after the scene pictures, in this order. Stored so the worker
    -- sends exactly what the prompt describes even if the cast changes meanwhile.
    -- Not a foreign key, like extra_image_ids. reference_count includes them.
    cast_image_ids uuid[] NOT NULL DEFAULT '{}',
    -- What the pictures are for, so the dialog can show the latest request again
    -- when it is reopened: 'shot:<shot id>:start' or 'shot:<shot id>:end'. Empty
    -- (the Generate dialog) = the request is thrown away when the dialog closes.
    -- Not a foreign key: a request of a shot that no longer exists is swept away
    -- (with the pictures nothing uses) the next time a request is made.
    context    text        NOT NULL DEFAULT '',
    status     text        NOT NULL,
    error      text        NOT NULL DEFAULT '',
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS keyframes_profile_id_idx ON keyframes (profile_id);
CREATE INDEX IF NOT EXISTS keyframes_context_idx ON keyframes (profile_id, context) WHERE context <> '';

CREATE TABLE IF NOT EXISTS keyframe_images (
    keyframe_id uuid     NOT NULL REFERENCES keyframes (id) ON DELETE CASCADE,
    image_id    uuid     NOT NULL REFERENCES images (id) ON DELETE CASCADE,
    position    smallint NOT NULL,
    PRIMARY KEY (keyframe_id, position)
);

CREATE INDEX IF NOT EXISTS keyframe_images_image_id_idx ON keyframe_images (image_id);

-- A video: an ordered list of shots under a profile (Phase 4 item 3). The
-- owner chooses how many shots and how long each is. Removed with its profile.
CREATE TABLE IF NOT EXISTS videos (
    id         uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    profile_id uuid        NOT NULL REFERENCES profiles (id) ON DELETE CASCADE,
    title      text        NOT NULL,
    -- The place all shots happen in (English, for the models) and its Thai twin: ONE
    -- sentence or two, put in front of the picture prompt of every shot when its
    -- picture is made, so it is edited here once, not in every shot. Empty on a
    -- video made before this existed (its shots then carry the scene in their own
    -- picture prompts) and on one made without a draft.
    scene      text        NOT NULL DEFAULT '',
    scene_th   text        NOT NULL DEFAULT '',
    -- The video model (a studio.ModelKey) and whether its clips have sound, chosen
    -- when the video is made. The profile's own setting is only the default offered
    -- there, so changing it later does not touch a video already made.
    video_model text       NOT NULL DEFAULT 'kling-v3',
    video_audio boolean    NOT NULL DEFAULT false,
    -- The shape of the frame ('9:16', '16:9', '1:1', '3:4', '4:3'), chosen when the video is made and
    -- applied to its pictures (cut to exactly this shape) and to the clips of the models that can be told
    -- a shape. The others follow the picture. See internal/studio/aspect.go.
    aspect      text       NOT NULL DEFAULT '9:16',
    -- How the camera behaves in its clips: 'gentle' (a slow small push-in on most shots) or 'static'. It only
    -- changes what the script helper writes as each shot's camera sentence; chosen when the video is made.
    camera      text       NOT NULL DEFAULT 'gentle',
    -- What the owner typed as the topic of the AI draft (the idea / plot it was written from), kept so the
    -- video page can show it; it is read-only (changing it would not change the shots). '' for a video made
    -- by hand or before this existed.
    topic       text       NOT NULL DEFAULT '',
    -- The format the AI draft was written in (general, product, film, explainer, review, singletake); '' for a video
    -- made by hand or before this existed. A workflow started later reads it to know what kind of video this is.
    mode        text       NOT NULL DEFAULT '',
    -- An explainer made by a model whose people speak inside the clip (Gemini Omni): the narration is spoken as an
    -- unseen narrator's voice-over, not by a person on screen.
    voiceover   boolean    NOT NULL DEFAULT false,
    -- The sound of the video's own place, for a model that makes its own sound (Gemini Omni): one English sentence
    -- (and its Thai twin) put at the end of every clip prompt of the shots in that place, so the shots sound alike.
    -- '' = the default (see generate.OmniPrompt). A place of its own (video_scenes) has its own sound.
    scene_sound    text    NOT NULL DEFAULT '',
    scene_sound_th text    NOT NULL DEFAULT '',
    -- Music inside the clip (Gemini Omni). Off = every clip is asked for no music (music is added in the editor,
    -- one track for the whole video). Only a one-clip video (review, single take) may turn it on.
    music       boolean    NOT NULL DEFAULT false,
    -- The cast the shots were last written or fitted for (a signature of its members and call names, see
    -- videos.castSignature). When the cast differs, the screen offers "ปรับบทตามนักแสดง". '' = never.
    cast_sig    text       NOT NULL DEFAULT '',
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS videos_profile_id_idx ON videos (profile_id);

-- The places of a video that happens in more than one (a short film). Each scene is the PLACE only
-- (English for the picture model, Thai for the owner, like videos.scene) with an optional picture of it
-- that goes along as the reference of the same place; a shot names its scene (video_shots.scene_id).
-- A shot with no scene uses the video's own scene (videos.scene), so a video with ONE place needs no
-- rows here and older videos work as they did. Removed with its video.
CREATE TABLE IF NOT EXISTS video_scenes (
    id         uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    video_id   uuid        NOT NULL REFERENCES videos (id) ON DELETE CASCADE,
    position   smallint    NOT NULL,
    -- A short label for the owner ("สนามแบด"); may be empty.
    name       text        NOT NULL DEFAULT '',
    scene      text        NOT NULL DEFAULT '',
    scene_th   text        NOT NULL DEFAULT '',
    -- The sound of this place (like videos.scene_sound), for every shot that happens here.
    sound      text        NOT NULL DEFAULT '',
    sound_th   text        NOT NULL DEFAULT '',
    image_id   uuid        REFERENCES images (id) ON DELETE SET NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS video_scenes_video_id_idx ON video_scenes (video_id);

-- A cast member either belongs to the PROFILE (video_id NULL: the owner's library of recurring
-- subjects, offered for import) or to ONE VIDEO (video_id set: who appears in that film). A video
-- member keeps profile_id too (the video's profile) so the picture-request checks still work. A
-- video's cast is removed with the video; the profile's library with the profile.
ALTER TABLE cast_members
    ADD COLUMN IF NOT EXISTS video_id uuid REFERENCES videos (id) ON DELETE CASCADE;
CREATE INDEX IF NOT EXISTS cast_members_video_id_idx ON cast_members (video_id) WHERE video_id IS NOT NULL;

-- The words the English prompts use for this member ("the older sister"): English only, one per member
-- of a library or of a video. '' = the role's own words ("the lead character", "another character").
ALTER TABLE cast_members
    ADD COLUMN IF NOT EXISTS call_name text NOT NULL DEFAULT '';

-- One shot of a video: the editable PLAN (prompt, length, starting picture).
-- Every press of Generate on it makes a normal row in `generations` (see
-- generations.shot_id), so retakes keep their history and cost. At most 12 per
-- video and 3-15 seconds each (fal's range). The position is unique per video;
-- the constraint is deferred so a reorder can swap positions inside one
-- transaction.
CREATE TABLE IF NOT EXISTS video_shots (
    id         uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    video_id   uuid        NOT NULL REFERENCES videos (id) ON DELETE CASCADE,
    position   smallint    NOT NULL CHECK (position BETWEEN 1 AND 12),
    prompt     text        NOT NULL DEFAULT '',
    -- What the starting PICTURE should show (for Make with AI), kept with the plan
    -- so a drafted shot arrives with it filled in and it is not lost when the
    -- dialog closes. Not sent to the clip model, so changing it does not clear
    -- the approval.
    picture_prompt text    NOT NULL DEFAULT '',
    -- What changes between the starting picture and the END picture (only the
    -- subject's pose or position: the camera and room stay exactly the same).
    -- '' for a shot that has no end picture. Kept so a drafted shot arrives with
    -- it; the same note about the approval applies as for picture_prompt.
    end_picture_prompt text NOT NULL DEFAULT '',
    -- The owner's Thai versions of the three prompts above. The owner writes and
    -- edits these; the English ones are what the models receive (their pages do
    -- not promise Thai), made from the Thai by the translation helper. Kept so
    -- the owner can always read and change what a shot says in Thai. Not sent to
    -- any model, so they never affect the approval.
    prompt_th text NOT NULL DEFAULT '',
    picture_prompt_th text NOT NULL DEFAULT '',
    end_picture_prompt_th text NOT NULL DEFAULT '',
    -- What the narrator says over this shot, in Thai (the voice reads Thai
    -- directly, so there is no English twin). Never sent to a picture or video
    -- model, so it never affects the approval; the voice-over is made from it
    -- (shot_audio) and the shot's length can follow the audio.
    narration_th text NOT NULL DEFAULT '',
    seconds    smallint    NOT NULL DEFAULT 5 CHECK (seconds BETWEEN 3 AND 30),
    -- The picture the shot starts from: a link, or an uploaded/made one (at
    -- most one of the two is set). Both empty = text-to-video.
    image_url  text        NOT NULL DEFAULT '',
    image_id   uuid            REFERENCES images (id) ON DELETE SET NULL,
    -- The picture the clip should END on (fal's end_image_url): the clip flows
    -- from the starting picture to this one, so it only works when the two
    -- differ in the subject's pose and nothing else (same camera, same room).
    -- A stored picture only, and only with a starting picture.
    end_image_id uuid          REFERENCES images (id) ON DELETE SET NULL,
    -- The owner looked at the storyboard and OKed this plan, so it may be made
    -- in bulk. Changing the prompt, length or picture clears it (UpdateShot).
    approved   boolean     NOT NULL DEFAULT false,
    -- '' = an ordinary clip made by the video's model. A lip-sync model key (see
    -- studio/lipsync.go) makes this a TALKING shot: its starting picture and its
    -- voice-over go to that model and the clip is as long as the audio.
    lipsync_model text     NOT NULL DEFAULT '',
    -- Who is IN this shot, as ids of the video's cast members (the reference pictures a clip is given):
    -- NULL = the whole cast of the video (what it was before this column), '{}' = nobody.
    cast_ids    uuid[],
    -- Which pictures a Gemini Omni clip is given: 'auto' = the shot's first frame, plus the cast's reference pictures when
    -- the clip is 10 s or less (Google refuses a longer clip with references); 'refonly' = no first frame at all, only the
    -- references with Omni's reference_to_video mode, the opening scene told in words (no 10 s limit).
    clip_refs   text        NOT NULL DEFAULT 'auto' CHECK (clip_refs IN ('auto', 'refonly')),
    -- The shot as an ordered list of BEATS, each [{"prompt": English, "promptTh": Thai, "seconds": n}], for a
    -- clip that cuts between views inside one take (Kling 4.0 multi_prompt: one start picture, a prompt and
    -- a length per beat). '[]' = an ordinary shot (prompt + seconds as before). When it is set, the shot's
    -- seconds are the sum of the beats and its prompt their texts in order (kept so lists and checks work).
    beats      jsonb       NOT NULL DEFAULT '[]',
    -- The scene (place) this shot happens in; NULL = the video's own scene. A deleted scene sets it back to NULL.
    scene_id   uuid        REFERENCES video_scenes (id) ON DELETE SET NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (video_id, position) DEFERRABLE INITIALLY DEFERRED
);

-- The voice-over of a shot: one row per shot, replaced each time it is spoken
-- again. The audio is kept here (not just the fal link, which expires after at
-- least 7 days) like pictures are, until object storage exists. `text` is exactly
-- what was spoken and `voice` the voice key, so the screen can tell when the
-- narration changed after the audio was made. duration_ms is approximate: the
-- MP3 is 128 kbps constant bitrate, so its length follows from its size.
CREATE TABLE IF NOT EXISTS shot_audio (
    shot_id      uuid        PRIMARY KEY REFERENCES video_shots (id) ON DELETE CASCADE,
    voice        text        NOT NULL,
    text         text        NOT NULL,
    content_type text        NOT NULL,
    size_bytes   integer     NOT NULL,
    duration_ms  integer     NOT NULL,
    data         bytea       NOT NULL,
    created_at   timestamptz NOT NULL DEFAULT now()
);

-- One run of a prompt template through the AI provider. An immutable record:
-- the exact prompt that was sent, what came back, and which provider/model
-- produced it. Kept even if the source template is later deleted (the link is
-- nulled); removed with its profile.
CREATE TABLE IF NOT EXISTS generations (
    id                 uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    profile_id         uuid        NOT NULL REFERENCES profiles (id) ON DELETE CASCADE,
    prompt_template_id uuid            REFERENCES prompt_templates (id) ON DELETE SET NULL,
    input_prompt       text        NOT NULL,
    -- Public image an image-to-video clip starts from ('' = text-to-video).
    image_url          text        NOT NULL DEFAULT '',
    -- ...or an uploaded one (at most one of image_url / image_id is set).
    image_id           uuid            REFERENCES images (id) ON DELETE SET NULL,
    -- The picture the clip was asked to end on, if any (see video_shots).
    end_image_id       uuid            REFERENCES images (id) ON DELETE SET NULL,
    -- Clip length asked for (3-15 s; fal's range).
    seconds            smallint    NOT NULL DEFAULT 5 CHECK (seconds BETWEEN 3 AND 30),
    -- The shot this is an attempt at, if any. A deleted shot leaves its clips
    -- behind as ordinary clips of the profile (they were paid for).
    shot_id            uuid            REFERENCES video_shots (id) ON DELETE SET NULL,
    output             text        NOT NULL DEFAULT '',
    -- 'text' -> `output` is the generated text; 'video' -> `output` is a URL.
    output_kind        text        NOT NULL DEFAULT 'text',
    status             text        NOT NULL,
    error              text        NOT NULL DEFAULT '',
    provider           text        NOT NULL,
    model              text        NOT NULL DEFAULT '',
    -- The video model (studio.ModelKey) and sound setting this clip was ASKED for,
    -- copied from its video (or, for a clip made from a template, from the profile)
    -- when it was queued. Price, spending limit and labels read these, never the
    -- profile's current setting. `model` above is what the provider reports.
    video_model        text        NOT NULL DEFAULT 'kling-v3',
    video_audio        boolean     NOT NULL DEFAULT false,
    -- The frame shape of its video, for the models that are told one (Veo, Seedance).
    aspect             text        NOT NULL DEFAULT '9:16',
    -- The beats this clip was asked for, [{"prompt": English with the style wording, "seconds": n}], copied from
    -- its shot when queued ([] = one prompt). The worker sends them as multi_prompt (Kling 4.0).
    beats              jsonb       NOT NULL DEFAULT '[]',
    -- fal's id for the request that made this clip (set when the job is sent;
    -- '' for text-only runs and clips made before this column existed). It is
    -- the key for looking the real bill up in fal's billing events.
    fal_request_id     text        NOT NULL DEFAULT '',
    -- What fal actually charged, in USD, once its billing events show the
    -- request (NULL = not known yet / not a fal clip).
    cost_usd           double precision,
    -- A stored COPY of the finished clip (see internal/clipstore): the absolute path of the file on the
    -- machine that runs api + worker, and when it expires. stored_until set + stored_path empty = the
    -- file has expired (the row and its provider link stay). NULL = never stored.
    stored_path        text        NOT NULL DEFAULT '',
    stored_until       timestamptz,
    created_at         timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS generations_profile_id_idx ON generations (profile_id);

-- The take the owner picked as THE clip of a shot (any attempt, not just the
-- newest). NULL means "the newest successful attempt". Added here, after
-- generations, because generations point back at video_shots (shot_id): the two
-- tables reference each other. A deleted attempt just clears the choice.
ALTER TABLE video_shots
    ADD COLUMN IF NOT EXISTS chosen_generation_id uuid REFERENCES generations (id) ON DELETE SET NULL;

-- Global key/value settings — provider credentials and the like. One row per
-- key, not duplicated per profile. The API whitelists which keys it accepts.
CREATE TABLE IF NOT EXISTS settings (
    key        text        PRIMARY KEY,
    value      text        NOT NULL DEFAULT '',
    updated_at timestamptz NOT NULL DEFAULT now()
);

-- A YouTube connection for one channel (Phase 2 item 3). One row per channel
-- (channel_id is the PK), created by the OAuth callback and refreshed as the
-- access token expires. Tokens are stored as-is, same posture as the API key
-- in `settings`. Removed with its channel.
CREATE TABLE IF NOT EXISTS youtube_accounts (
    channel_id         uuid        PRIMARY KEY REFERENCES channels (id) ON DELETE CASCADE,
    -- The connected YouTube channel, for display ("Connected as ...").
    youtube_channel_id text        NOT NULL DEFAULT '',
    youtube_title      text        NOT NULL DEFAULT '',
    access_token       text        NOT NULL,
    -- Empty only if Google withheld it (it is returned on first consent with
    -- access_type=offline; we force prompt=consent to always get one).
    refresh_token      text        NOT NULL DEFAULT '',
    token_expiry       timestamptz NOT NULL,
    scope              text        NOT NULL DEFAULT '',
    connected_at       timestamptz NOT NULL DEFAULT now(),
    updated_at         timestamptz NOT NULL DEFAULT now()
);

-- One successful publish of a video generation to a connected YouTube
-- channel. History, not state — a generation can be published more than once
-- (e.g. to different channels). Removed with its generation or channel.
CREATE TABLE IF NOT EXISTS youtube_uploads (
    id               uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    generation_id    uuid        NOT NULL REFERENCES generations (id) ON DELETE CASCADE,
    channel_id       uuid        NOT NULL REFERENCES channels (id) ON DELETE CASCADE,
    youtube_video_id text        NOT NULL,
    privacy          text        NOT NULL,
    title            text        NOT NULL,
    created_at       timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS youtube_uploads_generation_id_idx ON youtube_uploads (generation_id);

-- Shopee products for affiliate baskets (Phase 3). A CENTRAL catalog: a
-- product belongs to no profile or channel, so one product can ride on clips
-- from any profile and its link/price is edited in one place. Entered by hand
-- for now; shopee_shop_id/item_id are parsed from shopee_url (internal/shopee)
-- so the same product is not added twice and an API client can use them later.
CREATE TABLE IF NOT EXISTS products (
    id             uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    name           text        NOT NULL,
    shopee_url     text        NOT NULL,
    shopee_shop_id bigint,
    shopee_item_id bigint,
    -- The owner's own tracked affiliate link, pasted from Shopee. Empty until
    -- they have one.
    affiliate_url  text        NOT NULL DEFAULT '',
    -- Whole baht, informational only. 0 = not set.
    price_thb      integer     NOT NULL DEFAULT 0 CHECK (price_thb >= 0),
    note           text        NOT NULL DEFAULT '',
    created_at     timestamptz NOT NULL DEFAULT now(),
    updated_at     timestamptz NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX IF NOT EXISTS products_shopee_ids_idx
    ON products (shopee_shop_id, shopee_item_id)
    WHERE shopee_shop_id IS NOT NULL AND shopee_item_id IS NOT NULL;

-- Pictures of a product, as it really looks: several angles and states (cap
-- closed, cap open, in a hand). They go to the image model as reference pictures
-- when a shot's picture is made, so the product on screen is the real one. A
-- label says what state the picture shows ("cap open"): an edit model copies the
-- state of its reference, so a shot that needs an open cap needs a picture with
-- one. At most 4 (position 1-4). Removed with the product.
-- The catalog product a video is about (a product or review video): its pictures go to a model that takes
-- reference pictures (Gemini Omni). Added here, after products, because videos comes first.
ALTER TABLE videos
    ADD COLUMN IF NOT EXISTS product_id uuid REFERENCES products (id) ON DELETE SET NULL;

CREATE TABLE IF NOT EXISTS product_images (
    product_id uuid     NOT NULL REFERENCES products (id) ON DELETE CASCADE,
    image_id   uuid     NOT NULL REFERENCES images (id) ON DELETE CASCADE,
    position   smallint NOT NULL CHECK (position BETWEEN 1 AND 4),
    label      text     NOT NULL DEFAULT '',
    PRIMARY KEY (product_id, position),
    UNIQUE (product_id, image_id)
);

-- Products pinned to a clip (a generation) — at most two. `position` (1 or 2)
-- is the pin order and, with the primary key, is what enforces the cap in the
-- database: a third product has no free position. A product that is pinned
-- somewhere can't be deleted (RESTRICT); a deleted clip just drops its pins.
CREATE TABLE IF NOT EXISTS generation_products (
    generation_id uuid     NOT NULL REFERENCES generations (id) ON DELETE CASCADE,
    product_id    uuid     NOT NULL REFERENCES products (id) ON DELETE RESTRICT,
    position      smallint NOT NULL CHECK (position BETWEEN 1 AND 2),
    PRIMARY KEY (generation_id, position),
    UNIQUE (generation_id, product_id)
);

CREATE INDEX IF NOT EXISTS generation_products_product_id_idx ON generation_products (product_id);

-- Login sessions for the single admin user. We store only a SHA-256 hash of
-- the session token, so a leak of this table does not expose live sessions.
CREATE TABLE IF NOT EXISTS sessions (
    token_hash bytea       PRIMARY KEY,
    created_at timestamptz NOT NULL DEFAULT now(),
    expires_at timestamptz NOT NULL
);

CREATE INDEX IF NOT EXISTS sessions_expires_at_idx ON sessions (expires_at);

-- A workflow takes an idea through the steps that come after a draft (cast, scene,
-- the pictures of every shot) up to the button that makes the clips. Semi-manual for
-- now: the screen drives it, and each paid step asks first. The draft itself is an
-- ordinary video (video_id), so everything done here can also be done by hand in the
-- Videos tab. `state` is what the screen keeps between visits (the cast proposed and
-- chosen, the scene options and the chosen one, which shot pictures were requested);
-- the server only stores it. One workflow per video; removed with its profile; the
-- video survives a deleted workflow, and the workflow survives a deleted video
-- (video_id then becomes NULL).
CREATE TABLE IF NOT EXISTS workflows (
    id         uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    profile_id uuid        NOT NULL REFERENCES profiles (id) ON DELETE CASCADE,
    video_id   uuid        UNIQUE REFERENCES videos (id) ON DELETE SET NULL,
    -- What the owner typed: a topic, an idea or a synopsis.
    idea       text        NOT NULL,
    state      jsonb       NOT NULL DEFAULT '{}',
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS workflows_profile_id_idx ON workflows (profile_id);

-- A "code film": a finished short film made OUTSIDE this app (the Lemo-Opuscar Claude
-- Code plugin renders it in code, mixes the sound and burns in the subtitles). Phase 1
-- only imports, plays and posts it. `folder` is the film's folder name (e.g.
-- "mars-water"); with the Settings key codeFilmRoot it says where the source lives on
-- the owner's machine (phase 2 runs its build.sh there). `status` is 'ready' for an
-- imported film; phase 2 adds 'building' / 'failed'. One film per folder per profile:
-- importing the same folder again adds a VERSION.
CREATE TABLE IF NOT EXISTS code_films (
    id         uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    profile_id uuid        NOT NULL REFERENCES profiles (id) ON DELETE CASCADE,
    folder     text        NOT NULL,
    title      text        NOT NULL,
    status     text        NOT NULL DEFAULT 'ready',
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (profile_id, folder)
);

-- One import (later: one rebuild) of a code film. The mp4 is kept on the clip store's
-- disk with NO expiry (owner's decision 2026-12-04: a film is finished work); the
-- poster and the text files are kept in the row. `source` says how the version came
-- ('import'; phase 2: 'build'); build_log, loudness_lufs and readcheck are filled by
-- phase 2's build job and stay empty for an import.
CREATE TABLE IF NOT EXISTS code_film_versions (
    id            uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    film_id       uuid        NOT NULL REFERENCES code_films (id) ON DELETE CASCADE,
    number        integer     NOT NULL,
    source        text        NOT NULL DEFAULT 'import',
    video_path    text        NOT NULL,
    video_name    text        NOT NULL,
    size_bytes    bigint      NOT NULL,
    duration_ms   integer     NOT NULL DEFAULT 0,
    width         integer     NOT NULL DEFAULT 0,
    height        integer     NOT NULL DEFAULT 0,
    poster        bytea,
    poster_type   text        NOT NULL DEFAULT '',
    srt           text        NOT NULL DEFAULT '',
    srt_name      text        NOT NULL DEFAULT '',
    treatment     text        NOT NULL DEFAULT '',
    facts         text        NOT NULL DEFAULT '',
    credits       text        NOT NULL DEFAULT '',
    build_log     text        NOT NULL DEFAULT '',
    loudness_lufs double precision,
    readcheck     text        NOT NULL DEFAULT '',
    created_at    timestamptz NOT NULL DEFAULT now(),
    UNIQUE (film_id, number)
);

-- A YouTube upload is of a generation OR of a code film version (exactly one).
ALTER TABLE youtube_uploads
    ALTER COLUMN generation_id DROP NOT NULL,
    ADD COLUMN IF NOT EXISTS code_film_version_id uuid REFERENCES code_film_versions (id) ON DELETE CASCADE,
    ADD COLUMN IF NOT EXISTS synthetic boolean;
ALTER TABLE youtube_uploads DROP CONSTRAINT IF EXISTS youtube_uploads_one_source;
ALTER TABLE youtube_uploads
    ADD CONSTRAINT youtube_uploads_one_source CHECK (num_nonnulls(generation_id, code_film_version_id) = 1);
CREATE INDEX IF NOT EXISTS youtube_uploads_code_film_version_id_idx ON youtube_uploads (code_film_version_id) WHERE code_film_version_id IS NOT NULL;

-- Code films phase 2 (2026-12-04): rebuilding a film from the app. A worker job runs `sh build.sh`
-- in codeFilmRoot + folder; a successful build adds a version (source 'build').
-- code_films.status: 'ready' | 'building' | 'failed' (the LAST build's outcome; the versions stay).
-- build_log: the output of the build running now or run last (capped, its end kept);
-- build_error: why the last build failed ('' = it did not); build_voice: it ran with VOICE=1.
-- code_film_versions.folder_changes: source files the owner changed in the folder WHILE the
-- build ran ('' = none), so the film may not match the folder.
ALTER TABLE code_films
    ADD COLUMN IF NOT EXISTS build_log text NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS build_error text NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS build_voice boolean NOT NULL DEFAULT false,
    ADD COLUMN IF NOT EXISTS build_started_at timestamptz,
    ADD COLUMN IF NOT EXISTS build_finished_at timestamptz;
ALTER TABLE code_film_versions ADD COLUMN IF NOT EXISTS folder_changes text NOT NULL DEFAULT '';

-- Code films: a cover image (2026-12-08). A Comet Chalk film ships cover.jpg, the 1080x1920 Shorts cover
-- (build.sh draws it from cover.js), beside poster.jpg (a frame of the film). Both are kept in the version's row.
ALTER TABLE code_film_versions ADD COLUMN IF NOT EXISTS cover bytea, ADD COLUMN IF NOT EXISTS cover_type text NOT NULL DEFAULT '';

-- Code films phase 3 (2026-12-04): edit a film from the web. Each request runs Claude Code headless
-- (`claude -p`, restricted to file tools) in codeFilmRoot + folder, then the phase 2 build; the result is a
-- new version (version_id). kind 'revert' puts the folder back as it was before another edit (reverts_id)
-- and builds again. snapshot: a zip of the folder's source files taken just before this edit ran (what a
-- revert of it restores). session_id: Claude's conversation, continued by a follow-up (parent_id).
-- cost_usd: what Claude's JSON reported (NULL until it ends); budget_usd: the cap it was given, counted in
-- the daily limit while the cost is not known yet.
CREATE TABLE IF NOT EXISTS code_film_edits (
    id            uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    film_id       uuid        NOT NULL REFERENCES code_films (id) ON DELETE CASCADE,
    number        integer     NOT NULL,
    kind          text        NOT NULL DEFAULT 'edit' CHECK (kind IN ('edit', 'revert')),
    request       text        NOT NULL DEFAULT '',
    parent_id     uuid        REFERENCES code_film_edits (id) ON DELETE SET NULL,
    reverts_id    uuid        REFERENCES code_film_edits (id) ON DELETE SET NULL,
    status        text        NOT NULL DEFAULT 'queued' CHECK (status IN ('queued', 'editing', 'building', 'done', 'failed')),
    session_id    text        NOT NULL DEFAULT '',
    model         text        NOT NULL DEFAULT '',
    reply         text        NOT NULL DEFAULT '',
    cost_usd      double precision,
    budget_usd    double precision NOT NULL DEFAULT 0,
    turns         integer     NOT NULL DEFAULT 0,
    log           text        NOT NULL DEFAULT '',
    changed_files text        NOT NULL DEFAULT '',
    voice         boolean     NOT NULL DEFAULT false,
    snapshot      bytea,
    version_id    uuid        REFERENCES code_film_versions (id) ON DELETE SET NULL,
    error         text        NOT NULL DEFAULT '',
    created_at    timestamptz NOT NULL DEFAULT now(),
    started_at    timestamptz,
    finished_at   timestamptz,
    UNIQUE (film_id, number)
);
CREATE INDEX IF NOT EXISTS code_film_edits_created_at_idx ON code_film_edits (created_at);
-- code_films.status gains 'editing' (Claude is changing the folder; then 'building' as in phase 2).

-- Code films edits can use the Claude login of the machine (a Pro/Max subscription) instead of the API key:
-- 'apikey' (billed to the key, counted in the daily limit) or 'login' (the subscription's quota; cost_usd is
-- then only Claude Code's API-equivalent estimate and is not counted in the daily limit).
ALTER TABLE code_film_edits ADD COLUMN IF NOT EXISTS auth text NOT NULL DEFAULT 'apikey' CHECK (auth IN ('apikey', 'login'));
