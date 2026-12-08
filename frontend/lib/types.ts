import type { Beat } from "./beats";
// Domain types for Phase 1. These mirror what the Go backend will eventually
// return over REST/JSON, so keep them in sync with the backend's sqlc models
// once that exists.

/** Generator a profile defaults to. Keep in sync with generate.Providers() on
 *  the backend. */
export type ProviderKey = "text" | "fal" | "google";

export const PROVIDER_OPTIONS: { value: ProviderKey; label: string }[] = [
  { value: "text", label: "Text — prompt only, no cost" },
  { value: "fal", label: "fal.ai video (Kling, Veo, Seedance)" },
  { value: "google", label: "Google video (Gemini Omni)" },
];

/** Whether a profile with this generator makes video (and the pictures for it). Mirrors generate.MakesVideo. */
export const makesVideo = (p: string): boolean => p === "fal" || p === "google";

/** Short form of a generator for tight places (roster rows, slate fields). */
export const providerShort = (v: string) =>
  v === "fal" ? "fal.ai video" : v === "google" ? "Google video" : v === "text" ? "Text only" : v;

/** How a profile's video clips look. Keep in sync with the recipes in
 *  backend/internal/studio — a new style is added there and here. Only used by
 *  profiles whose generator is fal. */
export type VideoStyle = "3d" | "realistic" | "2d";

export const VIDEO_STYLE_OPTIONS: { value: VideoStyle; label: string }[] = [
  { value: "3d", label: "3D (Pixar-like)" },
  { value: "realistic", label: "Realistic (product / live action)" },
  { value: "2d", label: "2D flat vector (educational)" },
];

export const DEFAULT_VIDEO_STYLE: VideoStyle = "3d";

/** Which model makes a profile's clips. Keep in sync with the registry in
 *  backend/internal/studio/models.go — a new model is added there and here. */
export type VideoModel =
  | "kling-v3"
  | "veo-3.1"
  | "veo-3.1-fast"
  | "kling-4"
  | "seedance-2"
  | "seedance-2-fast"
  | "gemini-omni-1.2";

export const VIDEO_MODEL_OPTIONS: { value: VideoModel; label: string; provider: "fal" | "google" }[] = [
  { value: "kling-v3", label: "Kling v3 Standard", provider: "fal" },
  { value: "veo-3.1", label: "Veo 3.1", provider: "fal" },
  { value: "veo-3.1-fast", label: "Veo 3.1 Fast", provider: "fal" },
  { value: "kling-4", label: "Kling 4.0 (720p)", provider: "fal" },
  { value: "seedance-2", label: "Seedance 2.0 (720p)", provider: "fal" },
  { value: "seedance-2-fast", label: "Seedance 2.0 Fast (720p)", provider: "fal" },
  { value: "gemini-omni-1.2", label: "Gemini Omni 1.2 Flash (720p)", provider: "google" },
];

/** The models a generator makes (what the Video model list shows once the Generator is chosen). A generator
 *  that makes no video (text) lists the fal ones, which is only what is stored there. Mirrors studio.ModelsFor. */
export const videoModelsFor = (provider: string) =>
  VIDEO_MODEL_OPTIONS.filter((o) => o.provider === (provider === "google" ? "google" : "fal"));

/** The model a profile of this generator starts with (the first of its list; fal starts on Kling v3). */
export const firstVideoModelFor = (provider: string): VideoModel => videoModelsFor(provider)[0].value;

/** Models whose people speak INSIDE the clip (Gemini Omni): they have no separate voice-over, no sound switch
 *  (the sound is always there) and no talking-shot mode. Mirrors VideoModel.SpokenLines. */
export const modelSpeaks = (model: string): boolean => model === "gemini-omni-1.2";

/** Who makes a model (from the registry above). */
export const providerOfModel = (model: string): "fal" | "google" =>
  VIDEO_MODEL_OPTIONS.find((o) => o.value === model)?.provider ?? "fal";

export const DEFAULT_VIDEO_MODEL: VideoModel = "kling-v3";

export const videoModelLabel = (v: string) =>
  VIDEO_MODEL_OPTIONS.find((o) => o.value === v)?.label ?? v;

export const videoStyleLabel = (v: string) =>
  VIDEO_STYLE_OPTIONS.find((o) => o.value === v)?.label ?? v;

export interface Profile {
  id: string;
  /** Display name of the channel persona. */
  name: string;
  /** Content niche this persona targets, e.g. "retro gaming history". */
  niche: string;
  /** Free-form notes about tone, audience, do/don't. */
  description: string;
  /** Which generator this profile defaults to. */
  provider: ProviderKey;
  /** Which video style its clips use (fal profiles). */
  videoStyle: VideoStyle;
  /** The DEFAULT video model for its videos (fal profiles): offered when a video is made,
   *  where it can be changed. A video keeps the model it was made with. */
  videoModel: VideoModel;
  /** The default for whether clips have sound (fal profiles). Off by default. */
  videoAudio: boolean;
  /** This profile's OWN look in English (line, colours, how things are drawn),
   *  added to every picture prompt of the profile. */
  lookNotes: string;
  /** The voice that speaks this profile's narration: a voice key or "custom:<name>"
   *  ("" = none chosen). Can be changed at any time. */
  narratorVoice: string;
  /** The kind of film the profile mostly makes: "general", "product", "film" or "explainer". Only where the
   *  Draft and Workflow boxes START; each film still chooses its own. */
  defaultFormat: string;
  /** How the camera behaves in the clips of its videos, the default a new video starts on: "gentle" (a slow
   *  small push-in on most shots) or "static". */
  defaultCamera: string;
  /** How the channel tells a story, in the owner's words (any language): the TONE (voice, humour, how it talks
   *  to the viewer) and the PACING (rhythm: how fast it moves, where the hook, the peak and the close fall).
   *  Read by the script helper so every video sounds like the channel. "" = none. */
  storyTone: string;
  storyPacing: string;
  /** Pictures may show short text (a label, a number, a title; Thai allowed) that the picture prompt quotes
   *  exactly. Off = no text in any picture. */
  pictureText: boolean;
  /** The cover picture shown beside the colour stripe in the Profiles list and cards
   *  (GET /images/{id}); "" when none. Changed by its own call, not with ProfileInput. */
  coverImageId: string;
  /** Shown as the cover when none was uploaded: the starting picture of shot 1 of the profile's
   *  latest video that has one ("" = none). Filled in the Profiles list only. */
  autoCoverImageId: string;
  /** How many videos the profile has; only filled by the list (GET /profiles). */
  videoCount?: number;
  createdAt: string; // ISO 8601
  updatedAt: string; // ISO 8601
}

/** Fields the client sends when creating or editing a Profile. */
export type ProfileInput = Pick<
  Profile,
  "name" | "niche" | "description" | "provider" | "videoStyle" | "videoModel" | "videoAudio" | "lookNotes" | "narratorVoice" | "defaultFormat" | "defaultCamera"
> & {
  /** Left out = unchanged on the server (a caller that does not know them cannot blank them). */
  storyTone?: string;
  storyPacing?: string;
  pictureText?: boolean;
};

export interface Channel {
  id: string;
  /** The profile this channel belongs to. */
  profileId: string;
  /** Display name, e.g. "Main YouTube". */
  name: string;
  /** Target platform, e.g. "youtube", "tiktok". Free text — no integration yet. */
  platform: string;
  /** Account handle, e.g. "@retroarcadevault". */
  handle: string;
  description: string;
  createdAt: string; // ISO 8601
  updatedAt: string; // ISO 8601
}

/** Fields the client sends when creating or editing a Channel. */
export type ChannelInput = Pick<
  Channel,
  "name" | "platform" | "handle" | "description"
>;

export interface PromptTemplate {
  id: string;
  /** The profile this template belongs to. */
  profileId: string;
  /** Short label, e.g. "Cabinet deep-dive". */
  name: string;
  /** The template text, stored verbatim (no variable substitution yet). */
  body: string;
  description: string;
  createdAt: string; // ISO 8601
  updatedAt: string; // ISO 8601
}

/** Fields the client sends when creating or editing a PromptTemplate. */
export type PromptTemplateInput = Pick<
  PromptTemplate,
  "name" | "body" | "description"
>;

export interface Generation {
  id: string;
  profileId: string;
  /** "" if the source template was deleted after this run. */
  promptTemplateId: string;
  /** "" if the source template was deleted. */
  templateName: string;
  /** The exact prompt sent to the provider. */
  inputPrompt: string;
  /** Image the clip starts from (image-to-video); "" for a prompt-only run. */
  imageUrl: string;
  /** Picture uploaded from the owner's computer; "" if none. Served by GET /images/{id}. */
  imageId: string;
  /** Picture the clip was asked to end on; "" if none. */
  endImageId: string;
  /** Generated text, or — when outputKind is "video" — a URL. */
  output: string;
  outputKind: "text" | "video";
  /** Stored copy of a video clip, like ShotAttempt. */
  storedUrl: string;
  storedUntil: string;
  storedExpired: boolean;
  status: "pending" | "succeeded" | "failed";
  /** Failure message when status is "failed". */
  error: string;
  provider: string;
  model: string;
  /** Clip length asked for, in seconds. */
  seconds: number;
  /** The video shot this is an attempt at; "" for a clip made from a template. */
  shotId: string;
  /** What fal actually charged, in USD. null until fal's billing shows it, and
   *  for text-only runs and clips made before this was tracked. */
  costUsd: number | null;
  createdAt: string; // ISO 8601
}

/** Reply of POST /credits/fal/costs: bills found by that call, by generation id. */
export interface FalCosts {
  /** false when no billing key is set in Settings. */
  configured: boolean;
  costs: Record<string, number>;
  error?: string;
}

// --- Videos (Phase 4 item 3): an ordered list of shots ---

/** The most shots one video may have. Mirrors videos.MaxShots. */
export const MAX_SHOTS = 12;

/** A video as listed, with its totals. */
export interface Video {
  id: string;
  profileId: string;
  title: string;
  shotCount: number;
  totalSeconds: number;
  /** The starting picture of shot 1 (GET /images/{id}), "" when it has none (or only a pasted
   *  link). Filled in the videos list only. */
  thumbImageId: string;
  /** The place every shot happens in (English), put in front of the picture prompt of
   *  each shot when its picture is made, and its Thai twin. "" on older videos, whose
   *  shots carry the scene inside their own picture prompts. */
  scene: string;
  sceneTh: string;
  /** What that place sounds like (English, for a model that makes its own sound: Gemini Omni), and its Thai twin;
   *  "" = the default sentence. The same sentence ends every clip prompt of the shots there. */
  sceneSound: string;
  sceneSoundTh: string;
  /** Music inside the clip (a one-clip video only: review, single take). Off = the clip is asked for no music. */
  music: boolean;
  /** The model this video's clips are made with and whether they have sound. Chosen when the
   *  video is made (the profile's own setting is only the default offered then) and kept on it. */
  videoModel: VideoModel;
  videoAudio: boolean;
  /** The frame shape ("9:16", "16:9", "1:1", "3:4", "4:3"): its pictures are cut to exactly it and the
   *  clips of the models that can be told a shape are made in it. Chosen when the video is made. */
  aspect: string;
  /** How the camera behaves in its clips: "gentle" or "static". It decides the camera sentence the script helper
   *  writes for each shot (not a model field). */
  camera: string;
  /** The catalog product the video is about ("" = none). */
  productId: string;
  /** What the owner typed as the topic when the AI drafted the video ("" for a video made by hand); shown
   *  read-only on the video page. */
  topic: string;
  /** The format the AI draft was written in ("" for a video made by hand). */
  mode: string;
  /** An explainer made by a model whose people speak (Gemini Omni): the narration is read by an unseen
   *  narrator inside the clip. */
  voiceover: boolean;
  createdAt: string; // ISO 8601
  updatedAt: string; // ISO 8601
}

/** The newest attempt at a shot (a generation). */
export interface ShotAttempt {
  id: string;
  status: "pending" | "succeeded" | "failed";
  /** The clip's URL once succeeded. */
  output: string;
  error: string;
  seconds: number;
  createdAt: string; // ISO 8601
  /** Made by a lip-sync model: the clip carries the voice-over in sync with the mouth, so it is
   *  played with its own sound and never with the shot's separate voice-over. */
  talking: boolean;
  /** The stored copy on the server's disk (a path to call on the API, "" = none), when it expires, and
   *  whether it already has. Play `clipSrc(attempt)`, which prefers the copy. */
  storedUrl: string;
  storedUntil: string;
  storedExpired: boolean;
}

/** One shot of a video: the editable plan plus its newest attempt. */
/** A place of a video that happens in more than one (a short film). The place only: English for the picture
 *  model, Thai for the owner, like Video.scene, with an optional picture that goes along as the reference of the
 *  same place. A shot names its place (Shot.sceneId); no scene = the video's own scene (Video.scene). */
export interface VideoScene {
  id: string;
  position: number;
  /** A short label for the owner (may be empty). */
  name: string;
  scene: string;
  sceneTh: string;
  /** What this place sounds like (Gemini Omni clips), and its Thai twin; "" = the default sentence. */
  sound: string;
  soundTh: string;
  /** A stored picture of the place (GET /images/{id}), "" when none. */
  imageId: string;
}

export interface Shot {
  id: string;
  videoId: string;
  /** The place this shot happens in (a VideoScene id); "" = the video's own scene. */
  sceneId: string;
  /** 1-based position in the video. */
  position: number;
  prompt: string;
  /** What the starting picture should show (Make with AI uses it). Not sent to
   *  the clip model, so editing it does not clear the shot's OK. */
  picturePrompt: string;
  /** What changes by the END picture (a pose or position only); "" for none. */
  endPicturePrompt: string;
  /** The owner's Thai versions of the three prompts (what is read and edited);
   *  the English ones are what the models receive. */
  promptTh: string;
  picturePromptTh: string;
  endPicturePromptTh: string;
  /** What the narrator says over this shot, in Thai (never sent to a picture or
   *  video model). */
  narrationTh: string;
  /** The voice-over made from it, null when none. */
  voice: ShotVoice | null;
  seconds: number;
  /** A public link the shot starts from, or "" . */
  imageUrl: string;
  /** A stored picture the shot starts from (GET /images/{id}), or "". */
  imageId: string;
  /** A stored picture the clip should END on (fal's end_image_url), or "". The
   *  clip flows from the starting picture to this one, so the two must differ
   *  only in the subject's pose. */
  endImageId: string;
  /** The owner OKed this plan on the storyboard, so it may be made in bulk.
   *  Changing the plan clears it. */
  approved: boolean;
  /** "" = an ordinary clip made by the video's model. A lip-sync model key makes this a TALKING
   *  shot: its starting picture and voice-over go to that model and the clip is as long as the
   *  voice-over. Changed by its own call (setShotLipsync), never by saving the plan. */
  lipsyncModel: string;
  /** Who is in the shot: ids of the video's cast members whose reference pictures go with the clip; null = the
   *  whole cast, [] = nobody. Changed by its own call (setShotCast). */
  castIds: string[] | null;
  /** What an Omni clip is given besides its first frame: auto (cast pictures up to 10 s), frame (first frame alone), refs (always). */
  clipRefs: "auto" | "refonly";
  /** The shot told as ordered beats a clip cuts between (Kling 4.0 multi_prompt); [] = an ordinary
   *  shot. While it has beats, `seconds` is their sum and `prompt` their texts in order. */
  beats: Beat[];
  /** null if the shot has never been generated. */
  latest: ShotAttempt | null;
  /** How many attempts there have been; each was paid for. */
  attempts: number;
  /** The clip to USE for this shot: the attempt the owner chose, else the newest
   *  successful one; null while none has succeeded. */
  take: ShotAttempt | null;
  /** True when `take` was chosen by the owner (not just the newest). */
  takeChosen: boolean;
}

/** What the screen sends to change a shot: its whole plan at once. At most one
 *  of imageUrl and imageId is set; neither means no picture yet. */
export interface ShotInput {
  prompt: string;
  picturePrompt: string;
  endPicturePrompt: string;
  /** The owner's Thai versions of the three prompts (what is read and edited);
   *  the English ones are what the models receive. */
  promptTh: string;
  picturePromptTh: string;
  endPicturePromptTh: string;
  narrationTh: string;
  seconds: number;
  imageUrl: string;
  imageId: string;
  /** A stored picture to end on; only with a starting picture. "" for none. */
  endImageId: string;
  /** Left out = the shot keeps its beats; [] = back to an ordinary shot; a list = the beats (their
   *  seconds and texts then set the shot's own). */
  beats?: Beat[];
}

/** What a cast member is in a picture. Mirrors studio.CastRole. */
export type CastRole = "hero" | "costar" | "prop" | "place" | "style";

export const CAST_ROLES: { value: CastRole; label: string; hint: string }[] = [
  { value: "hero", label: "พระเอก · Hero", hint: "ตัวเอกของช่อง คนหรือตัวละครเดิมในทุกคลิป" },
  { value: "costar", label: "ตัวประกอบ · Co-star", hint: "ตัวละครอื่นที่อยู่ในภาพด้วย เช่น อีกคน สัตว์เลี้ยง" },
  { value: "prop", label: "ของประกอบ · Prop", hint: "สิ่งของที่ต้องหน้าตาเหมือนเดิมทุกครั้ง" },
  { value: "place", label: "สถานที่ · Place", hint: "ฉากหรือสถานที่ที่ต้องคงไว้" },
  { value: "style", label: "สไตล์ภาพ · Style", hint: "ภาพตัวอย่างลายเส้นและสีของช่อง (ใช้ลอกวิธีวาด ไม่ใช่เนื้อหา)" },
];

/** One recurring character, object or place of a profile (the Cast tab), with
 *  1-4 pictures of itself. The owner ticks which ones appear in a picture. */
export interface CastMember {
  id: string;
  role: CastRole;
  name: string;
  /** Optional, e.g. "red kit" or "cap open"; goes into the prompt. */
  note: string;
  /** The English words every prompt uses for this member ("the older sister"); "" = its role's own words. */
  callName: string;
  /** Served by GET /images/{id}. */
  imageIds: string[];
}

export interface CastList {
  cast: CastMember[];
  maxMembers: number;
  maxMemberPictures: number;
}

/** An image model the owner can choose for keyframes (from GET /keyframes/models). */
export interface KeyframeModel {
  key: string;
  label: string;
  /** Price of one picture in US dollars, as fal lists it. */
  priceUsd: number;
}

export interface KeyframeModels {
  models: KeyframeModel[];
  /** The most pictures one request may ask for. */
  maxImages: number;
  /** The most reference pictures one request may carry (scene + cast). */
  maxPictures: number;
  aspect: string;
}

/** One request to make keyframe pictures (the starting image of a clip). */
export interface Keyframe {
  id: string;
  profileId: string;
  /** Exactly what was sent, with the style's wording added. */
  prompt: string;
  model: string;
  count: number;
  /** How many reference pictures went with it (0 = text only). */
  referenceCount: number;
  status: "pending" | "succeeded" | "failed";
  error: string;
  /** The candidate pictures, once it has succeeded. */
  imageIds: string[];
  createdAt: string; // ISO 8601
}

/** Global provider credentials, edited on the Settings screen. */
export interface Settings {
  /** fal.ai API key, used by FalVideoGenerator. */
  falApiKey: string;
  /** Google (Gemini) API key, for Gemini Omni clips. */
  geminiApiKey: string;
  /** The Google balance the owner typed ("" = not tracked) and when it was typed (set by the server). */
  geminiBalanceUsd: string;
  geminiBalanceAt: string;
  /** Optional second fal key on the BILLING preset, used only to show the
   *  credit balance in the menu bar. */
  falBillingKey: string;
  /** Optional model id the script helper writes drafts with (e.g.
   *  "anthropic/claude-sonnet-5"); empty means the built-in default. */
  scriptModel: string;
  /** Optional model id that translates prompts between Thai and English; empty
   *  means the script model. */
  translateModel: string;
  /** Daily spending limit in USD as typed ("" = none), and the browser's time
   *  zone, saved with it so "today" starts at the owner's midnight. */
  dailyCapUsd: string;
  dailyCapTz: string;
  /** Folder finished clips are copied to ("" = the server's default) and days a copy is kept ("" = 30). */
  clipStoreDir: string;
  clipRetentionDays: string;
  /** Folder on the owner's machine that holds the code film folders ("" = not set), and whether
   *  "altered or synthetic content" starts ticked when a code film is posted ("off" = unticked). */
  codeFilmRoot: string;
  youtubeSynthetic: string;
  /** The sh that runs a film's build.sh ("" = sh on PATH, else Git Bash). */
  codeFilmShell: string;
  /** Phase 3 (edit a film with Claude): the Anthropic API key ("" = not set), the claude program ("" = on PATH), the model ("" = sonnet) and the most one request may cost in USD ("" = 2). */
  anthropicApiKey: string;
  codeFilmClaude: string;
  codeFilmEditModel: string;
  codeFilmEditBudgetUsd: string;
  /** What Claude edits a film with: "apikey" (default, also "") or "login" (the Claude login of the computer that runs the api). */
  codeFilmClaudeAuth: string;
}

/** What the server says about the clip store (GET /settings, `clipStore`). */
export interface ClipStoreInfo {
  /** The folder new clips go to now. */
  dir: string;
  /** The folder used while the setting is empty. */
  defaultDir: string;
  days: number;
}

/** One video model as GET /studio/pricing describes it. */
export interface PricingModel {
  key: string;
  label: string;
  /** The clip lengths it accepts, in seconds, and the one used when none is chosen. */
  seconds: number[];
  defaultSeconds: number;
  /** USD per second of a silent clip / one with sound; null = not known. Multiply
   *  by the clip's length (assumed to scale linearly; only checked at 5 s). */
  usdPerSecond: number | null;
  usdPerSecondAudio: number | null;
  /** A real bill matched the silent price; otherwise it is fal's list price. */
  confirmedSilent: boolean;
  /** The same for the price with sound. */
  confirmedAudio: boolean;
  /** What fal's pricing API lists for the model right now: one number, the top of
   *  its range (the price with sound). null when fal could not be asked. */
  liveUsdPerSecond: number | null;
  /** That live price differs from the one in our table: estimates may be off. */
  priceChanged: boolean;
  /** A clip can be made from a prompt alone / given an end picture. */
  supportsText: boolean;
  endPicture: boolean;
  /** The resolution the app asks for ("" when the model has no such field). */
  resolution?: string;
  /** The model always makes sound and cannot be told not to (Kling 4.0): the price is the same either
   *  way and the owner mutes it later. */
  soundFixedOn?: boolean;
  /** One clip can hold several beats with a cut between them (Kling 4.0). */
  multiPrompt?: boolean;
  /** How many beats a clip may hold and the shortest a beat may be (0 / absent: cannot cut). */
  maxBeats?: number;
  minBeatSeconds?: number;
  /** Who makes the model: fal or google (Google needs its key in Settings). */
  provider?: string;
  /** Pictures of the characters and the product it takes besides the first frame. */
  referenceImages?: number;
  /** A beat may carry a line the person says (Gemini Omni). */
  spokenLines?: boolean;
  /** The frame shapes the model can be told to make, best first; empty: it follows the picture. */
  aspectRatios?: string[];
}

/** What the clips cost, from GET /studio/pricing. */
/** A lip-sync model for talking shots. The clip is as long as the voice-over, so the price is
 *  usdPerSecond times the audio's length rounded up to a second. */
export interface PricingLipsync {
  key: string;
  label: string;
  resolution: string;
  usdPerSecond: number;
  /** The shot's motion prompt is sent to this model too. */
  takesPrompt: boolean;
  /** Silence put before the voice-over so the face settles before the first word: the clip is
   *  longer by about this much, and so is its price. */
  leadInMs: number;
  /** The longest clip a talking shot takes. */
  maxSeconds: number;
}

/** A frame shape a video can have (GET /studio/pricing, `aspects`). */
export interface AspectInfo {
  key: string;
  label: string;
  w: number;
  h: number;
}

export interface StudioPricing {
  models: PricingModel[];
  lipsync?: PricingLipsync[];
  aspects?: AspectInfo[];
}

/** Whether the model can make a clip of this shape: one with no list of its own follows the picture, so it takes any. */
export function modelTakesAspect(m: PricingModel | undefined, aspect: string): boolean {
  const list = m?.aspectRatios;
  return !list || list.length === 0 || list.includes(aspect);
}

/** The pricing entry for a video model key, if the list has loaded. */
export const pricingFor = (p: StudioPricing | null, model: string): PricingModel | undefined =>
  p?.models.find((m) => m.key === model);

/** USD per second for a model with or without sound; undefined when not known. */
export function perSecondUsd(m: PricingModel | undefined, audio: boolean): number | undefined {
  // With sound, fal's live number IS the price with sound, so when it has moved
  // away from our table the live one is the better estimate.
  if (audio && m?.priceChanged && m.liveUsdPerSecond != null) return m.liveUsdPerSecond;
  const v = audio ? m?.usdPerSecondAudio : m?.usdPerSecond;
  return v == null ? undefined : v;
}

/** A short caveat to put after a price that has not been seen on a bill. */
export function priceCaveat(m: PricingModel | undefined, audio: boolean): string {
  const seen = m && (audio ? m.confirmedAudio : m.confirmedSilent);
  let text = seen ? "" : " This is fal's list price, not yet seen on a bill.";
  if (m?.priceChanged && m.liveUsdPerSecond != null) {
    text +=
      ` fal now lists up to ${m.liveUsdPerSecond.toFixed(2)}/s for this model, which is not the price this estimate was built on${
        audio ? "" : " (a silent clip costs less than that, but the table may be out of date)"
      }; the real cost may differ.`;
  }
  return text;
}

/** The fal.ai credit balance, from GET /credits/fal. `configured` is false until
 *  a billing key is saved; `error` says why the balance could not be read. */
/** The Gemini credit for the menu bar: the typed balance minus what the app recorded spending since (an estimate). */
export interface GeminiCredits {
  /** A Google key is saved; without one the badge is not shown. */
  configured: boolean;
  hasBalance?: boolean;
  balance?: number;
  entered?: number;
  enteredAt?: string;
  /** Recorded spend on Gemini clips since the balance was typed (all time when none was). */
  spent: number;
}

export interface FalCredits {
  configured: boolean;
  /** fal could not be asked just now: balance is the last one read, error says why. */
  stale?: boolean;
  balance?: number;
  currency?: string;
  error?: string;
}

// --- YouTube (Phase 2 item 3) ---

export type YouTubePrivacy = "private" | "unlisted" | "public";

/** A channel's YouTube connection, as returned by /youtube/accounts + /status. */
export interface YouTubeAccount {
  channelId: string;
  /** The connected YouTube channel's own id and display name. */
  youtubeChannelId: string;
  youtubeTitle: string;
  connectedAt: string; // ISO 8601
  updatedAt: string; // ISO 8601
}

export interface YouTubeStatus {
  /** The server has an OAuth client configured at all. */
  configured: boolean;
  connected: boolean;
  account?: YouTubeAccount;
}

/** One publish of a video generation to a connected channel. */
export interface YouTubeUpload {
  id: string;
  generationId: string;
  channelId: string;
  youtubeVideoId: string;
  /** https://www.youtube.com/watch?v=... */
  url: string;
  privacy: YouTubePrivacy;
  title: string;
  createdAt: string; // ISO 8601
}

// --- Products (Phase 3: Shopee baskets) ---

/** A Shopee product in the central catalog — shared by every profile. */
export interface Product {
  id: string;
  name: string;
  /** Canonical Shopee product page (query string stripped). */
  shopeeUrl: string;
  /** False for short links: their product id can't be read without a redirect. */
  idsKnown: boolean;
  /** The owner's own tracked affiliate link; "" until they have one. */
  affiliateUrl: string;
  /** Whole baht; 0 means not set. */
  priceThb: number;
  note: string;
  createdAt: string; // ISO 8601
  updatedAt: string; // ISO 8601
}

/** Fields the client sends when creating or editing a Product. */
export type ProductInput = Pick<
  Product,
  "name" | "shopeeUrl" | "affiliateUrl" | "priceThb" | "note"
>;

/** A catalog product pinned to a clip (generation). `position` is 1 or 2. */
export interface Placement {
  generationId: string;
  position: 1 | 2;
  product: Product;
}

/** How many products one clip can carry. Mirrors products.MaxPerClip. */
export const MAX_PRODUCTS_PER_CLIP = 2;

/** A product as listed in the catalog, with how many clips it is pinned to. */
export interface ProductWithUse extends Product {
  usedCount: number;
  /** How many pictures of the product itself are kept. */
  pictureCount: number;
  /** The first picture (GET /images/{id}), "" when the product has none. */
  thumbImageId: string;
}

/** One picture of a product as it really looks (an angle or a state). The label
 *  says which ("cap open", "in hand"): an image model copies the state of its
 *  reference picture, so a shot that needs an open cap needs one that shows it. */
export interface ProductPicture {
  /** Served by GET /images/{id}. */
  imageId: string;
  label: string;
}

/** A product that has pictures, as the picture dialog lists it. */
export interface PickableProduct {
  id: string;
  name: string;
  pictures: ProductPicture[];
}

/** One clip a product is pinned to. */
export interface ProductUsage {
  generationId: string;
  profileId: string;
  profileName: string;
  /** "" if the template was deleted. */
  templateName: string;
  /** 1 or 2: which pin the product is on that clip. */
  position: 1 | 2;
  createdAt: string; // ISO 8601
}

// --- What is rendering now (GET /dashboard/running) ---

export interface RunningItem {
  id: string;
  kind: "clip" | "pictures";
  profileId: string;
  profileName: string;
  /** In words: 'Video "The bag drop", shot 2', "Clip", "3 pictures". */
  label: string;
  /** Clips only. */
  seconds?: number;
  model?: string;
  /** The picture the clip starts from: a stored one (GET /images/{id}) or a pasted link. */
  imageId?: string;
  imageUrl?: string;
  /** Shot clips only: the video and shot being made. */
  videoId?: string;
  shotId?: string;
  createdAt: string; // ISO 8601
}

// --- Dashboard (GET /dashboard) ---

export interface Dashboard {
  /** The zone the day/month boundaries were computed in. */
  timezone: string;
  spend: {
    /** Billed so far today (fal can trail a clip by minutes, so treat it as "at least"). */
    todayCost: number;
    todayBilled: number;
    todayUnbilled: number;
    monthCost: number;
    /** Clips this month whose bill fal has shown. */
    monthBilled: number;
    /** fal clips this month with no bill yet (still waiting, or made before bills were tracked). */
    monthUnbilled: number;
    totalCost: number;
    totalBilled: number;
    totalUnbilled: number;
    /** null when nothing is billed yet. */
    avgPerClip: number | null;
    /** 30 days ending today, oldest first, empty days included. */
    days: { date: string; cost: number; clips: number }[];
    byProfile: { profileId: string; name: string; cost: number; clips: number }[];
  };
  active: {
    pending: {
      id: string;
      profileId: string;
      profileName: string;
      seconds: number;
      fromShot: boolean;
      createdAt: string;
    }[];
    failed: {
      id: string;
      profileId: string;
      profileName: string;
      error: string;
      costUsd: number | null;
      createdAt: string;
    }[];
  };
  pipeline: {
    videos: number;
    shots: number;
    shotsApproved: number;
    approvedNotMade: number;
    shotsMade: number;
    unpublishedClips: number;
  };
  published: {
    last7Days: number;
    last30Days: number;
    total: number;
    recent: {
      id: string;
      title: string;
      privacy: string;
      url: string;
      channelName: string;
      profileId: string;
      profileName: string;
      createdAt: string;
    }[];
  };
  products: {
    total: number;
    pinned: number;
    unpinned: { id: string; name: string; createdAt: string }[];
  };
}

/** A Thai voice the owner can listen to (from GET /voice/candidates). */
export interface VoiceCandidate {
  key: string;
  label: string;
  /** What fal lists, in US dollars per 1000 characters. */
  pricePer1kChars: number;
  /** What is and is not known about this voice for Thai. */
  note: string;
}

export interface VoiceCandidates {
  candidates: VoiceCandidate[];
  minChars: number;
  maxChars: number;
  maxVoices: number;
}

/** One voice's answer to the samples request; a failure carries its own error. */
export interface VoiceSampleResult {
  key: string;
  label: string;
  ok: boolean;
  /** A fal file link (kept at least 7 days) or, in fake mode, a data URI. */
  audioUrl?: string;
  /** 0 when the model does not say (ElevenLabs on fal). */
  durationMs: number;
  costUsd: number;
  error?: string;
}

/** The voice-over made for a shot (GET /videos/{id}: shot.voice), null when none. */
export interface ShotVoice {
  /** The voice key it was spoken with. */
  voice: string;
  /** Exactly what was spoken. */
  text: string;
  /** Approximate: the MP3's length from its size (128 kbps constant bitrate). */
  durationMs: number;
  sizeBytes: number;
  createdAt: string;
  /** The narration has not changed since this audio was made. */
  current: boolean;
}

// --- Workflow (the steps after a draft: cast, scene, shot pictures, clips) ---

/** One subject the AI proposed for the cast, with the candidate the owner chose. */
export interface WorkflowCastProposal {
  role: "hero" | "costar" | "prop" | "place";
  name: string;
  /** English words every English prompt uses for this member ("the older sister"); "" or missing = none. */
  callName?: string;
  note: string;
  /** What the reference picture shows (English, for the image model) and its Thai. */
  pictureEn: string;
  pictureTh: string;
  /** Ticked: its picture is made and it is added to the cast. */
  include: boolean;
  /** The candidate picture the owner chose ("" = not chosen yet). */
  chosenImageId: string;
  /** The chosen picture is the owner's own photo used as it is (realistic profiles): "make pictures" leaves it alone. */
  fromPhoto?: boolean;
}

/** One scene option: the place only (English, with its Thai twin). */
export interface WorkflowSceneOption {
  scene: string;
  sceneTh: string;
  /** The draft's own scene, one the AI planned, or one the owner added. */
  source: "draft" | "ai" | "manual";
  /** A short label for the owner (may be empty). */
  name?: string;
  /** A stable number (0-99) that names the picture request of this option (wf:<id>:scene:<k>); older options use their index. */
  k?: number;
}

/** What the screen keeps between visits. The server only stores it (as JSON). */
export interface WorkflowState {
  v: 1;
  /** The picture model used for the cast, scene and shot pictures (a key from /keyframes/models). */
  pictureModel?: string;
  /** "review": a one-clip product review (Gemini Omni): one reviewer, the product's real pictures, no scene step. */
  format?: "review" | "singletake";
  cast?: {
    proposals: WorkflowCastProposal[];
    /** The chosen members were added to the profile's cast. */
    done: boolean;
    /** The owner skipped the step (the profile's own cast is used). */
    skipped: boolean;
    /** Ids of the cast members added in this workflow. */
    castIds: string[];
  };
  scene?: {
    options: WorkflowSceneOption[];
    /** Index of the chosen option, -1 = none yet. */
    chosen: number;
    /** The chosen option's picture: kept as the reference of the same place for every shot. */
    imageId: string;
    done: boolean;
    skipped: boolean;
    /** Indexes of the options the film uses (one or several places); older states: just `chosen`. */
    selected?: number[];
    /** Per shot, in order: the index of the option (place) it happens in. */
    assign?: number[];
    /** The next `k` to give a new option. */
    seq?: number;
  };
  pictures?: {
    /** The owner confirmed the price: requests may be made (until paused). */
    approved: boolean;
    /** "shot:<id>:start" | "shot:<id>:end" -> the picture request made for it. */
    slots: Record<string, string>;
  };
  clips?: { started: boolean };
}

export interface Workflow {
  id: string;
  profileId: string;
  /** "" when the video was deleted. */
  videoId: string;
  idea: string;
  state: Partial<WorkflowState>;
  createdAt: string;
  updatedAt: string;
}

// --- Code films: finished films made outside the app (Lemo-Opuscar), imported, played, posted ---

export interface CodeFilmSummary {
  id: string;
  folder: string;
  title: string;
  /** "ready" for an imported film; phase 2 (rebuild) adds "building" / "failed". */
  status: string;
  updatedAt: string;
  versionNumber: number;
  durationMs: number;
  width: number;
  height: number;
  sizeBytes: number;
  /** API paths (prefix API_BASE); posterUrl is "" when the film has no poster. */
  videoUrl: string;
  posterUrl: string;
  /** The Shorts cover (cover.jpg); "" when the film has none. */
  coverUrl: string;
  uploadCount: number;
}

export interface CodeFilmVersion {
  id: string;
  number: number;
  /** "import" (from the browser) or "build" (rebuilt from the app), "edit" (changed by Claude) or "revert" (an edit put back). */
  source: string;
  videoName: string;
  sizeBytes: number;
  durationMs: number;
  width: number;
  height: number;
  /** "" when the stored file is gone from the disk (fileMissing). */
  videoUrl: string;
  fileMissing: boolean;
  posterUrl: string;
  coverUrl: string;
  srtUrl: string;
  srtName: string;
  srt: string;
  treatment: string;
  logline: string;
  facts: string;
  sources: string[] | null;
  credits: string;
  buildLog: string;
  loudnessLufs: number | null;
  /** buildLog: the output of the build that made it; loudnessLufs: the master loudness mux.sh measured (null = not stated);
   *  readcheck: readcheck.mjs's problem lines ("" = none). */
  readcheck: string;
  /** Source files changed in the folder WHILE it was built ("" = none, one per line). */
  folderChanges: string;
  createdAt: string;
}

/** The build of a code film running now or run last (GET /code-films/{id}/build). */
export interface CodeFilmBuild {
  /** "ready", "building" or "failed" (the last build's outcome; the versions stay). */
  status: string;
  /** Its output, capped (the end is kept). */
  log: string;
  /** Why it failed ("" = it did not). */
  error: string;
  voice: boolean;
  startedAt: string;
  finishedAt: string;
}

/** One edit request of a film (or a revert), see internal/codefilms/editapi.go. */
export interface CodeFilmEdit {
  id: string;
  number: number;
  kind: "edit" | "revert";
  request: string;
  /** The edit this one continues (its conversation), 0 = none. */
  parentNumber: number;
  /** The edit this one puts back, 0 = none. */
  revertsNumber: number;
  status: "queued" | "editing" | "building" | "done" | "failed";
  sessionId: string;
  model: string;
  /** Claude's answer to the owner (Thai). */
  reply: string;
  /** What Claude reported it cost (null until it ends) and the most it was allowed to cost. */
  costUsd: number | null;
  budgetUsd: number;
  turns: number;
  /** Source files changed, one per line. */
  changedFiles: string;
  voice: boolean;
  versionId: string;
  versionNumber: number;
  error: string;
  /** A copy of the folder from before it ran exists, so it can be reverted. */
  hasSnapshot: boolean;
  /** How this edit was paid: "login" = the subscription quota (costUsd is only an API-equivalent estimate). */
  auth: "apikey" | "login";
  createdAt: string;
  startedAt: string;
  finishedAt: string;
  /** Only on a single edit (GET …/edits/{id}). */
  log?: string;
}

export interface CodeFilmUpload {
  id: string;
  versionNumber: number;
  channelName: string;
  youtubeVideoId: string;
  url: string;
  privacy: string;
  title: string;
  synthetic: boolean | null;
  createdAt: string;
}

export interface CodeFilm {
  id: string;
  profileId: string;
  folder: string;
  title: string;
  status: string;
  /** codeFilmRoot + folder ("" while Settings has no root): where the film's source lives. */
  sourceDir: string;
  /** That folder exists on the computer that runs the api, so it can be opened in its file manager. */
  sourceDirExists: boolean;
  /** An edit request can be sent (the folder is here, the Anthropic key and claude are set); editProblem says what is missing. */
  editReady: boolean;
  editProblem: string;
  /** What Claude is paid with now: the API key or the login of the machine (Pro/Max quota). */
  editAuth: "apikey" | "login";
  /** The most one edit request may cost, in USD. */
  editBudgetUsd: number;
  build: CodeFilmBuild;
  createdAt: string;
  updatedAt: string;
  /** Newest first. */
  versions: CodeFilmVersion[];
  uploads: CodeFilmUpload[];
}

/** GET /code-films/claude-auth: is the Claude login of the computer that runs the api usable for edits? */
export interface ClaudeAuthStatus {
  auth: "apikey" | "login";
  loggedIn: boolean;
  authMethod: string;
  email?: string;
  subscriptionType?: string;
  /** Why it cannot be used ("" = fine). */
  problem: string;
}
