"use client";

import { useEffect, useState } from "react";
import { Alert, App, Button, Checkbox, Input, InputNumber, Modal, Select, Typography } from "antd";
import SecondsField from "@/components/SecondsField";
import AspectField from "@/components/AspectField";
import CameraField from "@/components/CameraField";
import VideoModelField from "@/components/VideoModelField";
import { ApiError, createWorkflow, draftVideo, getStudioPricing, listPickableProducts, saveWorkflowState } from "@/lib/api";
import { formatUsd } from "@/lib/format";
import { modelSpeaks, pricingFor, type PickableProduct, type StudioPricing, type Workflow } from "@/lib/types";
import { mobileModal } from "@/lib/ui";
import { refreshCredits } from "../../CreditsBadge";

type Mode = "general" | "film" | "explainer" | "review" | "singletake";

const MODES: { value: Mode; label: string; hint: string }[] = [
  { value: "general", label: "ทั่วไป · General", hint: "เรื่องสั้นจากไอเดียที่ให้" },
  {
    value: "film",
    label: "หนังสั้น · Film",
    hint: "เรื่องสั้นตลกเสียดสี เล่าด้วยภาพ ไม่มีบทพูด: ตั้งเรื่อง → ตึงขึ้น → ตบมุก → ปิดท้าย",
  },
  {
    value: "explainer",
    label: "ให้ความรู้ · Explainer",
    hint: "คลิปให้ความรู้ที่มีคนพากย์: AI เขียนบทพากย์ภาษาไทยให้ทุกช็อต (คำถามเปิด → ประเด็น → สรุป → ข้อควรระวัง) แล้วคำนวณความยาวช็อตจากบท ช่อง Seconds คือความยาวช็อตสูงสุด ตรวจข้อเท็จจริงในบทก่อนใช้เสมอ (บนโมเดลที่คนพูดในคลิป เช่น Gemini Omni บทนี้ถูกอ่านเป็นเสียงผู้เล่าเรื่องนอกจอในคลิปเอง ไม่ต้องสร้างเสียงแยก)",
  },
  {
    value: "singletake",
    label: "คลิปเดียวยาว · Single take",
    hint: "เรื่องทั้งเรื่องในคลิปเดียวที่ยาวสูงสุดเท่าที่โมเดลทำได้ (Omni 15 วินาที) เล่าเป็นหลายจังหวะมีตัดภาพกลางคลิป ใช้ตัวละครจาก Cast ของเรื่อง (เช่น หมาของคุณกับถุงของเล่น) ขั้นตอน: ตัวละคร → รูปเฟรมแรก → กดสร้างคลิป ไม่มีขั้นฉาก ใช้ได้กับโมเดลที่ตัดภาพในคลิปได้ (Gemini Omni, Kling 4.0)",
  },
  {
    value: "review",
    label: "รีวิวสินค้า · Review (UGC)",
    hint: "รีวิวสินค้าจริงในคลิปเดียว คนพูดไทยต่อกล้อง 2–4 จังหวะ ขั้นตอน: คนรีวิว → รูปเฟรมแรก (ใช้รูปจริงของสินค้า) → กดสร้างคลิป ไม่มีขั้นฉาก ใช้ได้กับโมเดลที่คนพูดในคลิป (Gemini Omni) เท่านั้น",
  },
];

/**
 * Starts a workflow: the owner gives an idea (a topic, an idea or a synopsis), and the AI drafts
 * the video; then the workflow page takes over (cast, scene, pictures, clips). The draft costs a
 * few cents of AI writing, asked first; nothing else is spent here.
 */
export default function WorkflowModal({
  open,
  profileId,
  videoModel,
  videoAudio,
  defaultFormat,
  defaultCamera,
  onClose,
  onCreated,
}: {
  open: boolean;
  profileId: string;
  videoModel: string;
  videoAudio: boolean;
  /** The profile's camera default ("gentle", "static" or "handheld"). */
  defaultCamera: string;
  /** The kind of film the profile mostly makes; a workflow knows general, film, explainer and review (review only on a model whose people speak), so anything else starts as general. */
  defaultFormat: string;
  onClose: () => void;
  onCreated: (workflow: Workflow) => void;
}) {
  return (
    <Modal
      title="New workflow"
      open={open}
      onCancel={onClose}
      footer={null}
      width={640}
      destroyOnHidden
      {...mobileModal}
    >
      {open && <WorkflowForm profileId={profileId} defaultModel={videoModel} defaultAudio={videoAudio} defaultFormat={defaultFormat} defaultCamera={defaultCamera} onCreated={onCreated} />}
    </Modal>
  );
}

function WorkflowForm({
  profileId,
  defaultModel,
  defaultAudio,
  defaultFormat,
  defaultCamera,
  onCreated,
}: {
  profileId: string;
  /** The profile's default model and sound: what this workflow's video starts at. */
  defaultModel: string;
  defaultAudio: boolean;
  defaultFormat: string;
  defaultCamera: string;
  onCreated: (workflow: Workflow) => void;
}) {
  const { message, modal } = App.useApp();
  const [videoModel, setVideoModel] = useState(defaultModel);
  const [aspect, setAspect] = useState("9:16");
  const [beatShots, setBeatShots] = useState(false);
  const [camera, setCamera] = useState(defaultCamera === "static" || defaultCamera === "handheld" ? defaultCamera : "gentle");
  const [cameraTouched, setCameraTouched] = useState(false);
  const [videoAudio, setVideoAudio] = useState(defaultAudio);
  const [idea, setIdea] = useState("");
  const [shots, setShots] = useState(5);
  const [seconds, setSeconds] = useState(5);
  const [mode, setMode] = useState<Mode>(defaultFormat === "film" ? "film" : defaultFormat === "explainer" ? "explainer" : defaultFormat === "review" && modelSpeaks(defaultModel) ? "review" : "general");
  const [productId, setProductId] = useState("");
  const [products, setProducts] = useState<PickableProduct[] | null>(null);
  const review = mode === "review";
  const singleTake = mode === "singletake";
  const explainer = mode === "explainer";
  const oneClip = review || singleTake;
  useEffect(() => {
    listPickableProducts()
      .then(setProducts)
      .catch(() => setProducts([]));
  }, []);
  function changeMode(next: Mode) {
    setMode(next);
    if (!cameraTouched && next === "review") setCamera("handheld");
    // A single take is ONE clip: start it at the longest the model makes.
    if (next === "singletake") setSeconds(secondsOptions[secondsOptions.length - 1] ?? seconds);
    // A narrated shot is as long as its narration needs, up to this: 4 s holds under 40 Thai characters, so start near 8 s.
    if (next === "explainer" && seconds < 6) {
      const eight = secondsOptions.filter((s) => s <= 8);
      setSeconds(eight.length ? Math.max(...eight) : seconds);
    }
  }
  const [busy, setBusy] = useState(false);
  const [errors, setErrors] = useState<Record<string, string>>({});

  const [pricing, setPricing] = useState<StudioPricing | null>(null);
  // Beats in every shot: for a model that cuts inside a clip, in the formats that are not one clip already.
  const beatsAllowed = !oneClip && pricingFor(pricing, videoModel)?.multiPrompt === true;
  useEffect(() => {
    getStudioPricing()
      .then(setPricing)
      .catch(() => {
        /* the length box falls back to Kling's range */
      });
  }, []);
  const secondsOptions = pricingFor(pricing, videoModel)?.seconds ?? Array.from({ length: 13 }, (_, i) => i + 3);

  // Another model may not take the chosen length (Veo: 4, 6 or 8): move to the nearest it does.
  function changeModel(model: string, audio: boolean) {
    setVideoModel(model);
    setVideoAudio(audio);
    if (mode === "review" && !modelSpeaks(model)) setMode("general"); // a review needs a model whose people speak
    if (mode === "singletake" && pricingFor(pricing, model)?.multiPrompt !== true) setMode("general"); // a single take needs a model that cuts inside a clip
    const options = pricingFor(pricing, model)?.seconds;
    if (options && options.length > 0 && !options.includes(seconds)) {
      setSeconds(options.reduce((best, s) => (Math.abs(s - seconds) < Math.abs(best - seconds) ? s : best), options[0]));
    }
  }

  function confirm() {
    modal.confirm({
      title: "เริ่ม workflow และให้ AI เขียนร่าง?",
      content: (
        <>
          <p style={{ margin: "0 0 8px" }}>
            {review ? `AI เขียนรีวิวคลิปเดียว ${seconds} วินาที (จังหวะ บทพูดภาษาไทย พรอมต์ภาพเฟรมแรก)` : singleTake ? `AI เขียนคลิปเดียว ${seconds} วินาที เป็นจังหวะเรียงเวลา (พรอมต์ภาพเฟรมแรก จังหวะ ตัดภาพ)` : explainer ? `AI เขียนร่าง ${shots} ช็อต (ฉาก พรอมต์ภาพ บทพากย์ภาษาไทยของทุกช็อต ความยาวช็อตตามบท ไม่เกิน ${seconds} วินาที)` : `AI เขียนร่าง ${shots} ช็อต (ฉาก พรอมต์ภาพ พรอมต์การเคลื่อนไหว)`} ค่าใช้จ่ายเป็นค่า token ของ AI เขียนข้อความ{" "}
            <strong>ประมาณไม่กี่เซ็นต์ที่สุด</strong> ราคาจริงแสดงหลังเสร็จ
          </p>
          <p style={{ margin: 0, fontSize: 13 }}>
            ยังไม่สร้างรูปหรือคลิป ขั้นต่อไป (ตัวละคร ฉาก รูปของแต่ละช็อต คลิป) จะถามราคาก่อนทุกขั้น
          </p>
        </>
      ),
      okText: "เริ่ม (ไม่กี่เซ็นต์ที่สุด)",
      cancelText: "ยกเลิก",
      onOk: () => start(),
    });
  }

  async function start() {
    setBusy(true);
    setErrors({});
    let drafted: { id: string } | null = null;
    try {
      const r = await draftVideo({
        profileId,
        topic: idea,
        shots: oneClip ? 1 : shots,
        seconds,
        mode,
        productId: review ? productId : undefined,
        videoModel,
        videoAudio,
        aspect,
        camera,
        beatShots: beatsAllowed && beatShots ? true : undefined,
      });
      drafted = r.video;
      refreshCredits();
      message.success(`AI เขียนร่างแล้ว (${r.model}) ราคา ${formatUsd(r.costUsd)}`);
      const created = await createWorkflow({ profileId, videoId: r.video.id, idea });
      if (oneClip) {
        // The workflow knows it is one clip (a review: one reviewer and the product's real pictures; a single take: the film's own cast; neither has a scene step).
        try {
          const format = review ? "review" : "singletake";
          await saveWorkflowState(created.id, { v: 1, format });
          created.state = { ...created.state, v: 1, format };
        } catch {
          message.warning("เริ่ม workflow แล้ว แต่ตั้งเป็นแบบรีวิวไม่สำเร็จ ลบ workflow แล้วเริ่มใหม่", 8);
        }
      }
      onCreated(created);
    } catch (err) {
      if (err instanceof ApiError && err.fieldErrors) {
        setErrors(err.fieldErrors as Record<string, string>);
      } else if (drafted) {
        message.error(
          `เขียนร่างแล้ว แต่เริ่ม workflow ไม่สำเร็จ: ${err instanceof Error ? err.message : "error"} (วิดีโอร่างอยู่ในรายการ Videos)`,
          8,
        );
      } else {
        message.error(err instanceof Error ? err.message : "The draft could not be written.");
      }
    } finally {
      setBusy(false);
    }
  }

  return (
    <>
      <Typography.Paragraph type="secondary">
        ใส่หัวข้อ ไอเดีย หรือเรื่องย่อ (ภาษาไทยหรืออังกฤษ) AI เขียนร่างให้ แล้วคุณพาไปต่อทีละขั้น: ตัวละคร → ฉาก → รูปของทุกช็อต → กดสร้างคลิป
      </Typography.Paragraph>

      <Typography.Text>Idea</Typography.Text>
      <Input.TextArea
        value={idea}
        onChange={(e) => setIdea(e.target.value)}
        autoSize={{ minRows: 4, maxRows: 10 }}
        maxLength={1000}
        showCount
        status={errors.topic || errors.idea ? "error" : undefined}
        placeholder="เช่น นักแบดมินตันวัยเก๋านั่งพักข้างสนาม ดื่มน้ำจากกระติกสีเขียวอย่างสดชื่น แล้วลุกขึ้นไปตบลูกอย่างมั่นใจ"
      />
      {(errors.topic || errors.idea) && (
        <Typography.Text type="danger" style={{ display: "block", marginTop: 4 }}>
          {errors.topic || errors.idea}
        </Typography.Text>
      )}

      <div style={{ marginTop: 20 }}>
        <Typography.Text>รูปแบบ · Format</Typography.Text>
        <div style={{ marginTop: 4 }}>
          <div style={{ display: "flex", flexWrap: "wrap", gap: 8 }}>
            {(MODES.filter((m) => (m.value !== "review" || modelSpeaks(videoModel)) && (m.value !== "singletake" || pricingFor(pricing, videoModel)?.multiPrompt === true)).map((m) => ({ value: m.value, label: m.label }))).map((o) => (
              <Button key={o.value} type={o.value === mode ? "primary" : "default"} onClick={() => changeMode(o.value)}>
                {o.label}
              </Button>
            ))}
          </div>
        </div>
        <Typography.Text type="secondary" style={{ display: "block", fontSize: 12, marginTop: 4 }}>
          {MODES.find((m) => m.value === mode)?.hint}
        </Typography.Text>
        <div style={{ marginTop: 12 }}>
          {beatsAllowed && (
            <div>
              <Checkbox checked={beatShots} onChange={(e) => setBeatShots(e.target.checked)}>
                แบ่งแต่ละช็อตเป็นหลายจังหวะ (ตัดภาพในคลิปเดียว)
              </Checkbox>
              <Typography.Text type="secondary" style={{ display: "block", fontSize: 12, marginLeft: 24 }}>
                ทุกช็อตเล่าเป็นจังหวะเรียงเวลา มีตัดภาพกลางคลิป รูปเริ่มต้นรูปเดียวต่อหนึ่งช็อต จึงใช้รูปน้อยลงและเสียค่าสร้างรูปน้อยลง
                (Gemini Omni, Kling 4.0)
              </Typography.Text>
            </div>
          )}
        </div>
      </div>

      {review && (
        <div style={{ marginTop: 20 }}>
          <Typography.Text>สินค้า · Product</Typography.Text>
          {products !== null && products.length === 0 ? (
            <Alert type="warning" showIcon style={{ marginTop: 4 }} title="ยังไม่มีสินค้าที่มีรูป เพิ่มรูปสินค้าที่หน้า Products ก่อน" />
          ) : (
            <Select
              value={productId || undefined}
              onChange={setProductId}
              loading={products === null}
              placeholder="เลือกสินค้า"
              style={{ width: "100%", marginTop: 4 }}
              options={(products ?? []).map((p) => ({ value: p.id, label: `${p.name} (${p.pictures.length} รูป)` }))}
            />
          )}
          {errors.productId && (
            <Typography.Text type="danger" style={{ display: "block", marginTop: 4 }}>
              {errors.productId}
            </Typography.Text>
          )}
        </div>
      )}

      <div style={{ marginTop: 20 }}>
        <Typography.Text>โมเดลวิดีโอ · Video model</Typography.Text>
        <div style={{ marginTop: 4 }}>
          <VideoModelField model={videoModel} audio={videoAudio} onChange={changeModel} pricing={pricing} aspect={aspect} />
        </div>
        <div style={{ marginTop: 12 }}>
          <Typography.Text>ขนาดภาพ · Frame shape</Typography.Text>
          <div style={{ marginTop: 4 }}>
            <AspectField value={aspect} onChange={setAspect} pricing={pricing} model={videoModel} />
          </div>
        </div>
        <div style={{ marginTop: 12 }}>
          <Typography.Text>กล้อง · Camera</Typography.Text>
          <div style={{ marginTop: 4 }}>
            <CameraField
              value={camera}
              onChange={(c) => {
                setCamera(c);
                setCameraTouched(true);
              }}
            />
          </div>
        </div>
        {errors.videoModel && (
          <Typography.Text type="danger" style={{ display: "block", marginTop: 4 }}>
            {errors.videoModel}
          </Typography.Text>
        )}
      </div>

      <div style={{ display: "flex", gap: 24, flexWrap: "wrap", marginTop: 20 }}>
        {!oneClip && (
        <div>
          <Typography.Text>Shots</Typography.Text>
          <div>
            <InputNumber min={1} max={12} precision={0} value={shots} onChange={(v) => setShots(typeof v === "number" ? v : 5)} />
          </div>
          {errors.shots && <Typography.Text type="danger">{errors.shots}</Typography.Text>}
        </div>
        )}
        <div>
          <Typography.Text>{oneClip ? "ความยาวคลิป · Clip length (seconds)" : explainer ? "Longest shot (seconds)" : "Seconds per shot"}</Typography.Text>
          <div>
            <SecondsField options={secondsOptions} value={seconds} onChange={setSeconds} />
          </div>
          {errors.seconds && <Typography.Text type="danger">{errors.seconds}</Typography.Text>}
        </div>
      </div>

      {errors.profileId && <Alert style={{ marginTop: 16 }} type="error" showIcon title={errors.profileId} />}

      <Button
        type="primary"
        style={{ marginTop: 24 }}
        loading={busy}
        disabled={idea.trim().length < 3 || (review && !productId)}
        onClick={confirm}
      >
        เริ่ม workflow
      </Button>
    </>
  );
}
