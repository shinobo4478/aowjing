"use client";

import { useEffect, useRef, useState } from "react";
import { App, Button, Checkbox, Input, Select, Space, Tag, Typography } from "antd";
import { ZoomLink } from "@/components/ZoomableImage";
import {
  assignShotScenes,
  createKeyframe,
  createScene,
  deleteScene,
  getLatestKeyframe,
  imageSrc,
  planWorkflowScenes,
  setVideoScene,
} from "@/lib/api";
import { formatUsd } from "@/lib/format";
import { usePromptPair } from "@/lib/promptPair";
import type { WorkflowSceneOption } from "@/lib/types";
import { refreshCredits } from "../../../../CreditsBadge";
import PromptPairField from "../../PromptPairField";
import FlowStep, { type StepStatus } from "./FlowStep";
import { useKeyframeContext, type WfCtx } from "./useWorkflow";

/** The number that names an option's picture request (older options use their index). */
const kOf = (o: WorkflowSceneOption, i: number) => o.k ?? i;
const sceneContext = (workflowId: string, k: number) => `wf:${workflowId}:scene:${k}`;
const MAX_K = 99; // the server's context pattern allows two digits

const shorten = (s: string, n: number) => {
  const flat = s.replace(/\s+/g, " ").trim();
  return flat.length > n ? `${flat.slice(0, n - 1)}…` : flat;
};

/**
 * Step: the places of the film. A short film may happen in more than one place, so the AI plans
 * the places the story needs and which shot happens in which; the owner ticks the places to use,
 * edits their text, makes a picture of each and changes which shot is where. The first option is
 * the draft's own scene. Using them saves the places on the video (one place = the video's scene;
 * several = one scene each, every shot naming its own), and each shot picture is later made in ITS place,
 * with that place's picture as the reference.
 */
export default function SceneStep({ ctx, status }: { ctx: WfCtx; status: StepStatus }) {
  const { message, modal } = App.useApp();
  const { state, patch, video, workflow, shots } = ctx;
  const [busy, setBusy] = useState(false);
  const [tick, setTick] = useState(0);

  const draftOption: WorkflowSceneOption = { scene: video.scene, sceneTh: video.sceneTh, source: "draft" };
  const scene = state.scene ?? { options: [], chosen: -1, imageId: "", done: false, skipped: false };
  const options: WorkflowSceneOption[] = scene.options.length > 0 ? scene.options : video.scene ? [draftOption] : [];

  // The places in use (default: all of them) and, per shot, the place it happens in.
  const selected = (
    scene.selected ?? (scene.chosen >= 0 ? [scene.chosen] : options.map((_, i) => i))
  ).filter((i) => i >= 0 && i < options.length);
  const effSelected = selected.length > 0 ? selected : options.length > 0 ? [0] : [];
  const assign = shots.map((_, si) => {
    const a = scene.assign?.[si];
    return a !== undefined && effSelected.includes(a) ? a : (effSelected[0] ?? 0);
  });

  function setScene(change: Partial<NonNullable<typeof state.scene>>) {
    patch((s) => ({
      ...s,
      scene: { options, chosen: -1, imageId: "", done: false, skipped: false, ...(s.scene ?? {}), ...change },
    }));
  }

  function editOption(i: number, change: Partial<WorkflowSceneOption>) {
    setScene({ options: options.map((o, j) => (j === i ? { ...o, ...change } : o)), selected: effSelected, assign });
  }

  function toggleSelected(i: number, on: boolean) {
    const next = on ? [...effSelected, i].sort((a, b) => a - b) : effSelected.filter((j) => j !== i);
    if (next.length === 0) return; // at least one place
    setScene({ options, selected: next, assign: assign.map((a) => (next.includes(a) ? a : next[0])) });
  }

  // ---- the AI plans the places and the shot assignment -------------------------------------
  function confirmPlan() {
    modal.confirm({
      title: "ให้ AI วางฉากทั้งเรื่อง?",
      content:
        "AI อ่านเรื่องกับช็อตทั้งหมด แล้วเสนอสถานที่ที่เรื่องต้องใช้ (1–4 ที่) พร้อมบอกว่าแต่ละช็อตอยู่ที่ไหน คุณเลือกและแก้ได้ทุกอย่างหลังจากนั้น ค่าใช้จ่ายเป็นค่า token ประมาณไม่กี่เซ็นต์ที่สุด ยังไม่สร้างรูป ฉากที่มีอยู่ตอนนี้จะถูกแทนที่ด้วยข้อเสนอ",
      okText: "วางฉากเลย (ไม่กี่เซ็นต์ที่สุด)",
      cancelText: "ยกเลิก",
      onOk: () => plan(),
    });
  }

  async function plan() {
    setBusy(true);
    try {
      const r = await planWorkflowScenes(workflow.id);
      refreshCredits();
      // New numbers for the new options, so no old picture is shown under them.
      let seq = scene.seq ?? options.length;
      const next = r.scenes.map((s): WorkflowSceneOption => {
        const k = seq++ % (MAX_K + 1);
        return { scene: s.scene, sceneTh: s.sceneTh, name: s.name, source: "ai", k };
      });
      setScene({
        options: next,
        selected: next.map((_, i) => i),
        assign: r.assign,
        seq,
        chosen: -1,
        imageId: "",
        done: false,
        skipped: false,
      });
      message.success(`AI วางไว้ ${next.length} ฉาก (≈ ${formatUsd(r.costUsd)})`);
    } catch (err) {
      message.error(err instanceof Error ? err.message : "The scenes could not be planned.");
    } finally {
      setBusy(false);
    }
  }

  function addOption() {
    if (options.length >= 8) return;
    const seq = scene.seq ?? options.length;
    setScene({
      options: [...options, { scene: "", sceneTh: "", name: "", source: "manual", k: seq % (MAX_K + 1) }],
      selected: effSelected,
      assign,
      seq: seq + 1,
    });
  }

  // ---- pictures of the places ----------------------------------------------------------------
  function confirmPictures(which: number[]) {
    const total = ctx.pricePerPicture * which.length;
    modal.confirm({
      title: `สร้างรูปของ ${which.length} ฉาก?`,
      content: (
        <p style={{ margin: 0 }}>
          {which.length} ฉาก × 1 รูป × {formatUsd(ctx.pricePerPicture)} ≈ <strong>{formatUsd(total)}</strong> หักจากเครดิต fal.ai
          (รูปสถานที่เปล่าๆ ไม่มีคน)
        </p>
      ),
      okText: `สร้างรูป (≈ ${formatUsd(total)})`,
      cancelText: "ยกเลิก",
      onOk: () => makePictures(which),
    });
  }

  async function makePictures(which: number[]) {
    setBusy(true);
    try {
      // Keep the options as they are in the state first.
      setScene({ options, selected: effSelected, assign });
      for (const i of which) {
        await createKeyframe({
          profileId: ctx.profile.id,
          prompt: options[i].scene,
          model: ctx.model,
          count: 1,
          castIds: [],
          context: sceneContext(workflow.id, kOf(options[i], i)),
          aspect: ctx.video.aspect,
        });
      }
      refreshCredits();
      setTick((t) => t + 1);
    } catch (err) {
      message.error(err instanceof Error ? err.message : "Could not make the pictures.");
    } finally {
      setBusy(false);
    }
  }

  // ---- using the places: save them on the video --------------------------------------------
  async function applyScenes() {
    const chosen = effSelected;
    const missing = chosen.filter((i) => options[i].scene.trim() === "");
    if (missing.length > 0) {
      message.error(`ฉาก ${missing.map((i) => i + 1).join(", ")} ยังไม่มีข้อความ (ภาษาอังกฤษ)`);
      return;
    }
    setBusy(true);
    try {
      // The picture of each place, when one was made.
      const images: Record<number, string> = {};
      for (const i of chosen) {
        try {
          const kf = await getLatestKeyframe(ctx.profile.id, sceneContext(workflow.id, kOf(options[i], i)));
          images[i] = kf && kf.status === "succeeded" ? (kf.imageIds[0] ?? "") : "";
        } catch {
          images[i] = "";
        }
      }
      // Start clean: places made by an earlier "use" go away (their shots return to the video's scene).
      for (const old of ctx.scenes) await deleteScene(video.id, old.id);

      const first = options[chosen[0]];
      await setVideoScene(video.id, first.scene.trim(), first.sceneTh.trim());

      let singleImage = "";
      if (chosen.length === 1) {
        singleImage = images[chosen[0]] ?? "";
      } else {
        const rowOf: Record<number, string> = {};
        for (const i of chosen) {
          const row = await createScene(video.id, {
            name: (options[i].name ?? "").trim(),
            scene: options[i].scene.trim(),
            sceneTh: options[i].sceneTh.trim(),
            imageId: images[i] ?? "",
          });
          rowOf[i] = row.id;
        }
        await assignShotScenes(
          video.id,
          shots.map((s, si) => ({ shotId: s.id, sceneId: rowOf[assign[si]] ?? "" })),
        );
      }
      setScene({
        options,
        selected: chosen,
        assign,
        chosen: chosen[0],
        imageId: singleImage,
        done: true,
        skipped: false,
      });
      await ctx.reloadVideo();
      message.success(chosen.length === 1 ? "ใช้ฉากนี้แล้ว (บันทึกเป็นฉากของวิดีโอ)" : `ใช้ ${chosen.length} ฉากแล้ว`);
    } catch (err) {
      message.error(err instanceof Error ? err.message : "Could not save the scenes.");
    } finally {
      setBusy(false);
    }
  }

  function skip() {
    patch((s) => ({ ...s, scene: { options, chosen: -1, imageId: "", done: false, skipped: true } }));
  }

  const locked = scene.done;
  const todo = status === "todo";

  return (
    <FlowStep
      n={3}
      title="ฉาก · Scenes"
      subtitle="เรื่องเกิดที่ไหนบ้าง ให้ AI วางฉากให้ แล้วเลือก แก้ และกำหนดว่าช็อตไหนอยู่ฉากไหน รูปของแต่ละฉากเป็นต้นแบบให้ช็อตในฉากนั้น"
      status={status}
    >
      {scene.skipped && (
        <Space>
          <Tag>ข้ามขั้นตอนนี้</Tag>
          <Typography.Text type="secondary">ใช้ฉากของร่างโดยไม่มีรูปต้นแบบ</Typography.Text>
          <Button size="small" type="link" onClick={() => setScene({ skipped: false })}>
            กลับมาทำขั้นตอนนี้
          </Button>
        </Space>
      )}

      {!scene.skipped && (
        <>
          <div style={{ display: "grid", gap: 12, gridTemplateColumns: "repeat(auto-fill, minmax(280px, 1fr))" }}>
            {options.map((o, i) => (
              <SceneCard
                key={kOf(o, i)}
                ctx={ctx}
                index={i}
                option={o}
                used={effSelected.includes(i)}
                onlyOne={effSelected.length === 1}
                locked={locked}
                tick={tick}
                busy={busy}
                disabled={todo}
                onToggle={(on) => toggleSelected(i, on)}
                onEdit={(change) => editOption(i, change)}
                onMakePicture={() => confirmPictures([i])}
              />
            ))}
          </div>

          {effSelected.length > 1 && (
            <div style={{ marginTop: 16 }}>
              <Typography.Text strong>ช็อตไหนอยู่ฉากไหน</Typography.Text>
              <div style={{ display: "grid", gap: 6, marginTop: 6 }}>
                {shots.map((s, si) => (
                  <div key={s.id} style={{ display: "flex", gap: 8, alignItems: "center", flexWrap: "wrap" }}>
                    <Typography.Text style={{ minWidth: 64 }}>ช็อต {s.position}</Typography.Text>
                    <Select
                      size="small"
                      value={assign[si]}
                      disabled={locked || todo}
                      style={{ minWidth: 180 }}
                      onChange={(v) => setScene({ options, selected: effSelected, assign: assign.map((a, j) => (j === si ? v : a)) })}
                      options={effSelected.map((i) => ({
                        value: i,
                        label: (options[i].name ?? "").trim() || `ฉาก ${i + 1}`,
                      }))}
                    />
                    <Typography.Text type="secondary" style={{ fontSize: 12, flex: 1, minWidth: 160 }}>
                      {shorten(s.picturePromptTh || s.picturePrompt, 70)}
                    </Typography.Text>
                  </div>
                ))}
              </div>
            </div>
          )}

          {!locked && (
            <Space wrap style={{ marginTop: 16 }}>
              <Button onClick={confirmPlan} loading={busy} disabled={todo}>
                ให้ AI วางฉากทั้งเรื่อง
              </Button>
              <Button onClick={addOption} disabled={todo || busy || options.length >= 8}>
                + เพิ่มฉากเอง
              </Button>
              <Button
                onClick={() => confirmPictures(effSelected.filter((i) => options[i].scene.trim() !== ""))}
                loading={busy}
                disabled={todo || effSelected.length === 0}
              >
                สร้างรูปของ {effSelected.length} ฉากที่ใช้ (≈ {formatUsd(ctx.pricePerPicture * effSelected.length)})
              </Button>
              <Button
                type="primary"
                onClick={() => void applyScenes()}
                loading={busy}
                disabled={todo || effSelected.length === 0}
              >
                ใช้ {effSelected.length} ฉากนี้
              </Button>
              <Button type="text" onClick={skip} disabled={todo}>
                ข้าม
              </Button>
            </Space>
          )}
          {locked && (
            <Space style={{ marginTop: 12 }}>
              <Typography.Text type="secondary">ใช้ {effSelected.length} ฉากแล้ว</Typography.Text>
              <Button size="small" type="link" onClick={() => setScene({ done: false })}>
                เลือกใหม่
              </Button>
            </Space>
          )}
        </>
      )}
    </FlowStep>
  );
}

function SceneCard({
  ctx,
  index,
  option,
  used,
  onlyOne,
  locked,
  tick,
  busy,
  disabled,
  onToggle,
  onEdit,
  onMakePicture,
}: {
  ctx: WfCtx;
  index: number;
  option: WorkflowSceneOption;
  used: boolean;
  onlyOne: boolean;
  locked: boolean;
  tick: number;
  busy: boolean;
  disabled: boolean;
  onToggle: (on: boolean) => void;
  onEdit: (change: Partial<WorkflowSceneOption>) => void;
  onMakePicture: () => void;
}) {
  const { message } = App.useApp();
  const { kf, refresh } = useKeyframeContext(ctx.profile.id, sceneContext(ctx.workflow.id, kOf(option, index)));
  const firstTick = useRef(tick);
  useEffect(() => {
    if (tick !== firstTick.current) void refresh();
  }, [tick, refresh]);
  const imageId = kf?.status === "succeeded" ? (kf.imageIds[0] ?? "") : "";

  const [editing, setEditing] = useState(option.source === "manual" && option.scene === "" && option.sceneTh === "");
  const pair = usePromptPair("picture", option.sceneTh, option.scene);
  const [name, setName] = useState(option.name ?? "");
  const [saving, setSaving] = useState(false);

  async function saveEdit() {
    setSaving(true);
    try {
      const english = await pair.ensureEnglish();
      onEdit({ scene: english.trim(), sceneTh: pair.th.trim(), name: name.trim() });
      setEditing(false);
    } catch (err) {
      message.error(err instanceof Error ? err.message : "Failed to save the scene.");
    } finally {
      setSaving(false);
    }
  }

  const label = (option.name ?? "").trim() || `ฉาก ${index + 1}`;
  const tag =
    option.source === "draft" ? (
      <Tag>ฉากของร่าง</Tag>
    ) : option.source === "ai" ? (
      <Tag color="gold">AI วางให้</Tag>
    ) : (
      <Tag color="blue">เพิ่มเอง</Tag>
    );

  return (
    <div
      style={{
        border: used ? "2px solid var(--acmp-tungsten)" : "1px solid var(--acmp-rule)",
        borderRadius: 12,
        padding: 12,
        background: "var(--acmp-inset)",
        opacity: used ? 1 : 0.7,
      }}
    >
      <Space wrap size={6} style={{ marginBottom: 4 }}>
        <Checkbox checked={used} disabled={locked || disabled || (used && onlyOne)} onChange={(e) => onToggle(e.target.checked)}>
          <strong>{label}</strong>
        </Checkbox>
        {tag}
      </Space>

      {!editing && (
        <>
          <Typography.Paragraph style={{ margin: "6px 0 0" }}>{option.sceneTh || option.scene || "—"}</Typography.Paragraph>
          {option.sceneTh && (
            <Typography.Text type="secondary" style={{ display: "block", fontSize: 12 }}>
              {option.scene}
            </Typography.Text>
          )}
          {!locked && (
            <Button size="small" type="link" style={{ padding: 0 }} disabled={disabled} onClick={() => setEditing(true)}>
              ✎ แก้ข้อความ
            </Button>
          )}
        </>
      )}

      {editing && (
        <div style={{ marginTop: 6 }}>
          <Input
            value={name}
            maxLength={60}
            placeholder="ชื่อฉาก (ไม่บังคับ)"
            onChange={(e) => setName(e.target.value)}
            style={{ marginBottom: 8 }}
          />
          <PromptPairField
            pair={pair}
            kind="picture"
            title="ฉาก"
            hint="สถานที่เท่านั้น ไม่ใส่คน สัตว์ หรือมุมกล้อง"
            placeholder="เช่น สวนสาธารณะยามเช้า แดดอ่อน ม้านั่งสีเขียวใกล้น้ำพุ"
            minRows={2}
            maxRows={5}
          />
          <Space style={{ marginTop: 8 }}>
            <Button size="small" type="primary" loading={saving || pair.busy} onClick={() => void saveEdit()}>
              บันทึก
            </Button>
            <Button
              size="small"
              onClick={() => {
                setEditing(false);
                setName(option.name ?? "");
              }}
              disabled={saving}
            >
              ยกเลิก
            </Button>
          </Space>
          {imageId !== "" && (
            <Typography.Text type="warning" style={{ display: "block", fontSize: 12, marginTop: 4 }}>
              ถ้าแก้ข้อความแล้ว รูปที่สร้างไว้ยังเป็นของข้อความเก่า กด &quot;สร้างรูปใหม่&quot; ได้
            </Typography.Text>
          )}
        </div>
      )}

      {kf?.status === "pending" && (
        <Typography.Text type="warning" style={{ display: "block", marginTop: 8, fontSize: 12 }}>
          กำลังสร้างรูป…
        </Typography.Text>
      )}
      {kf?.status === "failed" && (
        <Typography.Text type="danger" style={{ display: "block", marginTop: 8, fontSize: 12 }}>
          สร้างรูปไม่สำเร็จ: {kf.error}
        </Typography.Text>
      )}
      {imageId && (
        <div style={{ marginTop: 8 }}>
          {/* Served by the API with the session cookie, so next/image cannot optimize it. */}
          {/* eslint-disable-next-line @next/next/no-img-element */}
          <img
            src={imageSrc(imageId)}
            alt="Scene picture"
            style={{ width: 140, height: 249, objectFit: "cover", display: "block", borderRadius: 8 }}
          />
          <Space size={8} style={{ marginTop: 6 }}>
            <ZoomLink src={imageSrc(imageId)} label="ขยายดู" downloadName="scene" />
          </Space>
        </div>
      )}
      {!locked && !editing && option.scene.trim() !== "" && (
        <div style={{ marginTop: 6 }}>
          <Button size="small" loading={busy} disabled={disabled || kf?.status === "pending"} onClick={onMakePicture}>
            {imageId ? "สร้างรูปใหม่" : "สร้างรูป"} (≈ {formatUsd(ctx.pricePerPicture)})
          </Button>
        </div>
      )}
    </div>
  );
}
