"use client";

import { beatRulesFor } from "@/lib/beats";
import { useRouter, useSearchParams } from "next/navigation";
import { useCallback, useEffect, useRef, useState } from "react";
import { Alert, App, Button, Card, Checkbox, Popconfirm, Space, Spin, Typography } from "antd";
import {
  addShot,
  ApiError,
  deleteShot,
  deleteShotVoice,
  assignShotCast,
  fitCast,
  createWorkflow,
  listWorkflows,
  saveWorkflowState,
  deleteVideo,
  generateShot,
  generateShots,
  getVoiceCandidates,
  getStudioPricing,
  getVideo,
  makeShotVoice,
  renameVideo,
  reorderShots,
  setShotApproved,
  setShotLipsync,
  setVideoAspect,
  setVideoCamera,
  setVideoMusic,
  setVideoModel,
  updateShot,
} from "@/lib/api";
import AspectField from "@/components/AspectField";
import CameraField from "@/components/CameraField";
import VideoProductField from "./VideoProductField";
import VideoModelField from "@/components/VideoModelField";
import { formatUsd } from "@/lib/format";
import { shotClipInfo } from "@/lib/clip";
import { narratorInfo } from "@/lib/narration";
import { sceneOfShot } from "@/lib/scenes";
import type { PromptTexts } from "@/lib/promptPair";
import {
  MAX_SHOTS,
  perSecondUsd,
  priceCaveat,
  pricingFor,
  type CastMember,
  type Shot,
  type StudioPricing,
  type Video,
  type VideoScene,
} from "@/lib/types";
import { refreshCredits } from "../../CreditsBadge";
import PictureModal, { type PictureChoice } from "./PictureModal";
import ClipList from "./ClipList";
import ReviewPanel from "./ReviewPanel";
import ShotCard, { type ShotDraft } from "./ShotCard";
import Storyboard, { GenerateDock, isReadyToMake } from "./Storyboard";
import { openShot } from "./openShot";
import CastSection from "./CastSection";
import SceneBox from "./SceneBox";
import ScenesPanel, { ShotScenePicker } from "./ScenesPanel";
import ShotCastPicker from "./ShotCastPicker";
import TakesModal from "./TakesModal";

const POLL_EVERY_MS = 5000;
const POLL_MAX_TRIES = 240; // 20 minutes; a real clip took about 8

/** The first message of a failed request: a 422 carries one per field. */
function errorText(err: unknown, fallback: string): string {
  if (err instanceof ApiError && err.fieldErrors) {
    const first = Object.values(err.fieldErrors)[0];
    if (first) return first;
  }
  return err instanceof Error ? err.message : fallback;
}

/**
 * A video: its shots in order, each with its own prompt, length and starting
 * picture, and the newest attempt at making it. Each Generate spends fal
 * credits and asks first, with the price.
 */
export default function VideoEditor({
  videoId,
  profileId,
  narratorVoice,
  onBack,
}: {
  videoId: string;
  profileId: string;
  /** The profile's narrator voice key ("" = none): who speaks the narration. */
  narratorVoice: string;
  onBack: () => void;
}) {
  const { message, modal } = App.useApp();
  const [video, setVideo] = useState<Video | null>(null);
  const [shots, setShots] = useState<Shot[]>([]);
  // The members of this video's cast (filled by the Cast box), for the "who is in this shot" picker.
  const [videoCast, setVideoCast] = useState<CastMember[]>([]);
  // The cast changed after the shots were written (members added, removed, renamed): offer to fit the shots to it.
  const [castStale, setCastStale] = useState(false);
  // Bumped to remount the Cast box after a fit gave members their call names.
  const [castBoxKey, setCastBoxKey] = useState(0);
  const [fittingCast, setFittingCast] = useState(false);
  // The Cast box reloads after every change: read the video again to know whether its shots still fit.
  const onCastLoaded = useCallback(
    (members: CastMember[]) => {
      setVideoCast(members);
      getVideo(videoId)
        .then((r) => setCastStale(!!r.castStale))
        .catch(() => {
          /* the banner is only a hint */
        });
    },
    [videoId],
  );
  // The other places of the video (a short film in several places); shots name theirs.
  const [scenes, setScenes] = useState<VideoScene[]>([]);
  const [pricing, setPricing] = useState<StudioPricing | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  // The shot whose starting (or, with `end`, ending) picture is being chosen,
  // with what was typed on its card (saved together with the picture).
  const [choosing, setChoosing] = useState<{
    shot: Shot;
    draft: ShotDraft;
    end: boolean;
  } | null>(null);
  // The shot whose takes are being compared.
  const [comparing, setComparing] = useState<Shot | null>(null);
  // A fix suggested by the AI review: opens that shot's rewrite dialog, typed in.
  const [pendingRevise, setPendingRevise] = useState<{ shotId: string; instruction: string; key: number } | null>(null);
  // The narrator voice chosen in Settings, with its label and price (null: none).
  const [narrator, setNarrator] = useState<{ label: string; pricePer1kChars: number } | null>(null);

  const load = useCallback(async () => {
    try {
      const r = await getVideo(videoId);
      setVideo(r.video);
      setShots(r.shots);
      setScenes(r.scenes ?? []);
      setCastStale(!!r.castStale);
    } catch (err) {
      setError(errorText(err, "Failed to load the video."));
    }
  }, [videoId]);

  // The first load. setState happens after the request returns, not in the
  // effect body itself (which the react-hooks lint rule forbids).
  useEffect(() => {
    let cancelled = false;
    getVideo(videoId)
      .then((r) => {
        if (cancelled) return;
        setVideo(r.video);
        setShots(r.shots);
        setScenes(r.scenes ?? []);
        setCastStale(!!r.castStale);
      })
      .catch((err) => {
        if (!cancelled) setError(errorText(err, "Failed to load the video."));
      });
    getStudioPricing()
      .then(setPricing)
      .catch(() => {
        /* the cards say the price is not known */
      });
    return () => {
      cancelled = true;
    };
  }, [videoId]);

  // A link from the "rendering" list carries ?shot=<id>: scroll to that shot once the cards exist.
  const wantedShot = useSearchParams().get("shot");
  const scrolled = useRef<string | null>(null);
  useEffect(() => {
    if (!wantedShot || scrolled.current === wantedShot || !shots.some((s) => s.id === wantedShot)) return;
    scrolled.current = wantedShot;
    openShot(wantedShot);
  }, [wantedShot, shots]);

  // The profile's narrator voice: its label and price (null: none chosen). Runs
  // again when the profile's voice is changed, so the change shows without a
  // reload (the video itself is not reloaded).
  useEffect(() => {
    let cancelled = false;
    getVoiceCandidates()
      .then((c) => {
        if (!cancelled) setNarrator(narratorInfo(narratorVoice, c.candidates));
      })
      .catch(() => {
        /* no narrator shown */
      });
    return () => {
      cancelled = true;
    };
  }, [narratorVoice]);

  // While a shot is being made, poll for the worker to finish it; when the last
  // one finishes fal has charged for it, so refresh the balance in the menu.
  const anyPending = shots.some((s) => s.latest?.status === "pending");
  const hadPending = useRef(false);
  useEffect(() => {
    if (hadPending.current && !anyPending) refreshCredits();
    hadPending.current = anyPending;
  }, [anyPending]);
  useEffect(() => {
    if (!anyPending) return;
    let tries = 0;
    const iv = setInterval(() => {
      tries += 1;
      void load();
      if (tries >= POLL_MAX_TRIES) clearInterval(iv);
    }, POLL_EVERY_MS);
    return () => clearInterval(iv);
  }, [anyPending, load]);

  // The model and sound are the VIDEO's own (chosen when it was made); the profile's is only a default.
  const videoModel = video?.videoModel ?? "";
  const videoAudio = video?.videoAudio ?? false;
  const model = pricingFor(pricing, videoModel);
  // The model makes the sound of its clips (Gemini Omni): the places have a sound and a one-clip video may have music.
  const makesSound = model?.provider === "google";
  const perSecond = perSecondUsd(model, videoAudio);
  // The lengths the model takes; until the list loads, Kling's range.
  const secondsOptions = model?.seconds ?? Array.from({ length: 13 }, (_, i) => i + 3);
  const caveat = priceCaveat(model, videoAudio);
  const silent = videoAudio ? "" : "silent ";

  /** Runs one change to the video, showing why it failed. Returns whether it worked. */
  async function run(fn: () => Promise<unknown>, fallback: string): Promise<boolean> {
    setBusy(true);
    try {
      await fn();
      return true;
    } catch (err) {
      message.error(errorText(err, fallback));
      return false;
    } finally {
      setBusy(false);
    }
  }

  const replaceShot = (next: Shot) =>
    setShots((all) => all.map((s) => (s.id === next.id ? next : s)));

  /** Whether what is on the card differs from what is saved for the shot. */
  const planChanged = (shot: Shot, d: ShotDraft) =>
    d.prompt.trim() !== shot.prompt ||
    d.promptTh.trim() !== shot.promptTh ||
    d.picturePrompt.trim() !== shot.picturePrompt ||
    d.picturePromptTh.trim() !== shot.picturePromptTh ||
    d.endPicturePrompt.trim() !== shot.endPicturePrompt ||
    d.endPicturePromptTh.trim() !== shot.endPicturePromptTh ||
    d.narrationTh.trim() !== shot.narrationTh ||
    JSON.stringify(d.beats) !== JSON.stringify(shot.beats ?? []) ||
    d.seconds !== shot.seconds;

  /** Saves a shot's whole plan: what was typed plus its current picture. */
  function plan(
    shot: Shot,
    draft: ShotDraft,
    change: { start?: PictureChoice | "none"; end?: string | "none" } = {},
  ) {
    // Without a change the shot keeps the pictures it has; a new start replaces
    // the old (a shot has an image id or a link, never both).
    let imageId = shot.imageId;
    let imageUrl = shot.imageUrl;
    let endImageId = shot.endImageId;
    const { start, end } = change;
    if (start === "none") {
      imageId = "";
      imageUrl = "";
      endImageId = ""; // an end picture needs a starting picture
    } else if (start && "imageId" in start) {
      imageId = start.imageId;
      imageUrl = "";
    } else if (start) {
      imageUrl = start.imageUrl;
      imageId = "";
    }
    if (end === "none") endImageId = "";
    else if (end) endImageId = end;
    return updateShot(videoId, shot.id, {
      prompt: draft.prompt,
      picturePrompt: draft.picturePrompt,
      endPicturePrompt: draft.endPicturePrompt,
      promptTh: draft.promptTh,
      picturePromptTh: draft.picturePromptTh,
      endPicturePromptTh: draft.endPicturePromptTh,
      narrationTh: draft.narrationTh,
      seconds: draft.seconds,
      imageUrl,
      imageId,
      endImageId,
      beats: draft.beats,
    });
  }

  async function save(shot: Shot, draft: ShotDraft) {
    await run(async () => replaceShot(await plan(shot, draft)), "Failed to save.");
  }

  async function pickPicture(choice: PictureChoice, prompts?: PromptTexts) {
    if (!choosing) return;
    const { shot, end } = choosing;
    // What was typed in the dialog (the Thai and the English made from it)
    // replaces the card's picture prompt (or, for an end picture, its end
    // picture prompt), so it is kept with the shot.
    const draft: ShotDraft = !prompts
      ? choosing.draft
      : end
        ? { ...choosing.draft, endPicturePrompt: prompts.english, endPicturePromptTh: prompts.thai }
        : { ...choosing.draft, picturePrompt: prompts.english, picturePromptTh: prompts.thai };
    const change = end
      ? { end: "imageId" in choice ? choice.imageId : "none" } // an end picture is never a link
      : { start: choice };
    const ok = await run(async () => replaceShot(await plan(shot, draft, change)), "Failed to use the picture.");
    if (ok) setChoosing(null);
  }

  async function removePicture(shot: Shot, draft: ShotDraft) {
    await run(async () => replaceShot(await plan(shot, draft, { start: "none" })), "Failed to remove the picture.");
  }

  async function removeEndPicture(shot: Shot, draft: ShotDraft) {
    await run(async () => replaceShot(await plan(shot, draft, { end: "none" })), "Failed to remove the end picture.");
  }

  /** The end picture is the next shot's starting picture: one click, so the
   *  clip ends on the pose the next one starts from. */
  async function endOnNextPicture(shot: Shot, draft: ShotDraft) {
    const next = shots.find((s) => s.position === shot.position + 1);
    if (!next || next.imageId === "") return;
    await run(
      async () => replaceShot(await plan(shot, draft, { end: next.imageId })),
      "Failed to set the end picture.",
    );
  }

  /** The starting picture is the previous shot's end picture: one click, so the
   *  shot begins on the pose the one before it ends on (the same stored picture
   *  serves as both; it is removed only when neither uses it any more). */
  async function startFromPreviousEnd(shot: Shot, draft: ShotDraft) {
    const prev = shots.find((s) => s.position === shot.position - 1);
    if (!prev || prev.endImageId === "") return;
    await run(
      async () => replaceShot(await plan(shot, draft, { start: { imageId: prev.endImageId } })),
      "Failed to set the starting picture.",
    );
  }

  // Generating spends credits, so ask first, with the price.
  function confirmGenerate(shot: Shot, draft: ShotDraft) {
    const info = shotClipInfo(shot, pricing?.lipsync, perSecond, draft.seconds);
    const price = info.usd;
    const flow = shot.endImageId
      ? "from the starting picture to the end picture"
      : "from the starting picture";
    modal.confirm({
      title: `Generate shot ${shot.position}?`,
      content: (
        <>
          {info.talking ? (
            <p style={{ margin: 0 }}>
              A talking clip of <strong>{info.seconds} seconds</strong> (the length of the voice-over) by{" "}
              {info.lipsync?.label ?? "the talking model"}: the person in the starting picture says the voice-over.{" "}
              {price !== undefined ? (
                <>
                  <strong>≈ {formatUsd(price)}</strong>, charged to your fal.ai credits. This is fal’s list price, not yet seen on a bill.
                </>
              ) : (
                "The price is not known."
              )}
              {shot.attempts > 0
                ? ` This is attempt ${shot.attempts + 1}; the earlier ones stay in the Generations tab.`
                : ""}
            </p>
          ) : price !== undefined ? (
            <p style={{ margin: 0 }}>
              A {draft.seconds}-second {silent}clip{draft.beats.length > 0 ? ` of ${draft.beats.length} beats with a cut between them` : ""} {flow}:{" "}
              <strong>≈ {formatUsd(price)}</strong>, charged to your fal.ai credits.{caveat}
              {shot.endImageId
                ? " (The price with an end picture has not been confirmed against a bill.)"
                : ""}
              {shot.attempts > 0
                ? ` This is attempt ${shot.attempts + 1}; the earlier ones stay in the Generations tab.`
                : ""}
            </p>
          ) : (
            <p style={{ margin: 0 }}>
              A {draft.seconds}-second {silent}clip. The price of this model with
              these settings is not known (or could not be loaded), so it is not
              shown here; it is charged to your fal.ai credits.
            </p>
          )}
          {/* What the clip model will actually receive: the English made from the
              owner's Thai, shown so it can be checked before the money is spent. */}
          <p style={{ margin: "12px 0 0", fontSize: 13 }}>
            <strong>English sent to the AI:</strong>{" "}
            {info.talking && !info.lipsync?.takesPrompt
              ? "(this model takes no prompt: only the picture and the voice-over)"
              : draft.prompt || "(none)"}
          </p>
        </>
      ),
      okText: price !== undefined ? `Generate (≈ ${formatUsd(price)})` : "Generate",
      cancelText: "Cancel",
      onOk: async () => {
        await run(async () => {
          // Save what was typed first, so the attempt uses exactly what is on screen.
          if (planChanged(shot, draft)) {
            replaceShot(await plan(shot, draft));
          }
          await generateShot(videoId, shot.id);
          message.success(`Shot ${shot.position} queued.`);
          await load();
        }, "Failed to generate.");
      },
    });
  }

  // Speaking the narration costs fal credits per character, so ask first, with the
  // price. The narration on screen is saved first, so the voice says what is shown.
  function confirmMakeVoice(shot: Shot, draft: ShotDraft) {
    if (!narrator) return;
    const text = draft.narrationTh.trim();
    const chars = [...text].length;
    const price = (narrator.pricePer1kChars * chars) / 1000;
    modal.confirm({
      title: `Make the voice for shot ${shot.position}?`,
      content: (
        <>
          <p style={{ margin: "0 0 8px" }}>
            {chars} characters spoken by <strong>{narrator.label}</strong>:{" "}
            <strong>≈ {formatUsd(price)}</strong>, charged to your fal.ai credits.
            {shot.voice ? " The earlier voice-over of this shot is replaced." : ""}
          </p>
          <p style={{ margin: 0, fontSize: 13 }}>{text}</p>
        </>
      ),
      okText: `Make the voice (≈ ${formatUsd(price)})`,
      cancelText: "Cancel",
      onOk: async () => {
        await run(async () => {
          // Save what was typed first, so the voice says exactly what is on screen.
          if (planChanged(shot, draft)) {
            replaceShot(await plan(shot, draft));
          }
          replaceShot(await makeShotVoice(videoId, shot.id));
          refreshCredits();
          message.success(`Voice for shot ${shot.position} is ready.`);
        }, "Failed to make the voice.");
      },
    });
  }

  async function removeVoice(shot: Shot) {
    await run(async () => {
      await deleteShotVoice(videoId, shot.id);
      replaceShot({ ...shot, voice: null });
    }, "Failed to remove the voice-over.");
  }

  async function approve(shot: Shot, approved: boolean) {
    await run(async () => replaceShot(await setShotApproved(videoId, shot.id, approved)), "Failed to approve.");
  }

  // Making the approved shots in one go spends credits, so ask once, with the
  // total and the list.
  function confirmMakeApproved() {
    const list = shots.filter(isReadyToMake);
    if (list.length === 0) return;
    const infos = list.map((s) => shotClipInfo(s, pricing?.lipsync, perSecond));
    const seconds = infos.reduce((n, i) => n + i.seconds, 0);
    const price = infos.some((i) => i.usd === undefined) ? undefined : infos.reduce((n, i) => n + (i.usd ?? 0), 0);
    const talkingCount = infos.filter((i) => i.talking).length;
    modal.confirm({
      title: `Generate ${list.length} shot${list.length === 1 ? "" : "s"}?`,
      content: (
        <>
          <p style={{ margin: "0 0 8px" }}>
            Shots {list.map((s) => s.position).join(", ")}: {seconds} seconds of
            {silent}clips
            {talkingCount > 0 ? ` (${talkingCount} talking, as long as their voice-overs)` : ""}
            {price !== undefined ? (
              <>
                , <strong>≈ {formatUsd(price)}</strong> in all
              </>
            ) : (
              " (the price is not known for this model with these settings)"
            )}
            , charged to your fal.ai credits. They are made at the same time.
          </p>
          <p style={{ margin: 0 }}>
            Shots already made are not included; a retake costs again.
          </p>
        </>
      ),
      okText: price !== undefined ? `Generate (≈ ${formatUsd(price)})` : "Generate",
      cancelText: "Cancel",
      onOk: async () => {
        await run(async () => {
          const r = await generateShots(videoId, list.map((s) => s.id));
          if (r.queued.length > 0) {
            message.success(`${r.queued.length} shot${r.queued.length === 1 ? "" : "s"} queued.`);
          }
          if (r.skipped.length > 0) {
            message.warning(`${r.skipped.length} skipped: ${r.skipped[0].reason}`);
          }
          await load();
        }, "Failed to generate.");
      },
    });
  }

  async function move(shot: Shot, direction: -1 | 1) {
    const ids = shots.map((s) => s.id);
    const i = ids.indexOf(shot.id);
    const j = i + direction;
    if (j < 0 || j >= ids.length) return;
    [ids[i], ids[j]] = [ids[j], ids[i]];
    await run(async () => {
      await reorderShots(videoId, ids);
      await load();
    }, "Failed to reorder.");
  }

  async function remove(shot: Shot) {
    await run(async () => {
      await deleteShot(videoId, shot.id);
      await load();
    }, "Failed to delete the shot.");
  }

  async function add() {
    await run(async () => {
      await addShot(videoId);
      await load();
    }, "Failed to add a shot.");
  }

  async function rename(title: string) {
    if (!video || title.trim() === video.title) return;
    await run(async () => {
      const v = await renameVideo(videoId, title);
      setVideo((cur) => (cur ? { ...cur, title: v.title } : cur));
    }, "Failed to rename.");
  }

  async function changeModel(nextModel: string, nextAudio: boolean) {
    await run(async () => {
      const v = await setVideoModel(videoId, nextModel, nextAudio);
      setVideo((cur) => (cur ? { ...cur, videoModel: v.videoModel, videoAudio: v.videoAudio } : cur));
    }, "Failed to change the video model.");
  }

  async function chooseLipsync(shot: Shot, key: string) {
    await run(async () => replaceShot(await setShotLipsync(videoId, shot.id, key)), "Failed to change how the shot is made.");
  }

  async function changeAspect(next: string) {
    await run(async () => {
      const v = await setVideoAspect(videoId, next);
      setVideo((cur) => (cur ? { ...cur, aspect: v.aspect } : cur));
    }, "Failed to change the frame shape.");
  }

  const router = useRouter();
  // The step-by-step workflow of this video, if one was started: its id ("" = none yet, null = not looked up).
  const [workflowId, setWorkflowId] = useState<string | null>(null);
  const [startingFlow, setStartingFlow] = useState(false);
  useEffect(() => {
    let alive = true;
    listWorkflows(profileId)
      .then((all) => {
        if (alive) setWorkflowId(all.find((w) => w.videoId === videoId)?.id ?? "");
      })
      .catch(() => {
        if (alive) setWorkflowId("");
      });
    return () => {
      alive = false;
    };
  }, [profileId, videoId]);
  /** Opens this video's workflow, starting one first when it has none (the draft's format comes from the video). */
  async function openOrStartWorkflow() {
    if (workflowId) {
      router.push(`/profiles/${profileId}/workflow/${workflowId}`);
      return;
    }
    if (!video) return;
    setStartingFlow(true);
    try {
      const created = await createWorkflow({ profileId, videoId, idea: (video.topic || video.title).trim() });
      if (video.mode === "review" || video.mode === "singletake") {
        await saveWorkflowState(created.id, { v: 1, format: video.mode });
      }
      setWorkflowId(created.id);
      router.push(`/profiles/${profileId}/workflow/${created.id}`);
    } catch (err) {
      message.error(err instanceof Error ? err.message : "เริ่ม workflow ไม่สำเร็จ");
    } finally {
      setStartingFlow(false);
    }
  }
  /** Fits the shots to the cast as it is now (call names, prompts that need a member, who is in each shot). */
  function confirmFitCast() {
    modal.confirm({
      title: "ปรับบทตามนักแสดง?",
      content:
        "AI อ่านทุกช็อตกับ Cast ตอนนี้ แล้ว (1) ตั้งคำเรียกในพรอมต์ให้ตัวที่ยังไม่มี (2) แก้พรอมต์ภาพ/การเคลื่อนไหวของช็อตที่ต้องมีตัวละครนั้นให้เห็นในภาพ (3) จัดว่าใครอยู่ในช็อตไหน บทพูด/บทพากย์และความยาวไม่ถูกแก้ รูปที่สร้างไว้แล้วยังอยู่ (กด Change เพื่อสร้างใหม่จากพรอมต์ใหม่) ค่าใช้จ่ายเป็นค่า token ไม่กี่เซ็นต์ที่สุด",
      okText: "ปรับให้ (ไม่กี่เซ็นต์ที่สุด)",
      cancelText: "ยกเลิก",
      onOk: async () => {
        setFittingCast(true);
        try {
          const r = await fitCast(videoId);
          await load();
          setCastBoxKey((k) => k + 1);
          refreshCredits();
          const parts: string[] = [];
          if (r.changedShots.length > 0) parts.push(`แก้พรอมต์ช็อต ${r.changedShots.join(", ")}`);
          if (r.callNames.length > 0) parts.push(`ตั้งคำเรียก ${r.callNames.map((c) => `${c.name} = "${c.call}"`).join(", ")}`);
          parts.push("จัดตัวละครเข้าทุกช็อตแล้ว");
          message.success(
            `${parts.join(" · ")}${r.costUsd != null ? ` (ราคา ${formatUsd(r.costUsd)})` : ""}${r.changedShots.length > 0 ? " · รูปเดิมยังอยู่ กด Change เพื่อสร้างใหม่" : ""}`,
            8,
          );
        } catch (err) {
          message.error(err instanceof Error ? err.message : "ปรับบทตามนักแสดงไม่สำเร็จ");
        } finally {
          setFittingCast(false);
        }
      },
    });
  }
  async function dismissCastStale() {
    try {
      await fitCast(videoId, true);
      setCastStale(false);
    } catch (err) {
      message.error(err instanceof Error ? err.message : "บันทึกไม่สำเร็จ");
    }
  }

  const [assigningCast, setAssigningCast] = useState(false);
  /** Asks the AI who of the cast is in each shot; shots the owner set by hand stay as they are. */
  function confirmAssignCast() {
    modal.confirm({
      title: "ให้ AI จัดว่าใครอยู่ในช็อตไหน?",
      content:
        "AI อ่านคำอธิบายภาพ การเคลื่อนไหว และบทของแต่ละช็อต แล้วเลือกตัวละครจาก Cast ที่ต้องอยู่ในรูปเริ่มต้น (ค่าใช้จ่ายเป็นค่า token ไม่กี่เซ็นต์ที่สุด) ช็อตที่คุณตั้งไว้เองแล้วไม่ถูกแก้ ตรวจและแก้ได้ที่ \"ใครอยู่ในช็อต\" เหนือแต่ละช็อต",
      okText: "จัดให้ (ไม่กี่เซ็นต์ที่สุด)",
      cancelText: "ยกเลิก",
      onOk: async () => {
        setAssigningCast(true);
        try {
          const r = await assignShotCast(videoId);
          const byId = new Map(r.shots.map((s) => [s.shotId, s.castIds]));
          setShots((cur) => cur.map((s) => (byId.has(s.id) ? { ...s, castIds: byId.get(s.id) ?? null } : s)));
          refreshCredits();
          message.success(`AI จัดตัวละครเข้าช็อตแล้ว (${r.model}) ราคา ${formatUsd(r.costUsd)}`);
        } catch (err) {
          message.error(err instanceof Error ? err.message : "จัดตัวละครเข้าช็อตไม่สำเร็จ");
        } finally {
          setAssigningCast(false);
        }
      },
    });
  }

  async function changeCamera(next: string) {
    await run(async () => {
      const v = await setVideoCamera(videoId, next);
      setVideo((cur) => (cur ? { ...cur, camera: v.camera } : cur));
    }, "Failed to change the camera setting.");
  }

  async function changeMusic(next: boolean) {
    await run(async () => {
      const v = await setVideoMusic(videoId, next);
      setVideo((cur) => (cur ? { ...cur, music: v.music } : cur));
    }, "Failed to change the music setting.");
  }

  async function removeVideo() {
    const ok = await run(() => deleteVideo(videoId), "Failed to delete the video.");
    if (ok) {
      message.success("Video deleted.");
      onBack();
    }
  }

  if (error) {
    return (
      <Alert
        type="error"
        showIcon
        title={error}
        action={<Button size="small" onClick={onBack}>Back to videos</Button>}
      />
    );
  }
  if (!video) {
    return (
      <div style={{ textAlign: "center", padding: 48 }}>
        <Spin />
      </div>
    );
  }

  const infos = shots.map((s) => shotClipInfo(s, pricing?.lipsync, perSecond));
  const totalSeconds = shots.reduce((n, s, i) => n + (s.lipsyncModel ? infos[i].seconds : s.seconds), 0);
  const totalPrice = infos.some((i) => i.usd === undefined) ? undefined : infos.reduce((n, i) => n + (i.usd ?? 0), 0);

  return (
    <div>
      <div style={{ display: "flex", justifyContent: "space-between", gap: 16, flexWrap: "wrap", alignItems: "flex-start" }}>
        <Typography.Title
          level={3}
          editable={{ onChange: (t) => void rename(t), tooltip: "Rename" }}
          style={{ margin: "8px 0", minWidth: 0 }}
        >
          {video.title}
        </Typography.Title>
        <Space wrap>
        {workflowId !== null && (
          <Button type="primary" ghost loading={startingFlow} disabled={busy} onClick={() => void openOrStartWorkflow()}>
            {workflowId ? "เปิด Workflow" : "✨ ทำต่อทีละขั้น (Workflow)"}
          </Button>
        )}
        <Popconfirm
          title="Delete this video?"
          description="Its shots are deleted. Clips already made stay in the Generations tab."
          okText="Delete video"
          okButtonProps={{ danger: true }}
          onConfirm={() => void removeVideo()}
        >
          <Button danger disabled={busy}>Delete video</Button>
        </Popconfirm>
        </Space>
      </div>

      <Typography.Paragraph type="secondary">
        {shots.length} shot{shots.length === 1 ? "" : "s"} · {totalSeconds} seconds
        {totalPrice !== undefined
          ? ` · ≈ ${formatUsd(totalPrice)} if every shot is made once (retakes cost again)`
          : ""}
        . Generate each shot when its prompt and picture are ready; join the clips
        in your editor afterwards.
      </Typography.Paragraph>

      {video.topic !== "" && (
        <div style={{ margin: "0 0 16px" }}>
          <Typography.Text type="secondary" style={{ fontSize: 12 }}>
            หัวข้อที่ให้ AI ร่าง · Topic (อ่านอย่างเดียว)
          </Typography.Text>
          <div
            style={{
              marginTop: 4,
              padding: "8px 12px",
              border: "1px solid var(--acmp-dashed, #d9d9d9)",
              borderRadius: 8,
              whiteSpace: "pre-wrap",
              maxHeight: 160,
              overflowY: "auto",
            }}
          >
            {video.topic}
          </div>
        </div>
      )}

      <div style={{ margin: "0 0 16px" }}>
        <Typography.Text>โมเดลวิดีโอของวิดีโอนี้ · Video model</Typography.Text>
        <div style={{ marginTop: 4 }}>
          <VideoModelField
            model={video.videoModel}
            audio={video.videoAudio}
            pricing={pricing}
            aspect={video.aspect}
            disabled={busy || anyPending}
            onChange={(m, a) => void changeModel(m, a)}
          />
        </div>
        <div style={{ marginTop: 12 }}>
          <Typography.Text>ขนาดภาพของวิดีโอนี้ · Frame shape</Typography.Text>
          <div style={{ marginTop: 4 }}>
            <AspectField
              value={video.aspect}
              pricing={pricing}
              model={video.videoModel}
              disabled={busy || anyPending}
              onChange={(a) => void changeAspect(a)}
            />
          </div>
          <Typography.Text type="secondary" style={{ display: "block", fontSize: 12, marginTop: 4 }}>
            เปลี่ยนแล้วมีผลกับรูปและคลิปที่สร้างหลังจากนี้ รูปที่สร้างไว้แล้วไม่เปลี่ยน
          </Typography.Text>
        </div>
        <div style={{ marginTop: 12 }}>
          <Typography.Text>กล้องของวิดีโอนี้ · Camera</Typography.Text>
          <div style={{ marginTop: 4 }}>
            <CameraField value={video.camera} disabled={busy || anyPending} onChange={(c) => void changeCamera(c)} />
          </div>
          <Typography.Text type="secondary" style={{ display: "block", fontSize: 12, marginTop: 4 }}>
            มีผลกับสิ่งที่ AI เขียนต่อจากนี้ (Draft, ให้ AI แก้ช็อตนี้, ตรวจด้วย AI) ช็อตที่เขียนไว้แล้วไม่เปลี่ยน
          </Typography.Text>
        </div>
        {makesSound && (video.mode === "review" || video.mode === "singletake") && (
          <div style={{ marginTop: 12 }}>
            <Checkbox checked={video.music} disabled={busy || anyPending} onChange={(e) => void changeMusic(e.target.checked)}>
              ใส่เพลงในคลิป · Music in the clip
            </Checkbox>
            <Typography.Text type="secondary" style={{ display: "block", fontSize: 12, marginTop: 4 }}>
              คลิปเดียวจึงใส่เพลงได้โดยไม่มีรอยต่อ แต่เพลงจะติดอยู่ในคลิป เอาออกภายหลังไม่ได้ ไม่ติ๊ก = ไม่มีเพลง ไปใส่ในโปรแกรมตัดต่อ
            </Typography.Text>
          </div>
        )}
        {(pricingFor(pricing, video.videoModel)?.referenceImages ?? 0) > 0 && (
          <div style={{ marginTop: 12 }}>
            <Typography.Text>สินค้าของวิดีโอนี้ · Product</Typography.Text>
            <div style={{ marginTop: 4 }}>
              <VideoProductField
                videoId={videoId}
                productId={video.productId}
                disabled={busy || anyPending}
                onChanged={(id) => setVideo((cur) => (cur ? { ...cur, productId: id } : cur))}
              />
            </div>
          </div>
        )}
      </div>

      <SceneBox
        video={video}
        makesSound={makesSound}
        onSaved={(v) =>
          setVideo((cur) =>
            cur ? { ...cur, scene: v.scene, sceneTh: v.sceneTh, sceneSound: v.sceneSound, sceneSoundTh: v.sceneSoundTh } : cur,
          )
        }
      />

      <ScenesPanel
        videoId={videoId}
        scenes={scenes}
        shots={shots}
        makesSound={makesSound}
        onScenes={setScenes}
        onShots={(changed) => setShots((cur) => cur.map((s) => changed.find((c) => c.id === s.id) ?? s))}
      />

      <Card
        size="small"
        style={{ marginBottom: 16 }}
        title="นักแสดงในเรื่องนี้ · Cast of this video"
        extra={
          videoCast.some((m) => m.role !== "style") && shots.length > 0 ? (
            <Button size="small" loading={assigningCast} disabled={busy || anyPending} onClick={confirmAssignCast}>
              ✨ ให้ AI จัดว่าใครอยู่ในช็อตไหน
            </Button>
          ) : undefined
        }
      >
        {castStale && videoCast.some((m) => m.role !== "style") && shots.length > 0 && (
          <Alert
            type="warning"
            showIcon
            style={{ marginBottom: 12 }}
            title="Cast เปลี่ยนหลังเขียนบท"
            description="บทของช็อตเขียนไว้ก่อน Cast ชุดนี้ ตัวละครใหม่อาจไม่ถูกพูดถึงในพรอมต์ภาพเลย (จึงไม่โผล่ในรูป) ให้ AI ปรับบทให้ตรงกับนักแสดงตอนนี้ได้"
            action={
              <Space orientation="vertical" size={4}>
                <Button size="small" type="primary" loading={fittingCast} disabled={busy || anyPending} onClick={confirmFitCast}>
                  ✨ ปรับบทตามนักแสดง
                </Button>
                <Button size="small" type="text" disabled={fittingCast} onClick={() => void dismissCastStale()}>
                  ไม่ต้อง บทใช้ได้แล้ว
                </Button>
              </Space>
            }
          />
        )}
        <CastSection key={castBoxKey} profileId={profileId} provider="fal" videoId={videoId} onLoaded={onCastLoaded} />
      </Card>

      <Storyboard
        shots={shots}
        busy={busy}
        onApprove={(s, a) => void approve(s, a)}
      />

      <ReviewPanel
        videoId={videoId}
        shotCount={shots.length}
        disabled={busy}
        onFix={(shotId, instruction) => {
          setPendingRevise({ shotId, instruction, key: Date.now() });
          openShot(shotId);
        }}
      />

      <Space orientation="vertical" size={16} style={{ width: "100%" }}>
        {shots.map((shot) => (
          <div key={shot.id}>
          <ShotScenePicker
            videoId={videoId}
            shot={shot}
            scenes={scenes}
            disabled={busy}
            onChanged={(changed) => setShots((cur) => cur.map((s) => changed.find((c) => c.id === s.id) ?? s))}
          />
          {videoCast.length > 0 && (
            <ShotCastPicker
              videoId={videoId}
              shot={shot}
              cast={videoCast}
              disabled={busy}
              clipRefsEnabled={(pricingFor(pricing, video.videoModel)?.referenceImages ?? 0) > 0}
              onChanged={(changed) => setShots((cur) => cur.map((s) => (s.id === changed.id ? changed : s)))}
            />
          )}
          <ShotCard
            pendingRevise={pendingRevise?.shotId === shot.id ? pendingRevise : null}
            onPendingReviseDone={() => setPendingRevise(null)}
            shot={shot}
            count={shots.length}
            perSecond={perSecond}
            lipsyncModels={pricingFor(pricing, video.videoModel)?.spokenLines === true ? undefined : pricing?.lipsync}
            onSetLipsync={(key) => void chooseLipsync(shot, key)}
            secondsOptions={secondsOptions}
            multiPrompt={pricingFor(pricing, video.videoModel)?.multiPrompt === true}
            beatRules={beatRulesFor(pricingFor(pricing, video.videoModel))}
            spokenLines={pricingFor(pricing, video.videoModel)?.spokenLines === true}
            voiceover={video.voiceover}
            endPicture={pricingFor(pricing, video.videoModel)?.endPicture !== false}
            busy={busy}
            onSave={(d) => save(shot, d)}
            onChoosePicture={(d) => setChoosing({ shot, draft: d, end: false })}
            onRemovePicture={(d) => removePicture(shot, d)}
            canUseNextAsEnd={shots.some(
              (s) => s.position === shot.position + 1 && s.imageId !== "",
            )}
            onChooseEnd={(d) => setChoosing({ shot, draft: d, end: true })}
            hasPreviousEnd={shots.some(
              (s) => s.position === shot.position - 1 && s.endImageId !== "",
            )}
            onStartFromPreviousEnd={(d) => void startFromPreviousEnd(shot, d)}
            onOpenTakes={() => setComparing(shot)}
            onUseNextAsEnd={(d) => void endOnNextPicture(shot, d)}
            onRemoveEnd={(d) => removeEndPicture(shot, d)}
            narrator={narrator}
            onMakeVoice={(d) => confirmMakeVoice(shot, d)}
            onRemoveVoice={() => removeVoice(shot)}
            onGenerate={(d) => confirmGenerate(shot, d)}
            onMove={(dir) => void move(shot, dir)}
            onDelete={() => void remove(shot)}
          />
          </div>
        ))}
      </Space>

      <Button
        style={{ marginTop: 16 }}
        disabled={busy || shots.length >= MAX_SHOTS}
        onClick={() => void add()}
      >
        {shots.length >= MAX_SHOTS ? `At most ${MAX_SHOTS} shots` : "Add a shot"}
      </Button>

      <ClipList videoId={videoId} title={video.title} shots={shots} />

      <GenerateDock
        shots={shots}
        perSecond={perSecond}
        lipsyncModels={pricing?.lipsync}
        busy={busy}
        onMakeApproved={confirmMakeApproved}
      />

      <TakesModal
        open={comparing !== null}
        videoId={videoId}
        shot={comparing}
        onClose={() => setComparing(null)}
        onChanged={(next) => {
          replaceShot(next);
          setComparing(next);
        }}
      />
      <PictureModal
        open={choosing !== null}
        profileId={profileId}
        videoId={videoId}
        videoProductId={video.productId}
        shotCastIds={choosing?.shot.castIds ?? null}
        end={choosing?.end ?? false}
        scenePrefix={choosing ? sceneOfShot(choosing.shot, video, scenes).text : video.scene}
        aspect={video.aspect}
        context={choosing ? `shot:${choosing.shot.id}:${choosing.end ? "end" : "start"}` : undefined}
        initialPrompt={
          choosing
            ? choosing.end
              ? { english: choosing.draft.endPicturePrompt, thai: choosing.draft.endPicturePromptTh }
              : { english: choosing.draft.picturePrompt, thai: choosing.draft.picturePromptTh }
            : { english: "", thai: "" }
        }
        // A starting picture can match the other shots' scene; an END picture is
        // made from the shot's own starting picture (same camera, only the pose
        // changes), since the clip morphs whatever differs between the two.
        scenePictures={
          choosing?.end
            ? choosing.shot.imageId !== ""
              ? [{ imageId: choosing.shot.imageId, label: "Starting picture" }]
              : []
            : [
                // The picture of this shot's own place goes first (it is ticked by default), then the
                // other shots made in the same place.
                ...(choosing && sceneOfShot(choosing.shot, video, scenes).imageId !== ""
                  ? [{ imageId: sceneOfShot(choosing.shot, video, scenes).imageId, label: `Scene: ${sceneOfShot(choosing.shot, video, scenes).label}` }]
                  : []),
                ...shots
                  .filter((s) => s.imageId !== "" && s.id !== choosing?.shot.id && s.sceneId === (choosing?.shot.sceneId ?? ""))
                  .map((s) => ({ imageId: s.imageId, label: `Shot ${s.position}` })),
              ]
        }
        onClose={() => setChoosing(null)}
        onPick={pickPicture}
      />
    </div>
  );
}
