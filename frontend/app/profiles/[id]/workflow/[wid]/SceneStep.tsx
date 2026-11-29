"use client";

import { useEffect, useRef, useState } from "react";
import { App, Button, Space, Tag, Typography } from "antd";
import { ZoomLink } from "@/components/ZoomableImage";
import { createKeyframe, imageSrc, proposeWorkflowScenes, setVideoScene } from "@/lib/api";
import { formatUsd } from "@/lib/format";
import type { WorkflowSceneOption } from "@/lib/types";
import { refreshCredits } from "../../../../CreditsBadge";
import FlowStep, { type StepStatus } from "./FlowStep";
import { useKeyframeContext, type WfCtx } from "./useWorkflow";

const sceneContext = (workflowId: string, i: number) => `wf:${workflowId}:scene:${i}`;

/**
 * Step: the scene. The draft's own scene is the first option; the AI can propose two more
 * places that fit the story. A picture of each place is made (asked first, with the price)
 * and the owner chooses one: its text becomes the video's scene, and its picture is kept as the
 * reference of the same place for the pictures of every shot.
 */
export default function SceneStep({ ctx, status }: { ctx: WfCtx; status: StepStatus }) {
  const { message, modal } = App.useApp();
  const { state, patch, video, workflow } = ctx;
  const [busy, setBusy] = useState(false);
  const [tick, setTick] = useState(0);

  // The draft's scene is always there as the first option.
  const draftOption: WorkflowSceneOption = { scene: video.scene, sceneTh: video.sceneTh, source: "draft" };
  const scene = state.scene ?? { options: [], chosen: -1, imageId: "", done: false, skipped: false };
  const options: WorkflowSceneOption[] = scene.options.length > 0 ? scene.options : video.scene ? [draftOption] : [];

  function setScene(change: Partial<NonNullable<typeof state.scene>>) {
    patch((s) => ({
      ...s,
      scene: { options, chosen: -1, imageId: "", done: false, skipped: false, ...(s.scene ?? {}), ...change },
    }));
  }

  function confirmPropose() {
    modal.confirm({
      title: "ให้ AI เสนอฉากเพิ่ม 2 แบบ?",
      content:
        "AI เสนอสถานที่อีก 2 แบบที่เข้ากับเรื่อง (ต่างจากฉากของร่างชัดเจน เช่นคนละสถานที่หรือคนละช่วงเวลา) ค่าใช้จ่ายเป็นค่า token ประมาณไม่กี่เซ็นต์ที่สุด ยังไม่สร้างรูป",
      okText: "เสนอเลย (ไม่กี่เซ็นต์ที่สุด)",
      cancelText: "ยกเลิก",
      onOk: () => propose(),
    });
  }

  async function propose() {
    setBusy(true);
    try {
      const r = await proposeWorkflowScenes(workflow.id);
      refreshCredits();
      const base = options.filter((o) => o.source === "draft");
      const next = [...base, ...r.scenes.map((s): WorkflowSceneOption => ({ ...s, source: "ai" }))];
      setScene({ options: next, chosen: -1, imageId: "" });
      message.success(`AI เสนอ ${r.scenes.length} ฉาก (≈ ${formatUsd(r.costUsd)})`);
    } catch (err) {
      message.error(err instanceof Error ? err.message : "The scenes could not be proposed.");
    } finally {
      setBusy(false);
    }
  }

  function confirmMakePictures() {
    const total = ctx.pricePerPicture * options.length;
    modal.confirm({
      title: `สร้างรูปของ ${options.length} ฉาก?`,
      content: (
        <p style={{ margin: 0 }}>
          {options.length} ฉาก × 1 รูป × {formatUsd(ctx.pricePerPicture)} ≈ <strong>{formatUsd(total)}</strong> หักจากเครดิต fal.ai
          (รูปสถานที่เปล่าๆ ไม่มีคน)
        </p>
      ),
      okText: `สร้างรูป (≈ ${formatUsd(total)})`,
      cancelText: "ยกเลิก",
      onOk: () => makePictures(),
    });
  }

  async function makePictures() {
    setBusy(true);
    try {
      // Keep the options as they are (the draft's scene is one of them) in the state first.
      setScene({ options, chosen: -1, imageId: "" });
      for (let i = 0; i < options.length; i++) {
        await createKeyframe({
          profileId: ctx.profile.id,
          prompt: options[i].scene,
          model: ctx.model,
          count: 1,
          castIds: [],
          context: sceneContext(workflow.id, i),
          aspect: ctx.video.aspect,
        });
      }
      setTick((t) => t + 1);
    } catch (err) {
      message.error(err instanceof Error ? err.message : "Could not make the pictures.");
    } finally {
      setBusy(false);
    }
  }

  async function useScene(i: number, imageId: string) {
    setBusy(true);
    try {
      const o = options[i];
      await setVideoScene(video.id, o.scene, o.sceneTh);
      setScene({ options, chosen: i, imageId, done: true, skipped: false });
      await ctx.reloadVideo();
      message.success("ใช้ฉากนี้แล้ว (บันทึกเป็นฉากของวิดีโอ)");
    } catch (err) {
      message.error(err instanceof Error ? err.message : "Could not set the scene.");
    } finally {
      setBusy(false);
    }
  }

  function skip() {
    patch((s) => ({ ...s, scene: { options, chosen: -1, imageId: "", done: false, skipped: true } }));
  }

  return (
    <FlowStep
      n={3}
      title="ฉาก · Scene"
      subtitle="เลือกสถานที่ของเรื่อง รูปของฉากที่เลือกจะเป็นต้นแบบให้ทุกช็อตอยู่ในที่เดียวกัน"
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
          <div style={{ display: "grid", gap: 12, gridTemplateColumns: "repeat(auto-fill, minmax(260px, 1fr))" }}>
            {options.map((o, i) => (
              <SceneCard
                key={i}
                ctx={ctx}
                index={i}
                option={o}
                chosen={scene.chosen === i}
                locked={scene.done}
                tick={tick}
                busy={busy}
                onUse={(imageId) => void useScene(i, imageId)}
              />
            ))}
          </div>

          {!scene.done && (
            <Space wrap style={{ marginTop: 16 }}>
              <Button onClick={confirmPropose} loading={busy} disabled={status === "todo" || options.some((o) => o.source === "ai")}>
                ให้ AI เสนอฉากเพิ่ม 2 แบบ
              </Button>
              <Button
                type="primary"
                onClick={confirmMakePictures}
                loading={busy}
                disabled={status === "todo" || options.length === 0}
              >
                สร้างรูปของ {options.length} ฉาก (≈ {formatUsd(ctx.pricePerPicture * options.length)})
              </Button>
              <Button type="text" onClick={skip} disabled={status === "todo"}>
                ข้าม
              </Button>
            </Space>
          )}
          {scene.done && (
            <Space style={{ marginTop: 12 }}>
              <Typography.Text type="secondary">ใช้ฉากที่ {scene.chosen + 1} แล้ว</Typography.Text>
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
  chosen,
  locked,
  tick,
  busy,
  onUse,
}: {
  ctx: WfCtx;
  index: number;
  option: WorkflowSceneOption;
  chosen: boolean;
  locked: boolean;
  tick: number;
  busy: boolean;
  onUse: (imageId: string) => void;
}) {
  const { kf, refresh } = useKeyframeContext(ctx.profile.id, sceneContext(ctx.workflow.id, index));
  const firstTick = useRef(tick);
  useEffect(() => {
    if (tick !== firstTick.current) void refresh();
  }, [tick, refresh]);
  const imageId = kf?.status === "succeeded" ? (kf.imageIds[0] ?? "") : "";

  return (
    <div
      style={{
        border: chosen ? "2px solid var(--acmp-tungsten)" : "1px solid var(--acmp-rule)",
        borderRadius: 12,
        padding: 12,
        background: "var(--acmp-inset)",
      }}
    >
      <Tag color={option.source === "draft" ? "default" : "gold"}>{option.source === "draft" ? "ฉากของร่าง" : "AI เสนอ"}</Tag>
      <Typography.Paragraph style={{ margin: "6px 0 0" }}>{option.sceneTh || option.scene}</Typography.Paragraph>
      {option.sceneTh && (
        <Typography.Text type="secondary" style={{ display: "block", fontSize: 12 }}>
          {option.scene}
        </Typography.Text>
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
            <ZoomLink src={imageSrc(imageId)} label="ขยายดู" />
            {!locked && (
              <Button size="small" type="primary" loading={busy} onClick={() => onUse(imageId)}>
                ใช้ฉากนี้
              </Button>
            )}
            {chosen && <Tag color="green">ใช้อยู่</Tag>}
          </Space>
        </div>
      )}
    </div>
  );
}
