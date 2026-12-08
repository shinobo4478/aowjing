// Client-side API wrapper — talks to the Go backend over REST/JSON.
//
// The session lives in an HttpOnly cookie set by the backend, so every request
// goes out with `credentials: "include"`. Set NEXT_PUBLIC_API_BASE_URL to the
// API origin (defaults to the local dev server).

import type {
  Channel,
  CodeFilm,
  ClaudeAuthStatus,
  CodeFilmEdit,
  CodeFilmBuild,
  CodeFilmSummary,
  ChannelInput,
  Dashboard,
  FalCosts,
  FalCredits,
  GeminiCredits,
  Generation,
  Keyframe,
  KeyframeModels,
  Placement,
  Product,
  ProductInput,
  ProductUsage,
  PickableProduct,
  ProductPicture,
  ProductWithUse,
  Profile,
  ProfileInput,
  PromptTemplate,
  PromptTemplateInput,
  CastList,
  VoiceCandidates,
  VoiceSampleResult,
  CastMember,
  CastRole,
  Settings,
  ClipStoreInfo,
  Shot,
  ShotAttempt,
  ShotInput,
  StudioPricing,
  Video,
  YouTubeAccount,
  YouTubePrivacy,
  YouTubeStatus,
  YouTubeUpload,
  RunningItem,
  Workflow,
  WorkflowCastProposal,
  WorkflowState,
  VideoScene,
} from "./types";

export const API_BASE =
  process.env.NEXT_PUBLIC_API_BASE_URL ?? "http://localhost:8080";

export class ApiError extends Error {
  status: number;
  /** Per-field messages from a 422, keyed by input field name. */
  fieldErrors?: Record<string, string>;

  constructor(
    message: string,
    status: number,
    fieldErrors?: ApiError["fieldErrors"],
  ) {
    super(message);
    this.name = "ApiError";
    this.status = status;
    this.fieldErrors = fieldErrors;
  }
}

/** Low-level JSON request. Exported so lib/auth.ts shares the same behaviour. */
export async function request<T>(path: string, init?: RequestInit): Promise<T> {
  const res = await fetch(`${API_BASE}${path}`, {
    credentials: "include",
    headers: { "Content-Type": "application/json" },
    ...init,
  });

  if (res.status === 204) return undefined as T;

  const data = await res.json().catch(() => ({}));

  if (!res.ok) {
    // A 401 on a normal request means the session lapsed mid-use. Tell the
    // app so it can bounce to /login. Login/logout 401s are the caller's to
    // handle, so skip those.
    if (
      res.status === 401 &&
      !path.startsWith("/auth/") &&
      typeof window !== "undefined"
    ) {
      window.dispatchEvent(new Event("auth:expired"));
    }
    throw new ApiError(
      data.error ?? `Request failed (${res.status})`,
      res.status,
      data.errors,
    );
  }
  // Something may just have been queued (a clip, a shot, pictures): let the
  // menu bar's "rendering" indicator ask now instead of at its next poll.
  if (
    init?.method === "POST" &&
    /^\/(generations|videos|keyframes)/.test(path) &&
    typeof window !== "undefined"
  ) {
    window.dispatchEvent(new Event("running:refresh"));
  }
  return data as T;
}

export function listProfiles() {
  return request<{ profiles: Profile[] }>("/profiles").then((r) => r.profiles);
}

export function getProfile(id: string) {
  return request<{ profile: Profile }>(`/profiles/${id}`).then((r) => r.profile);
}

export function createProfile(input: ProfileInput) {
  return request<{ profile: Profile }>("/profiles", {
    method: "POST",
    body: JSON.stringify(input),
  }).then((r) => r.profile);
}

export function updateProfile(id: string, input: ProfileInput) {
  return request<{ profile: Profile }>(`/profiles/${id}`, {
    method: "PATCH",
    body: JSON.stringify(input),
  }).then((r) => r.profile);
}

/** Sets the profile's cover picture (JPG or PNG, up to 4 MB, at least 300 px a side).
 *  Returns the profile; the old cover picture is deleted by the server. */
export function setProfileCover(id: string, file: File) {
  const form = new FormData();
  form.append("file", file);
  return request<{ profile: Profile }>(`/profiles/${id}/cover`, {
    method: "PUT",
    body: form,
    headers: {},
  }).then((r) => r.profile);
}

/** Removes the profile's cover picture. */
export function removeProfileCover(id: string) {
  return request<{ profile: Profile }>(`/profiles/${id}/cover`, { method: "DELETE" }).then((r) => r.profile);
}

export function deleteProfile(id: string) {
  return request<void>(`/profiles/${id}`, { method: "DELETE" });
}

// --- Channels (nested under a profile) ---

export function listChannels(profileId: string) {
  return request<{ channels: Channel[] }>(
    `/channels?profileId=${encodeURIComponent(profileId)}`,
  ).then((r) => r.channels);
}

export function getChannel(id: string) {
  return request<{ channel: Channel }>(`/channels/${id}`).then((r) => r.channel);
}

export function createChannel(profileId: string, input: ChannelInput) {
  return request<{ channel: Channel }>("/channels", {
    method: "POST",
    body: JSON.stringify({ profileId, ...input }),
  }).then((r) => r.channel);
}

export function updateChannel(id: string, input: ChannelInput) {
  return request<{ channel: Channel }>(`/channels/${id}`, {
    method: "PATCH",
    body: JSON.stringify(input),
  }).then((r) => r.channel);
}

export function deleteChannel(id: string) {
  return request<void>(`/channels/${id}`, { method: "DELETE" });
}

// --- Prompt templates (nested under a profile) ---

export function listPromptTemplates(profileId: string) {
  return request<{ promptTemplates: PromptTemplate[] }>(
    `/prompt-templates?profileId=${encodeURIComponent(profileId)}`,
  ).then((r) => r.promptTemplates);
}

export function getPromptTemplate(id: string) {
  return request<{ promptTemplate: PromptTemplate }>(
    `/prompt-templates/${id}`,
  ).then((r) => r.promptTemplate);
}

export function createPromptTemplate(
  profileId: string,
  input: PromptTemplateInput,
) {
  return request<{ promptTemplate: PromptTemplate }>("/prompt-templates", {
    method: "POST",
    body: JSON.stringify({ profileId, ...input }),
  }).then((r) => r.promptTemplate);
}

export function updatePromptTemplate(id: string, input: PromptTemplateInput) {
  return request<{ promptTemplate: PromptTemplate }>(`/prompt-templates/${id}`, {
    method: "PATCH",
    body: JSON.stringify(input),
  }).then((r) => r.promptTemplate);
}

export function deletePromptTemplate(id: string) {
  return request<void>(`/prompt-templates/${id}`, { method: "DELETE" });
}

// --- Generations (running a prompt template through the AI provider) ---

export function listGenerations(profileId: string) {
  return request<{ generations: Generation[] }>(
    `/generations?profileId=${encodeURIComponent(profileId)}`,
  ).then((r) => r.generations);
}

export function getGeneration(id: string) {
  return request<{ generation: Generation }>(`/generations/${id}`).then(
    (r) => r.generation,
  );
}

/** `productIds` (0–2, in pin order) fill the template's {{product.*}}
 *  variables and are pinned to the new clip. `imageUrl` (a pasted link) or
 *  `imageId` (from uploadImage) — not both, "" for none — makes it an
 *  image-to-video clip; only profiles that use fal accept one. */
export function runGeneration(
  promptTemplateId: string,
  opts: { productIds?: string[]; imageUrl?: string; imageId?: string } = {},
) {
  const { productIds = [], imageUrl = "", imageId = "" } = opts;
  return request<{ generation: Generation }>("/generations", {
    method: "POST",
    body: JSON.stringify({ promptTemplateId, productIds, imageUrl, imageId }),
  }).then((r) => r.generation);
}

// --- Images (a starting picture uploaded from this computer) ---

/** Uploads a JPG/PNG; the id goes to runGeneration as `imageId`. Sent as
 *  multipart, so no JSON Content-Type: the browser adds one with the boundary. */
export function uploadImage(file: File, aspect?: string) {
  const form = new FormData();
  form.append("file", file);
  // The picture is for a video of this shape: the server cuts it to exactly that shape.
  if (aspect) form.append("aspect", aspect);
  return request<{ image: { id: string; contentType: string; sizeBytes: number } }>(
    "/images",
    { method: "POST", body: form, headers: {} },
  ).then((r) => r.image);
}

/** URL to show an uploaded picture in an <img>. The session cookie authorises it. */
export function imageSrc(imageId: string) {
  return `${API_BASE}/images/${imageId}`;
}

/** Mirrors images.MaxBytes on the backend. */
export const MAX_IMAGE_BYTES = 8 * 1024 * 1024;

/** Mirrors maxReferenceBytes on the backend (profiles/cast.go). */
export const MAX_REFERENCE_BYTES = 4 * 1024 * 1024;

// --- Cast (a profile's recurring characters, objects and places) ---

export function listCast(profileId: string) {
  return request<CastList>(`/profiles/${profileId}/cast`);
}

export interface CastInput {
  role: CastRole;
  name: string;
  note: string;
  /** English, optional; unique within one cast. */
  callName?: string;
}

export function createCastMember(profileId: string, input: CastInput) {
  return request<{ member: CastMember }>(`/profiles/${profileId}/cast`, {
    method: "POST",
    body: JSON.stringify(input),
  }).then((r) => r.member);
}

export function updateCastMember(profileId: string, castId: string, input: CastInput) {
  return request<{ member: CastMember }>(`/profiles/${profileId}/cast/${castId}`, {
    method: "PATCH",
    body: JSON.stringify(input),
  }).then((r) => r.member);
}

export function deleteCastMember(profileId: string, castId: string) {
  return request<void>(`/profiles/${profileId}/cast/${castId}`, { method: "DELETE" });
}

export function addCastImage(profileId: string, castId: string, file: File) {
  const form = new FormData();
  form.append("file", file);
  return request<{ imageId: string }>(
    `/profiles/${profileId}/cast/${castId}/images`,
    { method: "POST", body: form, headers: {} },
  ).then((r) => r.imageId);
}

export function removeCastImage(profileId: string, castId: string, imageId: string) {
  return request<void>(`/profiles/${profileId}/cast/${castId}/images/${imageId}`, {
    method: "DELETE",
  });
}

// --- The cast of ONE video (who appears in this film). Its pictures use the profile's image routes above. ---

export function listVideoCast(videoId: string) {
  return request<CastList>(`/videos/${videoId}/cast`);
}

export function createVideoCastMember(videoId: string, input: CastInput) {
  return request<{ member: CastMember }>(`/videos/${videoId}/cast`, {
    method: "POST",
    body: JSON.stringify(input),
  }).then((r) => r.member);
}

export function updateVideoCastMember(videoId: string, castId: string, input: CastInput) {
  return request<{ member: CastMember }>(`/videos/${videoId}/cast/${castId}`, {
    method: "PATCH",
    body: JSON.stringify(input),
  }).then((r) => r.member);
}

export function deleteVideoCastMember(videoId: string, castId: string) {
  return request<void>(`/videos/${videoId}/cast/${castId}`, { method: "DELETE" });
}

/** Copies a member of the profile's library into the video (same pictures). Returns the video's cast. */
export function importVideoCast(videoId: string, castId: string) {
  return request<CastList>(`/videos/${videoId}/cast/import`, {
    method: "POST",
    body: JSON.stringify({ castId }),
  });
}

/** Saves a member made in this video into the profile's library (409 if the library already has it). */
export function saveVideoCastToLibrary(videoId: string, castId: string) {
  return request<CastList>(`/videos/${videoId}/cast/${castId}/to-library`, { method: "POST" });
}

// --- Keyframes (make the starting picture of a clip with an image model) ---

export function getKeyframeModels() {
  return request<KeyframeModels>("/keyframes/models");
}

/** Asks for `count` pictures. The ticked cast members (`castIds`) go along, with
 *  their pictures named in the prompt, so they stay the same. Returns the
 *  pending request; poll getKeyframe until it has finished. */
export function createKeyframe(input: {
  profileId: string;
  prompt: string;
  model: string;
  count: number;
  /** The profile's cast members that appear in this picture; none = text only. */
  castIds: string[];
  /** Ticked pictures of catalog products (image ids from the product pictures), at
   *  most two different products; named in the prompt with product and label. */
  productPictureIds?: string[];
  /** Stored pictures of the SAME scene to keep (other shots of a video), at most
   *  2, so the new picture shows that scene from another angle or moment. */
  sceneImageIds?: string[];
  /** With scene pictures: keep the camera, room and everything but the pose
   *  fixed (for an END picture, since a clip morphs whatever differs). */
  sameCamera?: boolean;
  /** What the pictures are for ("shot:<id>:start" or ":end"): the request is then
   *  kept after the dialog closes and found again by getLatestKeyframe. */
  context?: string;
  /** The frame shape of the video the pictures are for; each picture is cut to exactly it. Left
   *  out = the default (9:16). */
  aspect?: string;
  /** A stored REAL photograph to redraw in the profile's style (3d or 2d): it goes first among the
   *  references and the prompt then holds only notes (it may be empty). Not with scene pictures. */
  sourceImageId?: string;
}) {
  return request<{ keyframe: Keyframe }>("/keyframes", {
    method: "POST",
    body: JSON.stringify(input),
  }).then((r) => r.keyframe);
}

/** The newest request kept for a place (see `context` above), or null. */
export function getLatestKeyframe(profileId: string, context: string) {
  const q = new URLSearchParams({ profileId, context });
  return request<{ keyframe: Keyframe | null }>(`/keyframes/latest?${q}`).then(
    (r) => r.keyframe,
  );
}

export function getKeyframe(id: string) {
  return request<{ keyframe: Keyframe }>(`/keyframes/${id}`).then(
    (r) => r.keyframe,
  );
}

/** Discards a request and every picture of it that no clip uses. */
export function deleteKeyframe(id: string) {
  return request<void>(`/keyframes/${id}`, { method: "DELETE" });
}

export function deleteGeneration(id: string) {
  return request<void>(`/generations/${id}`, { method: "DELETE" });
}

// --- Videos and shots ---

export function listVideos(profileId: string) {
  return request<{ videos: Video[] }>(
    `/videos?profileId=${encodeURIComponent(profileId)}`,
  ).then((r) => r.videos);
}

/** `videoModel` / `videoAudio` choose the model and sound for the new video; left out they
 *  are the profile's defaults. */
export function createVideo(
  profileId: string,
  title: string,
  videoModel?: string,
  videoAudio?: boolean,
  aspect?: string,
  camera?: string,
) {
  return request<{ video: Video }>("/videos", {
    method: "POST",
    body: JSON.stringify({ profileId, title, videoModel, videoAudio, aspect, camera }),
  }).then((r) => r.video);
}

/** Changes the video's model and/or sound. Clips already made keep theirs; shots made
 *  after it use the new one. */
export function setVideoModel(id: string, videoModel: string, videoAudio: boolean) {
  return request<{ video: Video }>(`/videos/${id}/model`, {
    method: "PUT",
    body: JSON.stringify({ videoModel, videoAudio }),
  }).then((r) => r.video);
}

/** What a prompt is for: each kind has its own translation rules (a clip prompt
 *  says only what moves, a picture prompt has no style words, an end picture
 *  prompt only what changes). */
export type PromptKind = "motion" | "picture" | "endPicture" | "sound";

/** Translates one prompt: Thai -> English ("toEnglish", what the models receive)
 *  or English -> Thai ("toThai", so the owner can read what a prompt says). It
 *  returns what the call cost, as fal reported it. */
export function translatePrompt(input: {
  kind: PromptKind;
  direction: "toEnglish" | "toThai";
  text: string;
}) {
  return request<{ text: string; costUsd: number; model: string }>("/videos/translate", {
    method: "POST",
    body: JSON.stringify(input),
  });
}

/** A shot's three prompts rewritten by the script helper (English for the models,
 *  Thai for the owner) and what the call cost. Nothing is saved by the call. */
export interface ShotRevision {
  picturePrompt: string;
  picturePromptTh: string;
  /** "" when the shot has no end picture. */
  endPicturePrompt: string;
  endPicturePromptTh: string;
  /** The clip's motion prompt. */
  prompt: string;
  promptTh: string;
  costUsd: number;
  model: string;
}

/** One problem the AI reviewer found in one shot of a video. */
export interface ReviewFinding {
  shotId: string;
  /** The shot's number (position). */
  shot: number;
  /** picture-shows-action, too-many-beats, stray-object, picture-vs-narration, chain,
   *  camera, character, narration-loanword, narration-claim, or scene (shot 0: the video's scene). */
  kind: string;
  /** What is wrong, in Thai. */
  messageTh: string;
  /** What the shot should show instead (Thai), to hand to "ให้ AI แก้ช็อตนี้";
   *  "" when a rewrite of the prompts cannot fix it (the narration kinds). */
  fixTh: string;
}

/** Asks the script helper to review the whole video as a strict reviewer. Changes
 *  nothing; the cost is the model's reply (`costUsd`). */
export function reviewVideo(videoId: string) {
  return request<{ findings: ReviewFinding[]; costUsd: number; model: string }>(
    `/videos/${videoId}/review`,
    { method: "POST" },
  );
}

/** Asks the script helper to rewrite ONE shot's prompts from a sentence of the
 *  owner's. Saves nothing: the screen puts the result into the shot's boxes. */
export function reviseShot(videoId: string, shotId: string, instruction: string) {
  return request<ShotRevision>(`/videos/${videoId}/shots/${shotId}/revise`, {
    method: "POST",
    body: JSON.stringify({ instruction }),
  });
}

/** Asks the script helper to write a shot list and makes a Video from it: the
 *  scene and each shot's picture prompt, motion prompt and length come filled
 *  in. It makes no pictures and no clips; the only cost is the model's reply,
 *  returned as `costUsd` (fal bills per token, so it is known only afterwards). */
export function draftVideo(input: {
  profileId: string;
  topic: string;
  shots: number;
  seconds: number;
  title?: string;
  /** What kind of video (the structure the AI follows): general (default),
   *  product (needs productId), film or explainer (a narrated educational clip:
   *  `seconds` is then the longest a shot may be). */
  mode?: "general" | "product" | "film" | "explainer" | "review" | "singletake";
  /** The catalog product a product video is about; it must have pictures. */
  productId?: string;
  /** Material the draft must be based on (an article, notes): the only place
   *  facts and numbers may come from. At most 8000 characters. */
  source?: string;
  /** The model and sound of the new video; left out they are the profile's defaults. */
  videoModel?: string;
  videoAudio?: boolean;
  /** Library members (the profile's own cast) that appear in this film; they are copied into the
   *  new video's own cast and the AI is told about them. None = a film with no recurring cast. */
  castIds?: string[];
  /** The frame shape of the new video (default 9:16). */
  aspect?: string;
  /** Tell EVERY shot as timed beats one clip cuts between (needs a model that can): fewer starting pictures. */
  beatShots?: boolean;
  /** "gentle", "static" or "handheld" camera for the new video; left out = the profile's default (a review starts handheld). */
  camera?: string;
  /** Music inside the clip: only a one-clip video (review, single take) on a model that makes sound. */
  music?: boolean;
}) {
  return request<{
    video: Video;
    costUsd: number;
    model: string;
    tooLongShots?: number;
    tightenedShots?: number;
    longLineShots?: number;
  }>("/videos/draft", {
    method: "POST",
    body: JSON.stringify(input),
  });
}

export function getVideo(id: string) {
  return request<{ video: Video; shots: Shot[]; scenes: VideoScene[]; castStale?: boolean }>(`/videos/${id}`);
}

export function renameVideo(id: string, title: string) {
  return request<{ video: Video }>(`/videos/${id}`, {
    method: "PATCH",
    body: JSON.stringify({ title }),
  }).then((r) => r.video);
}

/** Replaces the video's scene (English for the models, Thai for the owner). The place's sound is sent only when
 *  given (left out = the server keeps it). */
export function setVideoScene(id: string, scene: string, sceneTh: string, sound?: { sound: string; soundTh: string }) {
  return request<{ video: Video }>(`/videos/${id}/scene`, {
    method: "PUT",
    body: JSON.stringify({ scene, sceneTh, ...(sound ?? {}) }),
  }).then((r) => r.video);
}

/** Lets the clips of a one-clip video (review, single take) have music, or not. */
export function setVideoMusic(id: string, music: boolean) {
  return request<{ video: Video }>(`/videos/${id}/music`, {
    method: "PUT",
    body: JSON.stringify({ music }),
  }).then((r) => r.video);
}

/** Deletes the video and its shots; the clips already made stay as ordinary
 *  clips of the profile. */
export function deleteVideo(id: string) {
  return request<void>(`/videos/${id}`, { method: "DELETE" });
}

/** Adds a shot at the end (a new one defaults to 5 seconds). */
export function addShot(videoId: string, input: Partial<ShotInput> = {}) {
  return request<{ shot: Shot }>(`/videos/${videoId}/shots`, {
    method: "POST",
    body: JSON.stringify(input),
  }).then((r) => r.shot);
}

export function updateShot(videoId: string, shotId: string, input: ShotInput) {
  return request<{ shot: Shot }>(`/videos/${videoId}/shots/${shotId}`, {
    method: "PATCH",
    body: JSON.stringify(input),
  }).then((r) => r.shot);
}

export function deleteShot(videoId: string, shotId: string) {
  return request<void>(`/videos/${videoId}/shots/${shotId}`, { method: "DELETE" });
}

/** Sets the order; `shotIds` must name every shot of the video once. */
export function reorderShots(videoId: string, shotIds: string[]) {
  return request<void>(`/videos/${videoId}/shots/order`, {
    method: "PUT",
    body: JSON.stringify({ shotIds }),
  });
}

/** Every attempt at a shot, newest first, to compare takes. `chosenId` is the
 *  take the owner picked ("" = the newest successful one is used). */
export function listShotAttempts(videoId: string, shotId: string) {
  return request<{ attempts: ShotAttempt[]; chosenId: string }>(
    `/videos/${videoId}/shots/${shotId}/attempts`,
  );
}

/** Picks which attempt is THE clip of a shot; "" goes back to the newest
 *  successful one. Only a finished attempt of that shot can be chosen. */
export function setShotTake(videoId: string, shotId: string, generationId: string) {
  return request<{ shot: Shot }>(`/videos/${videoId}/shots/${shotId}/take`, {
    method: "PUT",
    body: JSON.stringify({ generationId }),
  }).then((r) => r.shot);
}

/** Marks a shot's plan as looked at and OK (or not). Changing the shot's prompt,
 *  length or picture clears it again. */
export function setShotApproved(videoId: string, shotId: string, approved: boolean) {
  return request<{ shot: Shot }>(`/videos/${videoId}/shots/${shotId}/approved`, {
    method: "PUT",
    body: JSON.stringify({ approved }),
  }).then((r) => r.shot);
}

/** Makes one attempt at each listed shot. Only approved shots are made; the
 *  others come back in `skipped` with the reason. This spends fal credits: ask
 *  first, with the total. */
export function generateShots(videoId: string, shotIds: string[]) {
  return request<{
    queued: { shotId: string; id: string }[];
    skipped: { shotId: string; reason: string }[];
  }>(`/videos/${videoId}/generate`, {
    method: "POST",
    body: JSON.stringify({ shotIds }),
  });
}

/** Makes one attempt at a shot. This spends fal credits: ask first. */
export function generateShot(videoId: string, shotId: string) {
  return request<{ attempt: ShotAttempt }>(
    `/videos/${videoId}/shots/${shotId}/generate`,
    { method: "POST" },
  ).then((r) => r.attempt);
}

// --- Prices and credits ---

export function getStudioPricing() {
  return request<StudioPricing>("/studio/pricing");
}

/** The fal.ai balance. `refresh` asks again right after spending (the backend
 *  still keeps a few seconds' pause between asks of fal). */
export function getGeminiCredits() {
  return request<GeminiCredits>("/credits/gemini");
}

export function getFalCredits(refresh = false) {
  return request<FalCredits>(`/credits/fal${refresh ? "?refresh=1" : ""}`);
}

/** Asks fal what these clips really cost and stores the bills it finds. Safe to
 *  call again: clips whose cost is already stored are not asked about. */
export function fetchFalCosts(generationIds: string[]) {
  return request<FalCosts>("/credits/fal/costs", {
    method: "POST",
    body: JSON.stringify({ generationIds }),
  });
}

/** Everything on the home dashboard in one request. Day and month boundaries
 *  follow the browser's time zone. */
export function getDashboard() {
  const tz = Intl.DateTimeFormat().resolvedOptions().timeZone;
  return request<Dashboard>(`/dashboard?tz=${encodeURIComponent(tz)}`);
}

/** What is being made right now (clips and picture requests), for the menu bar. */
export function getRunning() {
  return request<{ items: RunningItem[] }>("/dashboard/running").then((r) => r.items);
}

// --- Settings (global provider credentials) ---

export function getSettings() {
  return request<{ settings: Settings }>("/settings").then((r) => r.settings);
}

/** Upserts only the keys present in `partial`; returns the full settings. */
export function updateSettings(partial: Partial<Settings>) {
  return request<{ settings: Settings }>("/settings", {
    method: "PUT",
    body: JSON.stringify(partial),
  }).then((r) => r.settings);
}

// --- YouTube (connect a channel, publish a video generation) ---

/** Connection state for a single channel. */
export function getYouTubeStatus(channelId: string) {
  return request<YouTubeStatus>(
    `/youtube/status?channelId=${encodeURIComponent(channelId)}`,
  );
}

/** Every connected account under a profile, plus whether the server has an
 *  OAuth client at all — one request for the whole channels table. */
export function listYouTubeAccounts(profileId: string) {
  return request<{ configured: boolean; accounts: YouTubeAccount[] }>(
    `/youtube/accounts?profileId=${encodeURIComponent(profileId)}`,
  );
}

/** URL for the OAuth handshake. Assign it to window.location — the callback
 *  needs a top-level navigation, not a fetch. */
export function youtubeConnectUrl(channelId: string) {
  return `${API_BASE}/youtube/oauth/start?channelId=${encodeURIComponent(channelId)}`;
}

export function disconnectYouTube(channelId: string) {
  return request<void>(`/youtube/accounts/${channelId}`, { method: "DELETE" });
}

export function listYouTubeUploads(profileId: string) {
  return request<{ uploads: YouTubeUpload[] }>(
    `/youtube/uploads?profileId=${encodeURIComponent(profileId)}`,
  ).then((r) => r.uploads);
}

export function publishToYouTube(input: {
  generationId: string;
  channelId: string;
  title: string;
  description: string;
  privacy: YouTubePrivacy;
}) {
  return request<{ upload?: YouTubeUpload; videoId?: string; url?: string }>(
    "/youtube/publish",
    { method: "POST", body: JSON.stringify(input) },
  );
}

// --- Products (central Shopee catalog) ---

// --- Product pictures (the real product, for the picture dialog) ---

/** Products that have pictures, with them: what the picture dialog ticks from. */
export function listPickableProducts() {
  return request<{ products: PickableProduct[] }>("/products/pictures").then(
    (r) => r.products,
  );
}

export function listProductPictures(productId: string) {
  return request<{ pictures: ProductPicture[]; max: number }>(
    `/products/${productId}/pictures`,
  );
}

export function addProductPicture(productId: string, file: File, label: string) {
  const form = new FormData();
  form.append("file", file);
  form.append("label", label);
  return request<{ picture: ProductPicture }>(`/products/${productId}/pictures`, {
    method: "POST",
    body: form,
    headers: {},
  }).then((r) => r.picture);
}

export function updateProductPictureLabel(productId: string, imageId: string, label: string) {
  return request<{ picture: ProductPicture }>(
    `/products/${productId}/pictures/${imageId}`,
    { method: "PATCH", body: JSON.stringify({ label }) },
  ).then((r) => r.picture);
}

export function removeProductPicture(productId: string, imageId: string) {
  return request<void>(`/products/${productId}/pictures/${imageId}`, {
    method: "DELETE",
  });
}

export function listProducts(q = "") {
  const term = q.trim();
  const qs = term ? `?q=${encodeURIComponent(term)}` : "";
  return request<{ products: ProductWithUse[] }>(`/products${qs}`).then(
    (r) => r.products,
  );
}

export function createProduct(input: ProductInput) {
  return request<{ product: Product }>("/products", {
    method: "POST",
    body: JSON.stringify(input),
  }).then((r) => r.product);
}

export function updateProduct(id: string, input: ProductInput) {
  return request<{ product: Product }>(`/products/${id}`, {
    method: "PATCH",
    body: JSON.stringify(input),
  }).then((r) => r.product);
}

/** The clips a product is pinned to, newest first. */
export function getProductUsage(id: string) {
  return request<{ clips: ProductUsage[] }>(`/products/${id}/usage`).then(
    (r) => r.clips,
  );
}

export function deleteProduct(id: string) {
  return request<void>(`/products/${id}`, { method: "DELETE" });
}

// --- Placements (products pinned to a clip) ---

/** Every pin under a profile, so the generations table needs one request. */
export function listPlacements(profileId: string) {
  return request<{ placements: Placement[] }>(
    `/placements?profileId=${encodeURIComponent(profileId)}`,
  ).then((r) => r.placements);
}

/** Replaces a clip's pinned products (0–2 ids; order = pin order). */
export function setPlacements(generationId: string, productIds: string[]) {
  return request<{ placements: Placement[] }>(`/placements/${generationId}`, {
    method: "PUT",
    body: JSON.stringify({ productIds }),
  }).then((r) => r.placements);
}

/** The description text for the clip's pinned products ("" when none). */
export function getProductBlock(generationId: string) {
  return request<{ block: string; count: number }>(
    `/youtube/product-block?generationId=${encodeURIComponent(generationId)}`,
  );
}

// --- Thai voice samples (listen to candidate voices before choosing one) ---

export function getVoiceCandidates() {
  return request<VoiceCandidates>("/voice/candidates");
}

/** Every chosen voice speaks the same text. Costs fal credits per character, so
 *  the screen asks first. Can take up to a minute or two. */
export function makeVoiceSamples(input: { text: string; candidates: string[]; customVoices?: string[] }) {
  return request<{ results: VoiceSampleResult[]; chars: number; totalCostUsd: number }>(
    "/voice/samples",
    { method: "POST", body: JSON.stringify(input) },
  );
}

// --- The voice-over of a shot (narration spoken by the narrator voice) ---

/** Speaks the shot's SAVED narration with the narrator voice chosen in Settings,
 *  replacing any earlier audio. Costs fal credits per character, so the screen
 *  asks first. Answers with the updated shot. */
export function makeShotVoice(videoId: string, shotId: string) {
  return request<{ shot: Shot }>(`/videos/${videoId}/shots/${shotId}/voice`, {
    method: "POST",
  }).then((r) => r.shot);
}

/** Removes a shot's voice-over (the narration text stays). */
export function deleteShotVoice(videoId: string, shotId: string) {
  return request<void>(`/videos/${videoId}/shots/${shotId}/voice`, { method: "DELETE" });
}

/** Where the browser plays a shot's voice-over. `version` (the audio's creation
 *  time) changes when it is spoken again, so the browser does not play an old one. */
export const shotVoiceSrc = (videoId: string, shotId: string, version: string) =>
  `${API_BASE}/videos/${videoId}/shots/${shotId}/voice/audio?v=${encodeURIComponent(version)}`;

/** The whole video as one zip (video/ and audio/ folders and a plan.txt): the
 *  address to open to download it. The server reads each clip from fal as it writes
 *  the zip, so it can take a while for many shots. */
export const videoExportSrc = (videoId: string) => `${API_BASE}/videos/${videoId}/export.zip`;

// --- Workflows ---

export function listWorkflows(profileId: string) {
  return request<{ workflows: Workflow[] }>(`/workflows?profileId=${encodeURIComponent(profileId)}`).then(
    (r) => r.workflows,
  );
}

export function getWorkflow(id: string) {
  return request<{ workflow: Workflow }>(`/workflows/${id}`).then((r) => r.workflow);
}

/** Starts a workflow around a video that was just drafted (see draftVideo). */
export function createWorkflow(input: { profileId: string; videoId: string; idea: string }) {
  return request<{ workflow: Workflow }>("/workflows", {
    method: "POST",
    body: JSON.stringify(input),
  }).then((r) => r.workflow);
}

/** Saves the state the screen keeps for a workflow (the server does not read it). */
export function saveWorkflowState(id: string, state: Partial<WorkflowState>) {
  return request<{ workflow: Workflow }>(`/workflows/${id}/state`, {
    method: "PUT",
    body: JSON.stringify({ state }),
  }).then((r) => r.workflow);
}

export function deleteWorkflow(id: string) {
  return request<void>(`/workflows/${id}`, { method: "DELETE" });
}

/** Asks the AI which cast the story needs. Saves nothing and makes no picture; the cost is
 *  the model's reply (`costUsd`). */
export function proposeWorkflowCast(id: string, review = false) {
  return request<{
    members: { role: WorkflowCastProposal["role"]; name: string; callName: string; note: string; pictureEn: string; pictureTh: string }[];
    costUsd: number;
    model: string;
    room: number;
  }>(`/workflows/${id}/propose-cast${review ? "?format=review" : ""}`, { method: "POST" });
}

/** Asks the AI for alternative scenes. Saves nothing and makes no picture. */
export function proposeWorkflowScenes(id: string) {
  return request<{ scenes: { scene: string; sceneTh: string }[]; costUsd: number; model: string }>(
    `/workflows/${id}/propose-scenes`,
    { method: "POST" },
  );
}

/** Puts a picture that is already stored (a candidate the image model made) on a cast member. */
export function attachCastImage(profileId: string, castId: string, imageId: string) {
  return request<{ imageId: string }>(`/profiles/${profileId}/cast/${castId}/images/existing`, {
    method: "POST",
    body: JSON.stringify({ imageId }),
  }).then((r) => r.imageId);
}

/** Chooses how the shot's clip is made: "" = an ordinary clip by the video's model, or a
 *  lip-sync model key = a talking shot (its picture + voice-over go to that model). Clears
 *  the shot's OK. */
/** Who is in a shot (the video's cast members whose pictures go with the clip); null = the whole cast. */
export function setShotCast(videoId: string, shotId: string, castIds: string[] | null) {
  return request<{ shot: Shot }>(`/videos/${videoId}/shots/${shotId}/cast`, {
    method: "PUT",
    body: JSON.stringify({ castIds }),
  }).then((r) => r.shot);
}

/** Asks the AI who of the video's cast is in each shot and SAVES it (shots the owner already set are left alone
 *  unless `all`). Costs a few cents of AI writing; the real cost comes back. */
export function assignShotCast(videoId: string, all = false) {
  return request<{ shots: { shotId: string; castIds: string[] | null; saved: boolean }[]; costUsd: number; model: string }>(
    `/videos/${videoId}/assign-cast`,
    { method: "POST", body: JSON.stringify({ all }) },
  );
}

/** Fits the video's shots to its cast as it is now and SAVES it: call names for members without one, the prompts of
 *  the shots that need a member rewritten (pictures already made stay), and who is in every shot. A few cents of AI
 *  writing; the real cost comes back. `dismiss` only records that the shots are fine for this cast (free). */
export function fitCast(videoId: string, dismiss = false) {
  return request<{ video: Video; changedShots: number[]; callNames: { name: string; call: string }[]; costUsd?: number; model?: string }>(
    `/videos/${videoId}/fit-cast`,
    { method: "POST", body: JSON.stringify({ dismiss }) },
  );
}

/** Chooses which pictures an Omni clip of the shot gets besides its first frame: auto | frame | refs. */
export function setShotClipRefs(videoId: string, shotId: string, mode: "auto" | "refonly") {
  return request<{ shot: Shot }>(`/videos/${videoId}/shots/${shotId}/clip-refs`, {
    method: "PUT",
    body: JSON.stringify({ mode }),
  }).then((r) => r.shot);
}

export function setShotLipsync(videoId: string, shotId: string, lipsyncModel: string) {
  return request<{ shot: Shot }>(`/videos/${videoId}/shots/${shotId}/lipsync`, {
    method: "PUT",
    body: JSON.stringify({ lipsyncModel }),
  }).then((r) => r.shot);
}

/** Changes the frame shape of a video. It affects the pictures and clips made after it; what was made stays. */
/** Changes how the camera behaves in what the script helper writes from now on (shots already written keep theirs). */
export function setVideoCamera(id: string, camera: string) {
  return request<{ video: Video }>(`/videos/${id}/camera`, {
    method: "PUT",
    body: JSON.stringify({ camera }),
  }).then((r) => r.video);
}

export function setVideoAspect(id: string, aspect: string) {
  return request<{ video: Video }>(`/videos/${id}/aspect`, {
    method: "PUT",
    body: JSON.stringify({ aspect }),
  }).then((r) => r.video);
}

/** What a place of a video is when it is made or changed (the whole of it at once). */
export interface SceneInput {
  name: string;
  scene: string;
  sceneTh: string;
  /** A stored picture of the place, "" for none. */
  imageId: string;
  /** What the place sounds like; left out = unchanged. */
  sound?: string;
  soundTh?: string;
}

/** Adds a place to the video (at most 8). */
export function createScene(videoId: string, input: SceneInput) {
  return request<{ scene: VideoScene }>(`/videos/${videoId}/scenes`, {
    method: "POST",
    body: JSON.stringify(input),
  }).then((r) => r.scene);
}

/** Replaces a place's name, text and picture. */
export function updateScene(videoId: string, sceneId: string, input: SceneInput) {
  return request<{ scene: VideoScene }>(`/videos/${videoId}/scenes/${sceneId}`, {
    method: "PUT",
    body: JSON.stringify(input),
  }).then((r) => r.scene);
}

/** Removes a place: its shots go back to the video's own scene. */
export function deleteScene(videoId: string, sceneId: string) {
  return request<void>(`/videos/${videoId}/scenes/${sceneId}`, { method: "DELETE" });
}

/** Sets the place of several shots at once ("" = the video's own scene); returns the changed shots. */
export function assignShotScenes(videoId: string, assignments: { shotId: string; sceneId: string }[]) {
  return request<{ shots: Shot[] }>(`/videos/${videoId}/shot-scenes`, {
    method: "PUT",
    body: JSON.stringify({ assignments }),
  }).then((r) => r.shots);
}

/** Asks the AI which places the film needs (1 to 4) and which shot happens in which (`assign`: per shot, in
 *  order, the 0-based index into `scenes`). Saves nothing and makes no picture. */
export function planWorkflowScenes(id: string) {
  return request<{
    scenes: { name: string; scene: string; sceneTh: string }[];
    assign: number[];
    costUsd: number;
    model: string;
  }>(`/workflows/${id}/plan-scenes`, { method: "POST" });
}

// --- Stored copies of clips (the server keeps a copy of each finished clip, with an expiry) ---

/** Where to play a clip from: the copy stored by the server while it exists (it outlives fal's
 *  link, which dies after about a week), else the provider's link. */
export function clipSrc(a: { output: string; storedUrl?: string }): string {
  return a.storedUrl ? `${API_BASE}${a.storedUrl}` : a.output;
}

/** Keeps a stored clip for `days` more days (the default retention when left out). */
export function keepClip(generationId: string, days?: number) {
  return request<{ storedUntil: string }>(`/generations/${generationId}/keep`, {
    method: "POST",
    body: JSON.stringify(days ? { days } : {}),
  });
}

/** The clip folder in use now, the default folder and the retention days. */
export function getClipStoreInfo() {
  return request<{ clipStore?: ClipStoreInfo }>("/settings").then((r) => r.clipStore ?? null);
}

/** Links a catalog product to a video (or, with "", removes the link): its pictures go along as references. */
export function setVideoProduct(id: string, productId: string) {
  return request<{ video: Video }>(`/videos/${id}/product`, {
    method: "PUT",
    body: JSON.stringify({ productId }),
  });
}

// --- Code films (finished films made outside the app, see internal/codefilms) ---

export function listCodeFilms(profileId: string) {
  return request<{ films: CodeFilmSummary[] }>(
    `/code-films?profileId=${encodeURIComponent(profileId)}`,
  ).then((r) => r.films);
}

export function getCodeFilm(id: string) {
  return request<{ film: CodeFilm }>(`/code-films/${id}`).then((r) => r.film);
}

/** The files picked from a film folder; only `video` is required. */
export interface CodeFilmFiles {
  video: File;
  poster?: File;
  cover?: File;
  srt?: File;
  treatment?: File;
  facts?: File;
  credits?: File;
}

/** Imports a film folder (multipart). The same folder again adds a version. */
export function importCodeFilm(profileId: string, folder: string, files: CodeFilmFiles) {
  const form = new FormData();
  form.append("profileId", profileId);
  form.append("folder", folder);
  for (const [field, file] of Object.entries(files)) {
    if (file) form.append(field, file, file.name);
  }
  return request<{ film: CodeFilm }>("/code-films", { method: "POST", body: form, headers: {} }).then(
    (r) => r.film,
  );
}

export function renameCodeFilm(id: string, title: string) {
  return request<{ film: CodeFilm }>(`/code-films/${id}`, {
    method: "PATCH",
    body: JSON.stringify({ title }),
  }).then((r) => r.film);
}

export function deleteCodeFilm(id: string) {
  return request<void>(`/code-films/${id}`, { method: "DELETE" });
}

/** Shows the film's source folder in the file manager of the computer that runs the api. */
export function openCodeFilmFolder(id: string) {
  return request<{ opened: string }>(`/code-films/${id}/open-folder`, { method: "POST" });
}

/** Rebuilds the film from its folder (build.sh, run by the worker). */
export function buildCodeFilm(id: string, voice: boolean) {
  return request<{ film: CodeFilm }>(`/code-films/${id}/build`, {
    method: "POST",
    body: JSON.stringify({ voice }),
  }).then((r) => r.film);
}

/** The build running now or run last (polled while it runs). */
export function getCodeFilmBuild(id: string) {
  return request<CodeFilmBuild>(`/code-films/${id}/build`);
}

/** The edit requests of a film, newest first (no logs). */
export function listCodeFilmEdits(id: string) {
  return request<{ edits: CodeFilmEdit[] }>(`/code-films/${id}/edits`).then((r) => r.edits);
}

/** One edit with its log (polled while it runs). */
export function getCodeFilmEdit(id: string, editId: string) {
  return request<{ edit: CodeFilmEdit }>(`/code-films/${id}/edits/${editId}`).then((r) => r.edit);
}

/** Sends an edit request: Claude changes the film's folder, then the app builds it. parentId continues that edit's conversation. */
export function createCodeFilmEdit(id: string, text: string, parentId?: string) {
  return request<{ edit: CodeFilmEdit; film: CodeFilm }>(`/code-films/${id}/edits`, {
    method: "POST",
    body: JSON.stringify({ request: text, parentId: parentId || undefined }),
  });
}

/** Puts the folder back as it was before that edit, then builds (free). */
export function revertCodeFilmEdit(id: string, editId: string) {
  return request<{ edit: CodeFilmEdit; film: CodeFilm }>(`/code-films/${id}/edits/${editId}/revert`, { method: "POST" });
}

export function getCodeFilmPostDraft(id: string, versionId: string) {
  return request<{ versionId: string; title: string; description: string; synthetic: boolean }>(
    `/code-films/${id}/post-draft?versionId=${encodeURIComponent(versionId)}`,
  );
}

export function publishCodeFilm(input: {
  filmId: string;
  versionId: string;
  channelId: string;
  title: string;
  description: string;
  privacy: YouTubePrivacy;
  synthetic: boolean;
}) {
  return request<{ videoId: string; url: string }>("/youtube/publish-film", {
    method: "POST",
    body: JSON.stringify(input),
  });
}

/** A code film API path ("/code-films/…") as a URL the browser can load (the session cookie authorises it). */
export function codeFilmSrc(path: string) {
  return path ? `${API_BASE}${path}` : "";
}

/** Asks claude on the api's computer whether it is signed in (always a fresh check). */
export function getClaudeAuth() {
  return request<ClaudeAuthStatus>("/code-films/claude-auth");
}
