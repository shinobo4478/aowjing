"use client";

import { useEffect, useState } from "react";
import Link from "next/link";
import { App, Button, Space, Tag, Typography } from "antd";
import { generateShots, getStudioPricing, setShotApproved } from "@/lib/api";
import { formatUsd } from "@/lib/format";
import { perSecondUsd, priceCaveat, pricingFor, type StudioPricing } from "@/lib/types";
import { refreshCredits } from "../../../../CreditsBadge";
import FlowStep, { type StepStatus } from "./FlowStep";
import type { WfCtx } from "./useWorkflow";

/**
 * Step: the clips. The end of the workflow, and the one button that spends real money on video:
 * it waits for the owner. Pressing it (after the price) marks every shot that has a prompt and
 * a starting picture as OK and queues one attempt each; the clips are then followed in the
 * video itself.
 */
export default function ClipsStep({ ctx, status }: { ctx: WfCtx; status: StepStatus }) {
  const { message, modal } = App.useApp();
  const { shots, profile, video, state, patch } = ctx;
  const [pricing, setPricing] = useState<StudioPricing | null>(null);
  const [busy, setBusy] = useState(false);
  useEffect(() => {
    getStudioPricing()
      .then(setPricing)
      .catch(() => {
        /* the price just stays unknown */
      });
  }, []);

  const hasPicture = (s: (typeof shots)[number]) => s.imageId !== "" || s.imageUrl !== "";
  const ready = shots.filter((s) => s.prompt.trim() !== "" && hasPicture(s) && s.attempts === 0);
  const notReady = shots.filter((s) => s.attempts === 0 && !(s.prompt.trim() !== "" && hasPicture(s)));
  const made = shots.filter((s) => s.attempts > 0).length;
  const seconds = ready.reduce((n, s) => n + s.seconds, 0);
  const model = pricingFor(pricing, video.videoModel);
  const perSecond = perSecondUsd(model, video.videoAudio);
  const price = perSecond === undefined ? undefined : perSecond * seconds;
  const started = state.clips?.started ?? false;

  function confirm() {
    modal.confirm({
      title: `สร้างคลิป ${ready.length} ช็อต?`,
      content: (
        <>
          <p style={{ margin: "0 0 8px" }}>
            {ready.length} ช็อต รวม {seconds} วินาที
            {price !== undefined ? (
              <>
                {" "}
                ≈ <strong>{formatUsd(price)}</strong> หักจากเครดิต {model?.provider === "google" ? "Google (Gemini)" : "fal.ai"}
              </>
            ) : (
              " ราคายังไม่ทราบ"
            )}
            {priceCaveat(model, video.videoAudio)}
          </p>
          <p style={{ margin: 0, fontSize: 13 }}>
            ทุกช็อตที่มีพรอมต์และรูปเริ่มต้นจะถูกติ๊ก OK และสั่งสร้างครั้งละหนึ่งคลิป สร้างซ้ำภายหลังเสียเงินอีกครั้ง
          </p>
        </>
      ),
      okText: price !== undefined ? `สร้างคลิปทั้งหมด (≈ ${formatUsd(price)})` : "สร้างคลิปทั้งหมด",
      cancelText: "ยกเลิก",
      onOk: () => start(),
    });
  }

  async function start() {
    setBusy(true);
    try {
      for (const s of ready) {
        if (!s.approved) await setShotApproved(video.id, s.id, true);
      }
      const r = await generateShots(
        video.id,
        ready.map((s) => s.id),
      );
      refreshCredits();
      patch((st) => ({ ...st, clips: { started: true } }));
      await ctx.reloadVideo();
      message.success(
        `สั่งสร้าง ${r.queued.length} คลิปแล้ว${r.skipped.length > 0 ? ` (ข้าม ${r.skipped.length}: ${r.skipped[0].reason})` : ""}`,
        8,
      );
    } catch (err) {
      message.error(err instanceof Error ? err.message : "Could not start the clips.");
    } finally {
      setBusy(false);
    }
  }

  return (
    <FlowStep
      n={state.format === "review" || state.format === "singletake" ? 4 : 5}
      title="สร้างคลิปทั้งหมด · Generate all shots"
      subtitle="ปลายทางของ workflow: รอให้คุณกดปุ่มเอง เพราะขั้นนี้เสียเงินมากที่สุด"
      status={status}
    >
      <Space wrap>
        <Button type="primary" size="large" loading={busy} disabled={status === "todo" || ready.length === 0} onClick={confirm}>
          สร้างคลิปทั้งหมด {ready.length} ช็อต{price !== undefined ? ` (≈ ${formatUsd(price)})` : ""}
        </Button>
        <Link href={`/profiles/${profile.id}?tab=videos&video=${video.id}`}>
          <Button>เปิดวิดีโอ (ดู แก้ ตรวจรายช็อต)</Button>
        </Link>
      </Space>
      <Typography.Paragraph type="secondary" style={{ margin: "12px 0 0", fontSize: 13 }}>
        {made > 0 ? `สร้างไปแล้ว ${made} ช็อต · ` : ""}
        {ready.length} ช็อตพร้อมสร้าง
        {notReady.length > 0 ? ` · ${notReady.length} ช็อตยังไม่พร้อม (ไม่มีพรอมต์หรือรูปเริ่มต้น)` : ""}
      </Typography.Paragraph>
      {started && (
        <Tag color="green" style={{ marginTop: 4 }}>
          สั่งสร้างคลิปแล้ว ติดตามความคืบหน้าในหน้าวิดีโอ
        </Tag>
      )}
    </FlowStep>
  );
}
