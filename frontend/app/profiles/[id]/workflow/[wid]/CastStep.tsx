"use client";

import { useEffect, useRef, useState } from "react";
import { App, Button, Checkbox, Space, Tag, Typography } from "antd";
import { ZoomLink } from "@/components/ZoomableImage";
import {
  attachCastImage,
  createCastMember,
  createKeyframe,
  deleteKeyframe,
  getLatestKeyframe,
  imageSrc,
  proposeWorkflowCast,
} from "@/lib/api";
import { formatUsd } from "@/lib/format";
import { CAST_ROLES, type WorkflowCastProposal } from "@/lib/types";
import { refreshCredits } from "../../../../CreditsBadge";
import FlowStep, { type StepStatus } from "./FlowStep";
import { useKeyframeContext, type WfCtx } from "./useWorkflow";

/** Candidates made for each member (the owner picks one). */
const CANDIDATES = 2;

const castContext = (workflowId: string, i: number) => `wf:${workflowId}:cast:${i}`;

/**
 * Step: the cast. The AI proposes the subjects the story needs (a lead, a co-star, a prop, a
 * place); the owner makes a picture of each (asked first, with the price), chooses one
 * candidate per member, and the chosen ones are added to the profile's cast, where every
 * later picture of the profile finds them. Or skips, and the profile's own cast is used.
 */
export default function CastStep({ ctx, status }: { ctx: WfCtx; status: StepStatus }) {
  const { message, modal } = App.useApp();
  const { state, patch, profile, workflow } = ctx;
  const cast = state.cast ?? { proposals: [], done: false, skipped: false, castIds: [] };
  const [busy, setBusy] = useState(false);
  const [tick, setTick] = useState(0); // asks every member card to look for its new request

  const included = cast.proposals.map((p, i) => ({ p, i })).filter((x) => x.p.include);
  const allChosen = included.length > 0 && included.every((x) => x.p.chosenImageId !== "");

  function setProposals(change: (list: WorkflowCastProposal[]) => WorkflowCastProposal[]) {
    patch((s) => ({ ...s, cast: { ...(s.cast ?? cast), proposals: change((s.cast ?? cast).proposals) } }));
  }

  function confirmPropose() {
    modal.confirm({
      title: "ให้ AI เสนอตัวละครที่เรื่องนี้ต้องใช้?",
      content:
        "AI อ่านไอเดียและทุกช็อตของร่าง แล้วเสนอ 1–4 รายการ (พระเอก ตัวประกอบ ของประกอบ สถานที่) ค่าใช้จ่ายเป็นค่า token ของ AI เขียนข้อความ ประมาณไม่กี่เซ็นต์ที่สุด ยังไม่สร้างรูป",
      okText: "เสนอเลย (ไม่กี่เซ็นต์ที่สุด)",
      cancelText: "ยกเลิก",
      onOk: () => propose(),
    });
  }

  async function propose() {
    setBusy(true);
    try {
      const r = await proposeWorkflowCast(workflow.id);
      refreshCredits();
      patch((s) => ({
        ...s,
        cast: {
          proposals: r.members.map((m) => ({ ...m, include: true, chosenImageId: "" })),
          done: false,
          skipped: false,
          castIds: [],
        },
      }));
      message.success(`AI เสนอ ${r.members.length} รายการ (≈ ${formatUsd(r.costUsd)})`);
    } catch (err) {
      message.error(err instanceof Error ? err.message : "The cast could not be proposed.");
    } finally {
      setBusy(false);
    }
  }

  function confirmMakePictures() {
    const total = ctx.pricePerPicture * CANDIDATES * included.length;
    modal.confirm({
      title: `สร้างรูปให้ ${included.length} รายการ?`,
      content: (
        <>
          <p style={{ margin: "0 0 8px" }}>
            {included.length} รายการ × {CANDIDATES} รูปให้เลือก × {formatUsd(ctx.pricePerPicture)} ≈ <strong>{formatUsd(total)}</strong>{" "}
            หักจากเครดิต fal.ai
          </p>
          <p style={{ margin: 0, fontSize: 13 }}>
            ถ้ามีรูปที่สร้างไว้แล้ว จะถูกแทนที่ด้วยชุดใหม่
          </p>
        </>
      ),
      okText: `สร้างรูป (≈ ${formatUsd(total)})`,
      cancelText: "ยกเลิก",
      onOk: () => makePictures(),
    });
  }

  async function makePictures() {
    setBusy(true);
    try {
      for (const { p, i } of included) {
        await createKeyframe({
          profileId: profile.id,
          prompt: p.pictureEn,
          model: ctx.model,
          count: CANDIDATES,
          castIds: [],
          context: castContext(workflow.id, i),
        });
      }
      // A new set replaces the old one: the earlier choice no longer exists.
      setProposals((list) => list.map((p) => (p.include ? { ...p, chosenImageId: "" } : p)));
      setTick((t) => t + 1);
    } catch (err) {
      message.error(err instanceof Error ? err.message : "Could not make the pictures.");
    } finally {
      setBusy(false);
    }
  }

  async function addToCast() {
    setBusy(true);
    const castIds: string[] = [];
    try {
      for (const { p } of included) {
        const m = await createCastMember(profile.id, { role: p.role, name: p.name, note: p.note });
        castIds.push(m.id);
        await attachCastImage(profile.id, m.id, p.chosenImageId);
      }
      // The members now hold their pictures; the unchosen candidates are not needed any more.
      for (const { i } of included) {
        try {
          const k = await getLatestKeyframe(profile.id, castContext(workflow.id, i));
          if (k) await deleteKeyframe(k.id);
        } catch {
          /* a stray candidate is harmless */
        }
      }
      patch((s) => ({ ...s, cast: { ...(s.cast ?? cast), done: true, skipped: false, castIds } }));
      message.success(`เพิ่ม ${castIds.length} รายการเข้า Cast ของ Profile แล้ว`);
    } catch (err) {
      // Whatever was added stays; say what went wrong and let the owner try again.
      message.error(err instanceof Error ? err.message : "Could not add to the cast.");
    } finally {
      setBusy(false);
    }
  }

  function skip() {
    patch((s) => ({ ...s, cast: { proposals: [], done: false, skipped: true, castIds: [] } }));
  }

  return (
    <FlowStep
      n={2}
      title="ตัวละคร · Caster"
      subtitle="AI เสนอตัวละครและของที่เรื่องต้องใช้ สร้างรูปให้เลือก แล้วเพิ่มเข้า Cast ของ Profile"
      status={status}
    >
      {cast.skipped && (
        <Space>
          <Tag>ข้ามขั้นตอนนี้</Tag>
          <Typography.Text type="secondary">ใช้ Cast ที่ Profile มีอยู่แล้ว</Typography.Text>
          <Button size="small" type="link" onClick={() => patch((s) => ({ ...s, cast: undefined }))}>
            กลับมาทำขั้นตอนนี้
          </Button>
        </Space>
      )}

      {!cast.skipped && cast.proposals.length === 0 && (
        <Space wrap>
          <Button type="primary" loading={busy} onClick={confirmPropose} disabled={status === "todo"}>
            ให้ AI เสนอตัวละคร
          </Button>
          <Button onClick={skip} disabled={status === "todo"}>
            ข้าม (ใช้ Cast ที่มีอยู่)
          </Button>
        </Space>
      )}

      {cast.proposals.length > 0 && (
        <>
          <div style={{ display: "grid", gap: 12, gridTemplateColumns: "repeat(auto-fill, minmax(280px, 1fr))" }}>
            {cast.proposals.map((p, i) => (
              <MemberCard
                key={i}
                ctx={ctx}
                index={i}
                proposal={p}
                locked={cast.done}
                tick={tick}
                onChange={(patchP) => setProposals((list) => list.map((x, j) => (j === i ? { ...x, ...patchP } : x)))}
              />
            ))}
          </div>

          {!cast.done && (
            <Space wrap style={{ marginTop: 16 }}>
              <Button type="primary" loading={busy} disabled={included.length === 0} onClick={confirmMakePictures}>
                สร้างรูปให้ {included.length} รายการ (≈ {formatUsd(ctx.pricePerPicture * CANDIDATES * included.length)})
              </Button>
              <Button disabled={!allChosen || busy} onClick={() => void addToCast()}>
                เพิ่ม {included.length} รายการเข้า Cast
              </Button>
              <Button type="text" onClick={skip}>
                ข้าม
              </Button>
              {!allChosen && included.length > 0 && (
                <Typography.Text type="secondary" style={{ fontSize: 12 }}>
                  เลือกรูปให้ครบทุกรายการที่ติ๊กไว้ก่อนเพิ่มเข้า Cast
                </Typography.Text>
              )}
            </Space>
          )}
          {cast.done && (
            <Typography.Paragraph type="secondary" style={{ margin: "12px 0 0" }}>
              เพิ่มเข้า Cast แล้ว ดูหรือแก้ได้ที่แท็บ Cast ของ Profile
            </Typography.Paragraph>
          )}
        </>
      )}
    </FlowStep>
  );
}

function MemberCard({
  ctx,
  index,
  proposal,
  locked,
  tick,
  onChange,
}: {
  ctx: WfCtx;
  index: number;
  proposal: WorkflowCastProposal;
  locked: boolean;
  tick: number;
  onChange: (change: Partial<WorkflowCastProposal>) => void;
}) {
  const { kf, refresh } = useKeyframeContext(ctx.profile.id, castContext(ctx.workflow.id, index));
  // A new request was made for this card (the step bumps `tick`): ask for it.
  const firstTick = useRef(tick);
  useEffect(() => {
    if (tick !== firstTick.current) void refresh();
  }, [tick, refresh]);
  const role = CAST_ROLES.find((r) => r.value === proposal.role);

  return (
    <div style={{ border: "1px solid var(--acmp-rule)", borderRadius: 12, padding: 12, background: "var(--acmp-inset)" }}>
      <div style={{ display: "flex", gap: 8, alignItems: "center", flexWrap: "wrap" }}>
        <Checkbox
          checked={proposal.include}
          disabled={locked}
          onChange={(e) => onChange({ include: e.target.checked })}
        />
        <Typography.Text strong>{proposal.name}</Typography.Text>
        <Tag>{role?.label.split(" · ")[0] ?? proposal.role}</Tag>
      </div>
      <Typography.Text type="secondary" style={{ display: "block", fontSize: 12, marginTop: 4 }}>
        {proposal.pictureTh}
      </Typography.Text>
      <Typography.Text type="secondary" style={{ display: "block", fontSize: 12, marginTop: 2 }}>
        note: {proposal.note || "—"}
      </Typography.Text>

      {proposal.include && kf?.status === "pending" && (
        <Typography.Text type="warning" style={{ display: "block", marginTop: 8, fontSize: 12 }}>
          กำลังสร้างรูป…
        </Typography.Text>
      )}
      {proposal.include && kf?.status === "failed" && (
        <Typography.Text type="danger" style={{ display: "block", marginTop: 8, fontSize: 12 }}>
          สร้างรูปไม่สำเร็จ: {kf.error}
        </Typography.Text>
      )}
      {proposal.include && kf?.status === "succeeded" && (
        <div style={{ display: "flex", gap: 8, marginTop: 8, flexWrap: "wrap" }}>
          {kf.imageIds.map((id) => {
            const chosen = proposal.chosenImageId === id;
            return (
              <div key={id} style={{ textAlign: "center" }}>
                <button
                  type="button"
                  disabled={locked}
                  aria-pressed={chosen}
                  aria-label={chosen ? "Chosen picture" : "Choose this picture"}
                  onClick={() => onChange({ chosenImageId: id })}
                  style={{
                    padding: 0,
                    background: "none",
                    cursor: locked ? "default" : "pointer",
                    borderRadius: 12,
                    border: chosen ? "3px solid var(--acmp-tungsten)" : "3px solid transparent",
                  }}
                >
                  {/* Served by the API with the session cookie, so next/image cannot optimize it. */}
                  {/* eslint-disable-next-line @next/next/no-img-element */}
                  <img
                    src={imageSrc(id)}
                    alt={`${proposal.name} candidate`}
                    style={{ width: 110, height: 196, objectFit: "cover", display: "block", borderRadius: 8 }}
                  />
                </button>
                <ZoomLink src={imageSrc(id)} label="ขยายดู" />
              </div>
            );
          })}
        </div>
      )}
    </div>
  );
}
