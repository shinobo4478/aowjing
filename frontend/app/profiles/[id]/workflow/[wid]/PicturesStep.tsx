"use client";

import { useEffect, useMemo, useRef, useState } from "react";
import { Alert, App, Button, Select, Space, Tag, Typography } from "antd";
import { ZoomableImage } from "@/components/ZoomableImage";
import { assignShotCast, createKeyframe, getKeyframe, imageSrc, listCast, listPickableProducts, listVideoCast, updateShot } from "@/lib/api";
import { formatUsd } from "@/lib/format";
import { sceneOfShot } from "@/lib/scenes";
import {
  countPictures,
  isChained,
  castForShot,
  isCloseOnLead,
  needsEnd,
  pickCastIds,
  planPictures,
  slotKey,
  type PlanShot,
  type ShotCastMember,
  type SlotInfo,
  type SlotKind,
} from "@/lib/workflowPictures";
import type { Shot, ShotInput } from "@/lib/types";
import { refreshCredits } from "../../../../CreditsBadge";
import FlowStep, { type StepStatus } from "./FlowStep";
import type { WfCtx } from "./useWorkflow";

const POLL_MS = 3000;

/** How many pictures of the video's product go into a review's first-frame picture request. */
const PRODUCT_PICTURES_IN_FRAME = 2;

const planShot = (s: Shot): PlanShot => ({
  id: s.id,
  picturePrompt: s.picturePrompt,
  endPicturePrompt: s.endPicturePrompt,
  imageId: s.imageId,
  endImageId: s.endImageId,
  hasImageUrl: s.imageUrl !== "",
});

/** A shot's whole plan as the server wants it, with the stored pictures given. */
function shotInput(s: Shot, imageId: string, endImageId: string): ShotInput {
  return {
    prompt: s.prompt,
    picturePrompt: s.picturePrompt,
    endPicturePrompt: s.endPicturePrompt,
    promptTh: s.promptTh,
    picturePromptTh: s.picturePromptTh,
    endPicturePromptTh: s.endPicturePromptTh,
    narrationTh: s.narrationTh,
    seconds: s.seconds,
    imageUrl: s.imageUrl,
    imageId,
    endImageId,
  };
}

/**
 * Step: the pictures of every shot. When the owner confirms the price, this makes the starting
 * picture of each shot and, for the shots the draft chains into the next one, the end picture,
 * in the order they can be made (an end picture needs its starting picture; a chained shot
 * starts from the end picture before it, at no cost). Every picture is made with the scene's
 * picture and the cast as references. It works while this page is open: a timer asks for
 * what is ready, assigns finished pictures to their shots and makes the next requests.
 */
export default function PicturesStep({ ctx, status }: { ctx: WfCtx; status: StepStatus }) {
  const { message, modal } = App.useApp();
  const { state, patch } = ctx;
  const approved = state.pictures?.approved ?? false;
  const slots = useMemo(() => state.pictures?.slots ?? {}, [state.pictures?.slots]);

  // The newest data for the timer, which outlives a render.
  const ctxRef = useRef(ctx);
  useEffect(() => {
    ctxRef.current = ctx;
  });
  const [infos, setInfos] = useState<Record<string, SlotInfo>>({});
  const [working, setWorking] = useState(false);
  // Whether the film has anyone in its cast (so "who is in each shot" means something).
  const [hasFilmCast, setHasFilmCast] = useState(false);
  const videoIdForCast = ctx.video.id;
  useEffect(() => {
    listVideoCast(videoIdForCast)
      .then((r) => setHasFilmCast(r.cast.some((m) => m.role !== "style")))
      .catch(() => setHasFilmCast(false));
  }, [videoIdForCast, ctx.shots.length]);
  const busy = useRef(false);

  const planShots = ctx.shots.map(planShot);
  const plan = planPictures(planShots, infos);
  const toMake = countPictures(planShots);
  const allDone = ctx.shots.length > 0 && plan.done;

  function setModel(model: string) {
    patch((s) => ({ ...s, pictureModel: model }));
  }

  // Shots nobody has said who is in: the picture would be made from a guess at the prompt's words.
  const unassigned = ctx.shots.filter((s) => s.castIds === null).length;
  const [assigning, setAssigning] = useState(false);
  async function assignCast(then?: () => void) {
    setAssigning(true);
    try {
      const r = await assignShotCast(ctx.video.id);
      await ctx.reloadVideo();
      refreshCredits();
      message.success(`AI จัดตัวละครเข้าช็อตแล้ว (${r.model}) ราคา ${formatUsd(r.costUsd)}`);
      then?.();
    } catch (err) {
      message.error(err instanceof Error ? err.message : "จัดตัวละครเข้าช็อตไม่สำเร็จ");
    } finally {
      setAssigning(false);
    }
  }
  function confirmAssign() {
    modal.confirm({
      title: "ให้ AI จัดว่าใครอยู่ในช็อตไหน?",
      content: `AI อ่านคำอธิบายภาพ การเคลื่อนไหว และบทของแต่ละช็อต แล้วเลือกตัวละครจาก Cast ที่ต้องอยู่ในรูปเริ่มต้น (ค่าใช้จ่ายเป็นค่า token ไม่กี่เซ็นต์ที่สุด) ช็อตที่คุณตั้งไว้เองแล้วไม่ถูกแก้ ตรวจและแก้ได้ที่ "ใครอยู่ในช็อต" ของแต่ละช็อตในหน้าวิดีโอ`,
      okText: "จัดให้ (ไม่กี่เซ็นต์ที่สุด)",
      cancelText: "ยกเลิก",
      onOk: () => assignCast(),
    });
  }

  function confirmStart() {
    const total = ctx.pricePerPicture * toMake;
    modal.confirm({
      title: `สร้างรูปของทุกช็อต (${toMake} รูป)?`,
      content: (
        <>
          <p style={{ margin: "0 0 8px" }}>
            {toMake} รูป × {formatUsd(ctx.pricePerPicture)} ≈ <strong>{formatUsd(total)}</strong> หักจากเครดิต fal.ai
          </p>
          <p style={{ margin: 0, fontSize: 13 }}>
            นับเฉพาะรูปเริ่มต้นของช็อตที่ไม่ได้ต่อจากภาพจบก่อนหน้า และภาพจบของช็อตที่ร่างกำหนดไว้ ช็อตที่ต่อกันใช้ภาพจบของช็อตก่อนเป็นภาพเริ่มต้น
            ไม่เสียเพิ่ม ระบบทำต่อเองทีละรอบขณะหน้านี้เปิดอยู่ และหยุดได้ตลอด
          </p>
        </>
      ),
      okText: `สร้างรูป (≈ ${formatUsd(total)})`,
      cancelText: "ยกเลิก",
      onOk: () => patch((s) => ({ ...s, pictures: { approved: true, slots: s.pictures?.slots ?? {} } })),
    });
  }

  function pause() {
    patch((s) => ({ ...s, pictures: { approved: false, slots: s.pictures?.slots ?? {} } }));
  }

  /** Asks for the slot again, after a failure: it costs a picture again, so it asks first. */
  function confirmRetry(shotId: string, kind: SlotKind) {
    modal.confirm({
      title: "ลองสร้างรูปนี้อีกครั้ง?",
      content: `ใช้ ${formatUsd(ctx.pricePerPicture)} ต่อรูป หักจากเครดิต fal.ai`,
      okText: `ลองอีกครั้ง (≈ ${formatUsd(ctx.pricePerPicture)})`,
      cancelText: "ยกเลิก",
      onOk: () => {
        patch((s) => {
          const next = { ...(s.pictures?.slots ?? {}) };
          delete next[slotKey(shotId, kind)];
          return { ...s, pictures: { approved: true, slots: next } };
        });
        setInfos((cur) => {
          const next = { ...cur };
          delete next[slotKey(shotId, kind)];
          return next;
        });
      },
    });
  }

  // One round of work: look at the requests made, assign what is finished, ask for what is ready.
  async function round() {
    const c = ctxRef.current;
    const shots = await c.reloadVideo();
    const current = c.state.pictures?.slots ?? {};

    // 1. Where each request stands.
    const nextInfos: Record<string, SlotInfo> = {};
    for (const [key, id] of Object.entries(current)) {
      try {
        const k = await getKeyframe(id);
        nextInfos[key] = { status: k.status, imageId: k.status === "succeeded" ? (k.imageIds[0] ?? "") : "" };
      } catch {
        nextInfos[key] = { status: "failed", imageId: "" }; // the request is gone
      }
    }
    setInfos(nextInfos);

    // 2. What to do now.
    const next = planPictures(shots.map(planShot), nextInfos);
    if (next.actions.length === 0) return;
    const byId = new Map(shots.map((s) => [s.id, s]));

    // The cast and the scene picture that go into every starting picture.
    const requests = next.actions.filter((a) => a.type === "request");
    let castIds: string[] = [];
    // The lead and the style reference only (for a close-up of the lead).
    let leadOnlyIds: string[] = [];
    // The film's cast as far as naming goes (to keep out whoever a shot does not mention).
    let shotMembers: ShotCastMember[] = [];
    if (requests.length > 0) {
      // Who is in THIS film (its own cast) and the profile's style frame.
      const [filmCast, library] = await Promise.all([listVideoCast(c.video.id), listCast(c.profile.id)]);
      const list = { cast: [...library.cast.filter((m) => m.role === "style"), ...filmCast.cast] };
      // A shot carries the picture of ITS place (one of the video's places, or the single scene's):
      // keep one slot free for it when any place has a picture.
      const anySceneImage = (c.state.scene?.imageId ?? "") !== "" || c.scenes.some((s) => s.imageId !== "");
      const budget = c.models.maxPictures - (anySceneImage ? 1 : 0) - (c.state.format === "review" ? PRODUCT_PICTURES_IN_FRAME : 0);
      const preferred = c.state.cast?.done ? c.state.cast.castIds : null;
      const members = list.cast;
      shotMembers = members.map((m) => ({ id: m.id, role: m.role, name: m.name, note: m.note, callName: m.callName }));
      castIds = pickCastIds(
        // Once the places are chosen a cast "place" would be a second, different picture of the
        // place in every shot: leave it out (the scene step owns the places).
        list.cast
          .filter((m) => !(m.role === "place" && c.state.scene?.done))
          .map((m) => ({ id: m.id, role: m.role, pictureCount: m.imageIds.length })),
        preferred,
        budget,
      );
      leadOnlyIds = castIds.filter((id) => {
        const m = members.find((x) => x.id === id);
        return m !== undefined && (m.role === "hero" || m.role === "style");
      });
    }

    // A one-clip review: the real product (its first pictures) goes into the first-frame picture, so the bottle in
    // the frame is the real one and the clip starts from it.
    let productPictureIds: string[] = [];
    if (c.state.format === "review" && c.video.productId && requests.length > 0) {
      const all = await listPickableProducts();
      const mine = all.find((p) => p.id === c.video.productId);
      productPictureIds = (mine?.pictures ?? []).slice(0, PRODUCT_PICTURES_IN_FRAME).map((p) => p.imageId);
    }

    for (const a of next.actions) {
      const shot = byId.get(a.shotId);
      if (!shot) continue;
      if (a.type === "assign") {
        const updated = await updateShot(
          c.video.id,
          shot.id,
          a.kind === "start" ? shotInput(shot, a.imageId, shot.endImageId) : shotInput(shot, shot.imageId, a.imageId),
        );
        byId.set(updated.id, updated);
      } else if (a.kind === "start") {
        // The place of THIS shot: its own scene when it has one, else the video's (with the
        // single-scene picture the scene step kept in the state).
        const place = sceneOfShot(shot, c.video, c.scenes);
        const scene = place.text;
        const sceneImage = place.imageId || (shot.sceneId === "" ? (c.state.scene?.imageId ?? "") : "");
        const k = await createKeyframe({
          profileId: c.profile.id,
          prompt: scene ? `${scene} ${shot.picturePrompt}` : shot.picturePrompt,
          model: c.model,
          count: 1,
          // Only who THIS shot's picture names (plus the lead and the style frame), so a character of a
          // later shot is not drawn into this one.
          // The shot's own list ("ใครอยู่ในช็อต") when it has one; else a guess from the prompt.
          castIds:
            shot.castIds !== null
              ? castIds.filter((id) => shotMembers.find((m) => m.id === id)?.role === "style" || shot.castIds?.includes(id))
              : isCloseOnLead(shot.picturePrompt)
                ? leadOnlyIds
                : castForShot(castIds, shotMembers, shot.picturePrompt, shot.picturePromptTh),
          productPictureIds: productPictureIds.length > 0 ? productPictureIds : undefined,
          sceneImageIds: sceneImage ? [sceneImage] : [],
          context: slotKey(shot.id, "start"),
          aspect: c.video.aspect,
        });
        remember(slotKey(shot.id, "start"), k.id);
      } else {
        // An end picture is made from the starting picture: only the pose changes.
        const k = await createKeyframe({
          profileId: c.profile.id,
          prompt: shot.endPicturePrompt,
          model: c.model,
          count: 1,
          castIds: [],
          sceneImageIds: [shot.imageId],
          sameCamera: true,
          context: slotKey(shot.id, "end"),
          aspect: c.video.aspect,
        });
        remember(slotKey(shot.id, "end"), k.id);
      }
    }
    refreshCredits();
    await c.reloadVideo();
  }

  function remember(key: string, keyframeId: string) {
    patch((s) => ({
      ...s,
      pictures: { approved: s.pictures?.approved ?? true, slots: { ...(s.pictures?.slots ?? {}), [key]: keyframeId } },
    }));
    // The timer's next round reads the state through ctxRef, which updates on render.
    setInfos((cur) => ({ ...cur, [key]: { status: "pending", imageId: "" } }));
  }

  // Everything is made: the approval is used up. (If shots are changed later, asking again is a new price.)
  useEffect(() => {
    if (allDone && approved) pause();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [allDone, approved]);

  // The timer: while the owner has approved, and until everything is made.
  useEffect(() => {
    if (!approved || allDone) return;
    const run = async () => {
      if (busy.current) return;
      busy.current = true;
      setWorking(true);
      try {
        await round();
      } catch (err) {
        // A refusal (the daily limit, a bad request) stops the work; nothing is retried by itself.
        message.error(err instanceof Error ? err.message : "The pictures could not be made.");
        pause();
      } finally {
        busy.current = false;
        setWorking(false);
      }
    };
    void run();
    const iv = setInterval(() => void run(), POLL_MS);
    return () => clearInterval(iv);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [approved, allDone]);

  const stateOf = (shot: Shot, kind: SlotKind): { label: string; tone: "done" | "work" | "wait" | "fail" | "none" } => {
    const has = kind === "start" ? shot.imageId !== "" || shot.imageUrl !== "" : shot.endImageId !== "";
    if (has) return { label: "เสร็จ", tone: "done" };
    const i = ctx.shots.findIndex((s) => s.id === shot.id);
    if (kind === "start" && isChained(planShots, i)) return { label: "ใช้ภาพจบของช็อตก่อน", tone: "wait" };
    const info = infos[slotKey(shot.id, kind)];
    if (info?.status === "pending") return { label: "กำลังสร้าง…", tone: "work" };
    if (info?.status === "failed") return { label: "ไม่สำเร็จ", tone: "fail" };
    return { label: approved ? "รอคิว" : "ยังไม่เริ่ม", tone: "none" };
  };

  return (
    <FlowStep
      n={ctx.state.format === "review" || ctx.state.format === "singletake" ? 3 : 4}
      title="รูปของแต่ละช็อต · Shot pictures"
      subtitle="สร้างรูปเริ่มต้นและรูปจบตามร่าง โดยใช้รูปฉากและตัวละครเป็นต้นแบบ"
      status={status}
      extra={
        <Space wrap>
          <Select
            aria-label="Picture model"
            size="small"
            value={ctx.model}
            onChange={setModel}
            disabled={approved}
            style={{ minWidth: 220 }}
            options={ctx.models.models.map((m) => ({ value: m.key, label: `${m.label} — ${formatUsd(m.priceUsd)} per picture` }))}
          />
        </Space>
      }
    >
      <div style={{ display: "grid", gap: 12, gridTemplateColumns: "repeat(auto-fill, minmax(190px, 1fr))" }}>
        {ctx.shots.map((shot) => (
          <div key={shot.id} style={{ border: "1px solid var(--acmp-rule)", borderRadius: 12, padding: 10, background: "var(--acmp-inset)" }}>
            <Typography.Text strong>Shot {shot.position}</Typography.Text>
            <div style={{ display: "flex", gap: 8, marginTop: 6 }}>
              <Slot ctxShots={ctx.shots} shot={shot} kind="start" state={stateOf(shot, "start")} onRetry={confirmRetry} />
              {needsEnd(planShots, ctx.shots.indexOf(shot)) && (
                <Slot ctxShots={ctx.shots} shot={shot} kind="end" state={stateOf(shot, "end")} onRetry={confirmRetry} />
              )}
            </div>
          </div>
        ))}
      </div>

      {hasFilmCast && unassigned > 0 && !approved && !allDone && (
        <Alert
          style={{ marginTop: 12 }}
          type="warning"
          showIcon
          title={`${unassigned} ช็อตยังไม่ได้ระบุว่าใครอยู่ในรูป ระบบจะเดาจากถ้อยคำใน prompt ซึ่งอาจพลาด (เช่นยานที่ prompt เรียกว่า spacecraft)`}
          action={
            <Button size="small" loading={assigning} onClick={confirmAssign}>
              ให้ AI จัดให้
            </Button>
          }
        />
      )}
      <Space wrap style={{ marginTop: 16 }}>
        {!approved && !allDone && (
          <Button type="primary" disabled={status === "todo" || toMake === 0} onClick={confirmStart}>
            สร้างรูปทุกช็อต ({toMake} รูป ≈ {formatUsd(ctx.pricePerPicture * toMake)})
          </Button>
        )}
        {approved && !allDone && (
          <>
            <Button onClick={pause}>หยุดชั่วคราว</Button>
            <Typography.Text type="secondary" style={{ fontSize: 12 }}>
              {working ? "กำลังทำงาน… " : ""}
              กำลังสร้าง {Object.values(infos).filter((i) => i.status === "pending").length} รูป · ปล่อยหน้านี้ไว้เปิดอยู่
            </Typography.Text>
          </>
        )}
        {allDone && <Tag color="green">รูปครบทุกช็อตแล้ว</Tag>}
        {plan.failed.length > 0 && <Tag color="red">{plan.failed.length} รูปไม่สำเร็จ ลองใหม่ที่ช็อตนั้น</Tag>}
      </Space>
    </FlowStep>
  );
}

function Slot({
  shot,
  kind,
  state,
  ctxShots,
  onRetry,
}: {
  shot: Shot;
  kind: SlotKind;
  state: { label: string; tone: "done" | "work" | "wait" | "fail" | "none" };
  ctxShots: Shot[];
  onRetry: (shotId: string, kind: SlotKind) => void;
}) {
  void ctxShots;
  const id = kind === "start" ? shot.imageId : shot.endImageId;
  return (
    <div style={{ width: 82 }}>
      <Typography.Text type="secondary" style={{ fontSize: 11, display: "block" }}>
        {kind === "start" ? "เริ่มต้น" : "จบ"}
      </Typography.Text>
      {id ? (
        <ZoomableImage src={imageSrc(id)} alt={`${kind} picture of shot ${shot.position}`} downloadName={`shot-${String(shot.position).padStart(2, "0")}-${kind}`} width={82} height={146} />
      ) : (
        <div
          style={{
            width: 82,
            height: 146,
            border: "1px dashed var(--acmp-dashed)",
            borderRadius: 10,
            display: "flex",
            alignItems: "center",
            justifyContent: "center",
            textAlign: "center",
            padding: 4,
          }}
        >
          <Typography.Text type={state.tone === "fail" ? "danger" : state.tone === "work" ? "warning" : "secondary"} style={{ fontSize: 11 }}>
            {state.label}
          </Typography.Text>
        </div>
      )}
      {state.tone === "fail" && (
        <Button size="small" type="link" style={{ padding: 0, fontSize: 11 }} onClick={() => onRetry(shot.id, kind)}>
          ลองอีกครั้ง
        </Button>
      )}
    </div>
  );
}
