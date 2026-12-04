"use client";

import { useEffect, useRef, useState } from "react";
import { App, Button, Checkbox, Input, Modal, Space, Tag, Typography, Upload } from "antd";
import { ZoomLink } from "@/components/ZoomableImage";
import {
  attachCastImage,
  createVideoCastMember,
  createKeyframe,
  deleteKeyframe,
  deleteVideoCastMember,
  fitCast,
  getVideo,
  getLatestKeyframe,
  imageSrc,
  importVideoCast,
  listCast,
  listVideoCast,
  proposeWorkflowCast,
  translatePrompt,
  uploadImage,
} from "@/lib/api";
import { shrinkPhoto } from "@/lib/photo";
import { formatUsd } from "@/lib/format";
import { hasThaiLetters } from "@/lib/promptPair";
import { CAST_ROLES, videoStyleLabel, type WorkflowCastProposal } from "@/lib/types";
import { refreshCredits } from "../../../../CreditsBadge";
import FlowStep, { type StepStatus } from "./FlowStep";
import { useKeyframeContext, type WfCtx } from "./useWorkflow";

/** Candidates made for each member (the owner picks one). */
const CANDIDATES = 2;

const ROLE_TH: Record<string, string> = { hero: "ตัวเอก", costar: "ตัวประกอบ", prop: "ของ", place: "สถานที่", style: "ภาพสไตล์" };

/** Re-read the video's cast after this workflow added members. */
const cast0Count = (s: { cast?: { castIds: string[] } }) => s.cast?.castIds.length ?? 0;

const castContext = (workflowId: string, i: number) => `wf:${workflowId}:cast:${i}`;

/** A call name the cast routes accept: English, no quotation marks or backslash (the server checks again). */
const callNameOk = (s: string) => !/[\u0E00-\u0E7F"\\]/.test(s);

/**
 * Step: the cast. The AI proposes the subjects the story needs (a lead, a co-star, a prop, a
 * place); the owner makes a picture of each (asked first, with the price), chooses one
 * candidate per member, and the chosen ones are added to THIS VIDEO's cast (the profile keeps only its
 * library, which can be imported here), where every later picture of the film finds them. Or skips.
 */
export default function CastStep({ ctx, status }: { ctx: WfCtx; status: StepStatus }) {
  const { message, modal } = App.useApp();
  const { state, patch, profile, workflow } = ctx;
  const addedCount = cast0Count(state);
  // Who this film already has: the AI does not propose them again, and its lead goes into every shot picture.
  const [own, setOwn] = useState<{ id: string; name: string; role: string; imageId?: string }[]>([]);
  // The profile's library (offered for import) and a counter that re-reads the film's cast after an import.
  const [library, setLibrary] = useState<{ id: string; name: string; role: string; imageId?: string }[]>([]);
  const [castVersion, setCastVersion] = useState(0);
  const [pickOpen, setPickOpen] = useState(false);
  const [picked, setPicked] = useState<string[]>([]);
  const [importing, setImporting] = useState(false);
  async function importPicked() {
    setImporting(true);
    try {
      for (const id of picked) await importVideoCast(ctx.video.id, id);
      setPicked([]);
      setPickOpen(false);
      setCastVersion((v) => v + 1);
    } catch (err) {
      message.error(err instanceof Error ? err.message : "Could not import.");
      setCastVersion((v) => v + 1);
    } finally {
      setImporting(false);
    }
  }
  useEffect(() => {
    let cancelled = false;
    listVideoCast(ctx.video.id)
      .then((r) => {
        if (!cancelled) setOwn(r.cast.map((m) => ({ id: m.id, name: m.name, role: m.role, imageId: m.imageIds[0] })));
      })
      .catch(() => {
        /* the line is only a hint */
      });
    listCast(profile.id)
      .then((r) => {
        if (!cancelled) setLibrary(r.cast.filter((m) => m.role !== "style").map((m) => ({ id: m.id, name: m.name, role: m.role, imageId: m.imageIds[0] })));
      })
      .catch(() => {
        /* nothing to import */
      });
    return () => {
      cancelled = true;
    };
  }, [profile.id, ctx.video.id, addedCount, castVersion]);
  const cast = state.cast ?? { proposals: [], done: false, skipped: false, castIds: [] };
  const review = state.format === "review";
  const [busy, setBusy] = useState(false);
  const [tick, setTick] = useState(0); // asks every member card to look for its new request

  const included = cast.proposals.map((p, i) => ({ p, i })).filter((x) => x.p.include);
  const allChosen = included.length > 0 && included.every((x) => x.p.chosenImageId !== "");
  // A member whose picture is the owner's own photo (realistic) needs no new pictures.
  const toMake = included.filter((x) => !(x.p.fromPhoto && x.p.chosenImageId !== ""));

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
      const r = await proposeWorkflowCast(workflow.id, review);
      refreshCredits();
      patch((s) => ({
        ...s,
        cast: {
          proposals: r.members.map((m) => ({ ...m, callName: m.callName ?? "", include: true, chosenImageId: "" })),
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
    const total = ctx.pricePerPicture * CANDIDATES * toMake.length;
    modal.confirm({
      title: `สร้างรูปให้ ${toMake.length} รายการ?`,
      content: (
        <>
          <p style={{ margin: "0 0 8px" }}>
            {toMake.length} รายการ × {CANDIDATES} รูปให้เลือก × {formatUsd(ctx.pricePerPicture)} ≈ <strong>{formatUsd(total)}</strong>{" "}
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
      for (const { p, i } of toMake) {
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
      const made = new Set(toMake.map((x) => x.i));
      setProposals((list) => list.map((p, j) => (made.has(j) ? { ...p, chosenImageId: "", fromPhoto: false } : p)));
      setTick((t) => t + 1);
    } catch (err) {
      message.error(err instanceof Error ? err.message : "Could not make the pictures.");
    } finally {
      setBusy(false);
    }
  }

  /** New pictures for ONE member (after its prompt was edited): asks first with the price, replaces only its candidates. */
  function confirmRegenerate(i: number) {
    const p = cast.proposals[i];
    const total = ctx.pricePerPicture * CANDIDATES;
    modal.confirm({
      title: `สร้างรูปใหม่ของ "${p.name}"?`,
      content: (
        <>
          <p style={{ margin: "0 0 8px" }}>
            {CANDIDATES} รูปให้เลือก × {formatUsd(ctx.pricePerPicture)} ≈ <strong>{formatUsd(total)}</strong> หักจากเครดิต fal.ai
          </p>
          <p style={{ margin: 0, fontSize: 13 }}>ใช้พรอมต์ที่แก้ไว้ รูปเดิมของรายการนี้ถูกแทนที่ รายการอื่นไม่เปลี่ยน</p>
        </>
      ),
      okText: `สร้างรูป (≈ ${formatUsd(total)})`,
      cancelText: "ยกเลิก",
      onOk: async () => {
        setBusy(true);
        try {
          await createKeyframe({
            profileId: profile.id,
            prompt: p.pictureEn,
            model: ctx.model,
            count: CANDIDATES,
            castIds: [],
            context: castContext(workflow.id, i),
          });
          setProposals((list) => list.map((x, j) => (j === i ? { ...x, chosenImageId: "", fromPhoto: false } : x)));
          setTick((t) => t + 1);
        } catch (err) {
          message.error(err instanceof Error ? err.message : "Could not make the pictures.");
        } finally {
          setBusy(false);
        }
      },
    });
  }

  async function addToCast() {
    setBusy(true);
    const castIds: string[] = [];
    try {
      for (const { p } of included) {
        const m = await createVideoCastMember(ctx.video.id, {
          role: p.role,
          name: p.name,
          note: p.note,
          callName: p.callName?.trim() || undefined,
        });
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
      message.success(`เพิ่ม ${castIds.length} รายการเข้า Cast ของเรื่องนี้แล้ว`);
      await fitIfStale();
    } catch (err) {
      // Whatever was added stays; say what went wrong and let the owner try again.
      message.error(err instanceof Error ? err.message : "Could not add to the cast.");
    } finally {
      setBusy(false);
    }
  }

  function skip() {
    patch((s) => ({ ...s, cast: { proposals: [], done: false, skipped: true, castIds: [] } }));
    void fitIfStale();
  }

  /**
   * When the film's cast is not the one its shots were written for (members added here), the AI fits the shots to it:
   * call names, the picture/motion prompts of shots that need a member, and who is in each shot. A few cents; the
   * buttons that lead here say so. Nothing happens when the shots already fit.
   */
  const [fitting, setFitting] = useState(false);
  async function fitIfStale() {
    try {
      const v = await getVideo(ctx.video.id);
      if (!v.castStale) return;
      setFitting(true);
      const r = await fitCast(ctx.video.id);
      await ctx.reloadVideo();
      setCastVersion((n) => n + 1);
      refreshCredits();
      const parts: string[] = [];
      if (r.changedShots.length > 0) parts.push(`แก้พรอมต์ช็อต ${r.changedShots.join(", ")}`);
      if (r.callNames.length > 0) parts.push(`ตั้งคำเรียก ${r.callNames.map((c) => `${c.name} = "${c.call}"`).join(", ")}`);
      parts.push("จัดตัวละครเข้าทุกช็อตแล้ว");
      message.success(`ปรับบทตามนักแสดง: ${parts.join(" · ")}${r.costUsd != null ? ` (ราคา ${formatUsd(r.costUsd)})` : ""}`, 8);
    } catch (err) {
      message.error(`ปรับบทตามนักแสดงไม่สำเร็จ: ${err instanceof Error ? err.message : ""} (ลองใหม่ได้ที่หน้าวิดีโอ)`);
    } finally {
      setFitting(false);
    }
  }

  return (
    <FlowStep
      n={2}
      title={review ? "คนรีวิว · Reviewer" : "ตัวละคร · Caster"}
      subtitle={
        review
          ? "AI เสนอคนรีวิวหนึ่งคน สร้างรูปให้เลือก แล้วเพิ่มเข้า Cast ของเรื่องนี้ (หรือดึงจากคลังของช่อง หรือกด “ไม่ต้องสร้างเพิ่ม” ถ้าใช้คนที่มีอยู่แล้ว) สินค้าไม่ต้องสร้าง ใช้รูปจริงของสินค้าที่เลือกไว้"
          : "AI เสนอตัวละครและของที่เรื่องต้องใช้ สร้างรูปให้เลือก แล้วเพิ่มเข้า Cast ของเรื่องนี้ (ดึงจากคลังของช่องได้)"
      }
      status={status}
    >
      {own.length > 0 && (
        <div style={{ marginBottom: 12 }}>
          <Typography.Text type="secondary" style={{ display: "block", fontSize: 12, marginBottom: 6 }}>
            Cast ของเรื่องนี้ตอนนี้ (ไม่ต้องเสนอซ้ำ) — ตัวเอกของเรื่องถูกใส่ในรูปทุกช็อตเสมอ กด ✕ เพื่อเอาออก (คลังของช่องไม่ถูกลบ):
          </Typography.Text>
          <Space size={[4, 6]} wrap>
            {own.map((m) => (
              <Tag
                key={m.id}
                closable
                onClose={(e) => {
                  e.preventDefault();
                  modal.confirm({
                    title: `เอา "${m.name}" ออกจาก Cast ของเรื่องนี้?`,
                    content: "คลังตัวละครของช่องไม่ถูกลบ รูปที่สร้างไปแล้วไม่เปลี่ยน",
                    okText: "เอาออก",
                    cancelText: "ยกเลิก",
                    onOk: async () => {
                      try {
                        await deleteVideoCastMember(ctx.video.id, m.id);
                        setCastVersion((v) => v + 1);
                      } catch (err) {
                        message.error(err instanceof Error ? err.message : "Could not remove.");
                      }
                    },
                  });
                }}
              >
                <span style={{ display: "inline-flex", alignItems: "center", gap: 6, verticalAlign: "middle" }}>
                  <Thumb id={m.imageId} size={28} />
                  {m.name} ({ROLE_TH[m.role] ?? m.role})
                </span>
              </Tag>
            ))}
          </Space>
        </div>
      )}

      {library.length > 0 && (
        <div style={{ marginBottom: 20 }}>
          <Button disabled={status === "todo"} onClick={() => setPickOpen(true)}>
            ＋ ดึงจากคลังของช่อง
          </Button>
          <Modal
            open={pickOpen}
            title="ดึงตัวละครจากคลังของช่องเข้าเรื่องนี้"
            okText={picked.length > 0 ? `ดึง ${picked.length} รายการ` : "ดึง"}
            cancelText="ยกเลิก"
            okButtonProps={{ disabled: picked.length === 0, loading: importing }}
            onCancel={() => setPickOpen(false)}
            onOk={() => void importPicked()}
            width={640}
          >
            <div style={{ display: "grid", gap: 12, gridTemplateColumns: "repeat(auto-fill, minmax(140px, 1fr))" }}>
              {library.map((m) => {
                const already = own.some((o) => o.name === m.name && o.role === m.role);
                const on = picked.includes(m.id);
                return (
                  <button
                    key={m.id}
                    type="button"
                    disabled={already}
                    aria-pressed={on}
                    onClick={() => setPicked((p) => (on ? p.filter((x) => x !== m.id) : [...p, m.id]))}
                    style={{
                      padding: 8,
                      textAlign: "center",
                      cursor: already ? "not-allowed" : "pointer",
                      opacity: already ? 0.45 : 1,
                      background: "var(--acmp-inset)",
                      color: "inherit",
                      borderRadius: 12,
                      border: on ? "2px solid var(--acmp-tungsten)" : "2px solid var(--acmp-rule)",
                    }}
                  >
                    <div style={{ display: "flex", justifyContent: "center" }}>
                      <Thumb id={m.imageId} size={96} />
                    </div>
                    <div style={{ marginTop: 6, fontWeight: 600 }}>{m.name}</div>
                    <div style={{ fontSize: 12, opacity: 0.7 }}>{already ? "อยู่ใน Cast แล้ว" : (ROLE_TH[m.role] ?? m.role)}</div>
                  </button>
                );
              })}
            </div>
          </Modal>
        </div>
      )}

      {fitting && (
        <Typography.Paragraph type="secondary" style={{ margin: "0 0 12px" }}>
          ✨ กำลังปรับบทให้ตรงกับนักแสดง…
        </Typography.Paragraph>
      )}
      {!cast.done && !cast.skipped && (
        <Typography.Paragraph type="secondary" style={{ margin: "0 0 12px", fontSize: 12 }}>
          ถ้า Cast ของเรื่องเปลี่ยนจากตอนเขียนบท (เพิ่มหรือดึงตัวละครเข้ามา) เมื่อกดเพิ่มเข้า Cast หรือ “ไม่ต้องสร้างเพิ่ม” AI จะปรับบทให้ตรงกับนักแสดงให้เอง
          (ตั้งคำเรียก แก้พรอมต์ช็อตที่ต้องมีตัวนั้น จัดว่าใครอยู่ช็อตไหน) ค่า token ไม่กี่เซ็นต์ที่สุด
        </Typography.Paragraph>
      )}
      {cast.skipped && (
        <Space>
          <Tag>ใช้ Cast ที่มีอยู่</Tag>
          <Typography.Text type="secondary">ไม่สร้างตัวละครใหม่ ใช้ตัวที่ดึงมาหรือเพิ่มเองแล้ว</Typography.Text>
          <Button size="small" type="link" onClick={() => patch((s) => ({ ...s, cast: undefined }))}>
            กลับไปให้ AI เสนอ
          </Button>
        </Space>
      )}

      {!cast.skipped && cast.proposals.length === 0 && (
        <Space wrap>
          <Button
            type="primary"
            loading={busy}
            onClick={confirmPropose}
            disabled={status === "todo"}
            style={status === "todo" ? undefined : { background: "linear-gradient(135deg, #7c3aed 0%, #2563eb 100%)", border: "none", color: "#fff" }}
          >
            ✨ ให้ AI เสนอตัวละคร
          </Button>
          <Button onClick={skip} disabled={status === "todo"}>
            ไม่ต้องสร้างเพิ่ม ใช้ Cast ที่มีอยู่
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
                busy={busy}
                pricePerPicture={ctx.pricePerPicture * CANDIDATES}
                onRegenerate={() => confirmRegenerate(i)}
                onChange={(patchP) => setProposals((list) => list.map((x, j) => (j === i ? { ...x, ...patchP } : x)))}
              />
            ))}
          </div>

          {!cast.done && (
            <Space wrap style={{ marginTop: 16 }}>
              <Button type="primary" loading={busy} disabled={toMake.length === 0} onClick={confirmMakePictures}>
                สร้างรูปให้ {toMake.length} รายการ (≈ {formatUsd(ctx.pricePerPicture * CANDIDATES * toMake.length)})
              </Button>
              <Button disabled={!allChosen || busy} onClick={() => void addToCast()}>
                เพิ่ม {included.length} รายการเข้า Cast + ปรับบท (ไม่กี่เซ็นต์)
              </Button>
              <Button onClick={confirmPropose} disabled={busy}>
                ✨ ให้ AI เสนอใหม่
              </Button>
              <Button type="text" onClick={skip}>
                ไม่ต้องสร้างเพิ่ม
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
  busy,
  pricePerPicture,
  onRegenerate,
  onChange,
}: {
  ctx: WfCtx;
  index: number;
  proposal: WorkflowCastProposal;
  locked: boolean;
  tick: number;
  busy: boolean;
  /** What a new set of this member's pictures costs. */
  pricePerPicture: number;
  onRegenerate: () => void;
  onChange: (change: Partial<WorkflowCastProposal>) => void;
}) {
  const { message } = App.useApp();
  // Editing the member: its name, its note and its picture prompt (Thai for the owner, English for the model).
  const [editing, setEditing] = useState(false);
  const [draft, setDraft] = useState({ name: "", callName: "", note: "", th: "", en: "" });
  const [translating, setTranslating] = useState(false);
  // The Thai text the English was last made from (or was last hand-edited alongside).
  const [syncedTh, setSyncedTh] = useState("");
  const staleEn = draft.th.trim() !== syncedTh.trim();
  const enHasThai = hasThaiLetters(draft.en);
  const canSave = draft.name.trim() !== "" && draft.en.trim() !== "" && !enHasThai && !staleEn && callNameOk(draft.callName);

  function startEdit() {
    setDraft({ name: proposal.name, callName: proposal.callName ?? "", note: proposal.note, th: proposal.pictureTh, en: proposal.pictureEn });
    setSyncedTh(proposal.pictureTh);
    setEditing(true);
  }

  async function translate() {
    setTranslating(true);
    try {
      const r = await translatePrompt({ kind: "picture", direction: "toEnglish", text: draft.th });
      setDraft((d) => ({ ...d, en: r.text }));
      setSyncedTh(draft.th);
      message.success(`แปลแล้ว (≈ ${formatUsd(r.costUsd)})`);
    } catch (err) {
      message.error(err instanceof Error ? err.message : "Could not translate.");
    } finally {
      setTranslating(false);
    }
  }

  function save() {
    onChange({
      name: draft.name.trim(),
      callName: draft.callName.trim(),
      note: draft.note.trim(),
      pictureTh: draft.th.trim(),
      pictureEn: draft.en.trim(),
    });
    setEditing(false);
    message.info("บันทึกพรอมต์แล้ว รูปเดิมยังเป็นของพรอมต์เก่า กด \"สร้างรูปใหม่\" ที่การ์ดนี้เพื่อสร้างตามที่แก้");
  }
  const { kf, refresh } = useKeyframeContext(ctx.profile.id, castContext(ctx.workflow.id, index));

  // From a real photo: on a realistic profile the photo IS the member's picture (free); on 3d / 2d the image
  // model redraws it in the profile's style (CANDIDATES pictures to choose from, asked first with the price).
  const style = ctx.profile.videoStyle;
  const usePhotoAsIs = style === "realistic";
  const [photoOpen, setPhotoOpen] = useState(false);
  const [photoId, setPhotoId] = useState("");
  const [photoNotes, setPhotoNotes] = useState("");
  const [uploading, setUploading] = useState(false);
  const [redrawing, setRedrawing] = useState(false);
  async function pickPhoto(file: File) {
    if (file.type !== "image/jpeg" && file.type !== "image/png") {
      message.error("Use a JPG or PNG photo.");
      return;
    }
    setUploading(true);
    try {
      const img = await uploadImage(await shrinkPhoto(file));
      setPhotoId(img.id);
    } catch (err) {
      message.error(err instanceof Error ? err.message : "Could not upload the photo.");
    } finally {
      setUploading(false);
    }
  }
  async function applyPhoto() {
    if (usePhotoAsIs) {
      onChange({ chosenImageId: photoId, fromPhoto: true });
      setPhotoOpen(false);
      setPhotoId("");
      return;
    }
    setRedrawing(true);
    try {
      await createKeyframe({
        profileId: ctx.profile.id,
        prompt: photoNotes.trim(),
        model: ctx.model,
        count: CANDIDATES,
        castIds: [],
        context: castContext(ctx.workflow.id, index),
        sourceImageId: photoId,
      });
      refreshCredits();
      onChange({ chosenImageId: "", fromPhoto: false });
      await refresh();
      setPhotoOpen(false);
      setPhotoId("");
      setPhotoNotes("");
    } catch (err) {
      message.error(err instanceof Error ? err.message : "Could not redraw the photo.");
    } finally {
      setRedrawing(false);
    }
  }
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
        {proposal.callName ? (
          <Tag variant="outlined" title="คำเรียกในพรอมต์ภาษาอังกฤษ">
            {proposal.callName}
          </Tag>
        ) : null}
      </div>
      <Typography.Text type="secondary" style={{ display: "block", fontSize: 12, marginTop: 4 }}>
        {proposal.pictureTh}
      </Typography.Text>
      <Typography.Text type="secondary" style={{ display: "block", fontSize: 12, marginTop: 2 }}>
        note: {proposal.note || "—"}
      </Typography.Text>
      {!locked && !editing && (
        <Space size={4} wrap style={{ marginTop: 4 }}>
          <Button size="small" type="link" style={{ padding: 0 }} onClick={startEdit}>
            ✎ แก้พรอมต์
          </Button>
          {proposal.include && (
            <Button size="small" type="link" style={{ padding: 0 }} disabled={busy} onClick={onRegenerate}>
              สร้างรูปใหม่ (≈ {formatUsd(pricePerPicture)})
            </Button>
          )}
          {proposal.include && (
            <Button size="small" type="link" style={{ padding: 0 }} disabled={busy} onClick={() => setPhotoOpen(true)}>
              📷 จากรูปจริง…
            </Button>
          )}
        </Space>
      )}
      <Modal
        open={photoOpen}
        title={`"${proposal.name}" จากรูปจริง`}
        okText={
          usePhotoAsIs ? "ใช้รูปนี้ (ฟรี)" : `วาดใหม่เป็น ${videoStyleLabel(style)} (≈ ${formatUsd(pricePerPicture)})`
        }
        cancelText="ยกเลิก"
        okButtonProps={{ disabled: photoId === "", loading: redrawing }}
        onOk={() => void applyPhoto()}
        onCancel={() => setPhotoOpen(false)}
      >
        <Typography.Paragraph type="secondary" style={{ fontSize: 13 }}>
          {usePhotoAsIs
            ? "ช่องแบบ realistic ใช้รูปถ่ายจริงเป็นรูปของตัวละครได้เลย ไม่ต้องสร้างใหม่ ไม่เสียเงิน"
            : `AI วาดรูปนี้ใหม่เป็นสไตล์ของช่อง (${videoStyleLabel(style)}) โดยคงท่าทางและหน้าตา ได้ ${CANDIDATES} รูปให้เลือกในการ์ดนี้ หักจากเครดิต fal.ai`}{" "}
          ใช้เฉพาะรูปที่คุณมีสิทธิ์ใช้
        </Typography.Paragraph>
        {photoId ? (
          <div style={{ display: "flex", gap: 12, alignItems: "center", marginBottom: 12 }}>
            {/* eslint-disable-next-line @next/next/no-img-element */}
            <img src={imageSrc(photoId)} alt="Source photo" style={{ width: 96, height: 96, objectFit: "cover", borderRadius: 8 }} />
            <Button type="text" size="small" onClick={() => setPhotoId("")}>
              เลือกรูปอื่น
            </Button>
          </div>
        ) : (
          <Upload
            accept="image/png,image/jpeg"
            maxCount={1}
            showUploadList={false}
            beforeUpload={(file) => {
              void pickPhoto(file);
              return false;
            }}
          >
            <Button loading={uploading} style={{ marginBottom: 12 }}>
              เลือกรูปจริง…
            </Button>
          </Upload>
        )}
        {!usePhotoAsIs && (
          <>
            <Typography.Text style={{ fontSize: 12 }}>สิ่งที่อยากเปลี่ยน (ไม่บังคับ, ภาษาอังกฤษ) เช่น wearing a red jersey</Typography.Text>
            <Input.TextArea
              value={photoNotes}
              autoSize={{ minRows: 2, maxRows: 4 }}
              maxLength={600}
              status={hasThaiLetters(photoNotes) ? "error" : undefined}
              onChange={(e) => setPhotoNotes(e.target.value)}
            />
          </>
        )}
      </Modal>
      {editing && (
        <div style={{ marginTop: 8, display: "grid", gap: 8 }}>
          <div>
            <Typography.Text style={{ fontSize: 12 }}>ชื่อ</Typography.Text>
            <Input value={draft.name} maxLength={60} onChange={(e) => setDraft((d) => ({ ...d, name: e.target.value }))} />
          </div>
          <div>
            <Typography.Text style={{ fontSize: 12 }}>
              คำเรียกในพรอมต์ (English) เช่น the older sister — ใช้แยกตัวละครที่คล้ายกัน
            </Typography.Text>
            <Input
              value={draft.callName}
              maxLength={60}
              placeholder="the older sister"
              status={callNameOk(draft.callName) ? undefined : "error"}
              onChange={(e) => setDraft((d) => ({ ...d, callName: e.target.value }))}
            />
            {!callNameOk(draft.callName) && (
              <Typography.Text type="danger" style={{ display: "block", fontSize: 12 }}>
                ภาษาอังกฤษเท่านั้น ห้ามมีเครื่องหมายคำพูด
              </Typography.Text>
            )}
          </div>
          <div>
            <Typography.Text style={{ fontSize: 12 }}>
              พรอมต์รูป (ภาษาไทย) เช่น ระบุว่าเป็นคนไทย อายุ ผม เสื้อผ้า
            </Typography.Text>
            <Input.TextArea
              value={draft.th}
              autoSize={{ minRows: 2, maxRows: 6 }}
              maxLength={600}
              onChange={(e) => setDraft((d) => ({ ...d, th: e.target.value }))}
            />
            <Button size="small" style={{ marginTop: 4 }} loading={translating} disabled={draft.th.trim() === ""} onClick={() => void translate()}>
              แปลเป็นอังกฤษ (ไม่ถึงเซ็นต์)
            </Button>
          </div>
          <div>
            <Typography.Text style={{ fontSize: 12 }}>พรอมต์ที่ส่งให้โมเดลรูป (English) แก้เองได้</Typography.Text>
            <Input.TextArea
              value={draft.en}
              autoSize={{ minRows: 2, maxRows: 6 }}
              maxLength={800}
              status={enHasThai ? "error" : undefined}
              onChange={(e) => {
                setDraft((d) => ({ ...d, en: e.target.value }));
                setSyncedTh(draft.th); // a hand-edited English counts as matching the Thai
              }}
            />
            {enHasThai && (
              <Typography.Text type="danger" style={{ display: "block", fontSize: 12 }}>
                ช่องอังกฤษมีตัวอักษรไทย กดแปลหรือแก้ให้เป็นอังกฤษล้วน
              </Typography.Text>
            )}
            {staleEn && !enHasThai && (
              <Typography.Text type="warning" style={{ display: "block", fontSize: 12 }}>
                แก้ภาษาไทยแล้ว ยังไม่ได้แปล กด “แปลเป็นอังกฤษ” หรือแก้ช่องอังกฤษเอง
              </Typography.Text>
            )}
          </div>
          <div>
            <Typography.Text style={{ fontSize: 12 }}>note (English: ลักษณะที่ต้องคงเดิมทุกช็อต)</Typography.Text>
            <Input value={draft.note} maxLength={150} onChange={(e) => setDraft((d) => ({ ...d, note: e.target.value }))} />
            {hasThaiLetters(draft.note) && (
              <Typography.Text type="danger" style={{ display: "block", fontSize: 12 }}>
                note ต้องเป็นอังกฤษ (ส่งให้โมเดลรูปตามที่พิมพ์)
              </Typography.Text>
            )}
          </div>
          <Space>
            <Button type="primary" size="small" disabled={!canSave || hasThaiLetters(draft.note)} onClick={save}>
              บันทึก
            </Button>
            <Button size="small" onClick={() => setEditing(false)}>
              ยกเลิก
            </Button>
          </Space>
        </div>
      )}

      {proposal.include && proposal.fromPhoto && proposal.chosenImageId !== "" && (
        <div style={{ marginTop: 8 }}>
          {/* eslint-disable-next-line @next/next/no-img-element */}
          <img
            src={imageSrc(proposal.chosenImageId)}
            alt={`${proposal.name} photo`}
            style={{ width: 110, height: 196, objectFit: "cover", display: "block", borderRadius: 8, border: "3px solid var(--acmp-tungsten)" }}
          />
          <Typography.Text type="secondary" style={{ fontSize: 12 }}>
            ใช้รูปจริงของคุณ
          </Typography.Text>
        </div>
      )}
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
                  onClick={() => onChange({ chosenImageId: id, fromPhoto: false })}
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
                <ZoomLink src={imageSrc(id)} label="ขยายดู" downloadName={`cast-${proposal.name}`} />
              </div>
            );
          })}
        </div>
      )}
    </div>
  );
}

/** One small picture of a cast member (the first one), or an empty box when it has none. */
function Thumb({ id, size }: { id?: string; size: number }) {
  if (!id) return <span style={{ width: size, height: size, borderRadius: 6, border: "1px dashed var(--acmp-rule)", display: "inline-block" }} />;
  // eslint-disable-next-line @next/next/no-img-element
  return <img src={imageSrc(id)} alt="" style={{ width: size, height: size, objectFit: "cover", borderRadius: 6, display: "block" }} />;
}
