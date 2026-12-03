"use client";

import { useEffect, useState } from "react";
import { Alert, App, Button, Checkbox, Input, InputNumber, Modal, Select, Typography } from "antd";
import SecondsField from "@/components/SecondsField";
import AspectField from "@/components/AspectField";
import CameraField from "@/components/CameraField";
import VideoModelField from "@/components/VideoModelField";
import { ApiError, createWorkflow, draftVideo, getStudioPricing, listCast, listPickableProducts, saveWorkflowState } from "@/lib/api";
import { formatUsd } from "@/lib/format";
import { CAST_ROLES, modelSpeaks, pricingFor, type CastMember, type PickableProduct, type StudioPricing, type Video, type Workflow } from "@/lib/types";
import { mobileModal } from "@/lib/ui";
import { refreshCredits } from "../../CreditsBadge";

/** The kinds of video the AI can draft. Mirrors scriptwriter.Mode. */
type DraftMode = "general" | "product" | "film" | "explainer" | "review" | "singletake";

const MODE_OPTIONS: { value: DraftMode; label: string; hint: string }[] = [
  {
    value: "general",
    label: "ทั่วไป · General",
    hint: "เรื่องสั้นจากหัวข้อที่ให้ (เหมือนเดิม)",
  },
  {
    value: "product",
    label: "สินค้า · Product",
    hint: "คลิปเกี่ยวกับสินค้าจริงที่ต้องเหมือนของจริง: ฮุก → ใช้งานในชีวิตจริง → ช็อตสินค้านิ่งๆ ตอนจบ ไม่ซูมโลโก้ ไม่อ้างอะไรเกินโน้ตที่คุณเขียน",
  },
  {
    value: "film",
    label: "หนังสั้น · Film",
    hint: "เรื่องสั้นตลกเสียดสี เล่าด้วยภาพ ไม่มีบทพูด: ตั้งเรื่อง → ตึงขึ้น → ตบมุก → ปิดท้าย (ใส่คำบรรยายภายหลังในโปรแกรมตัดต่อ)",
  },
  {
    value: "explainer",
    label: "ให้ความรู้ · Explainer",
    hint: "คลิปให้ความรู้ที่มีคนพากย์: AI เขียนบทพากย์ภาษาไทยให้ทุกช็อต (ช็อตละหนึ่งแนวคิด: คำถามเปิด → ประเด็น → สรุป → ข้อควรระวัง) แล้วคำนวณความยาวช็อตจากบท ภาพเป็นไดอะแกรมง่ายๆ ไม่มีตัวหนังสือในภาพ ตรวจข้อเท็จจริงในบทก่อนใช้เสมอ (บนโมเดลที่คนพูดในคลิป เช่น Gemini Omni บทนี้ถูกอ่านเป็นเสียงผู้เล่าเรื่องนอกจอในคลิปเอง ไม่ต้องสร้างเสียงแยก)",
  },
  {
    value: "singletake",
    label: "คลิปเดียวยาว · Single take",
    hint: "เรื่องทั้งเรื่องในคลิปเดียวยาวสูงสุดเท่าที่โมเดลทำได้ (Omni 15 วินาที) เล่าเป็นจังหวะเรียงเวลาหลายจังหวะ มีตัดภาพกลางคลิป ใช้รูปอ้างอิงตัวละครใน Cast (เช่น หมาของคุณกับถุงของเล่น) ไม่ต้องตั้ง shots=1 หรือวินาทีเอง ใช้ได้กับโมเดลที่ตัดภาพในคลิปได้ (Gemini Omni, Kling 4.0) จำนวนจังหวะสูงสุดตามโมเดล",
  },
  {
    value: "review",
    label: "รีวิว · Review (UGC)",
    hint: "รีวิวสินค้าจริงในคลิปเดียว: คนพูดภาษาไทยต่อกล้องเหมือนถ่ายเองด้วยมือถือ 2–4 จังหวะตัดต่อกัน แต่ละจังหวะมีบทพูด ใช้รูปจริงของสินค้า ราคาที่พูดมาจากแคตตาล็อก และพูดได้เฉพาะสิ่งที่โน้ตสินค้าของคุณรองรับ ใช้ได้กับโมเดลที่คนพูดในคลิป (Gemini Omni) ตรวจราคา ตัวเลข และโลโก้ก่อนโพสต์เสมอ",
  },
];

/**
 * Asks the script helper to draft a whole video: the owner gives the topic and
 * how many shots of how many seconds, and gets a new Video with the scene and
 * each shot's picture prompt, motion prompt and length filled in, to read and
 * change. It makes no pictures and no clips, so the only cost is the model's
 * reply; fal bills per token, so the exact cost is shown afterwards.
 */
export default function DraftModal({
  open,
  profileId,
  videoModel,
  videoAudio,
  defaultFormat,
  defaultCamera,
  onClose,
  onDrafted,
  onWorkflow,
}: {
  open: boolean;
  profileId: string;
  /** The profile's camera default ("gentle" or "static"): where the camera choice starts. */
  defaultCamera: string;
  /** The kind of film the profile mostly makes: the format the box starts on. */
  defaultFormat: string;
  /** The profile's default model and sound: what the video's own choice starts at. */
  videoModel: string;
  videoAudio: boolean;
  onClose: () => void;
  onDrafted: (video: Video) => void;
  /** When the owner ticked "continue step by step": the workflow started around the new video. */
  onWorkflow?: (workflow: Workflow) => void;
}) {
  return (
    <Modal
      title="Draft a video with AI"
      open={open}
      onCancel={onClose}
      footer={null}
      width={640}
      destroyOnHidden
      {...mobileModal}
    >
      {open && <DraftForm profileId={profileId} defaultModel={videoModel} defaultAudio={videoAudio} defaultFormat={defaultFormat} defaultCamera={defaultCamera} onDrafted={onDrafted} onWorkflow={onWorkflow} />}
    </Modal>
  );
}

function DraftForm({
  profileId,
  defaultModel,
  defaultAudio,
  defaultFormat,
  defaultCamera,
  onDrafted,
  onWorkflow,
}: {
  profileId: string;
  defaultModel: string;
  defaultAudio: boolean;
  defaultFormat: string;
  defaultCamera: string;
  onDrafted: (video: Video) => void;
  onWorkflow?: (workflow: Workflow) => void;
}) {
  const { message, modal } = App.useApp();
  // This video's own model and sound; they start at the profile's defaults.
  const [videoModel, setVideoModel] = useState(defaultModel);
  const [aspect, setAspect] = useState("9:16");
  // How the camera behaves in the clips: starts on the profile's default. A product video starts on static (the
  // product must look exactly as it is) unless the owner has chosen by hand.
  const [beatShots, setBeatShots] = useState(false);
  // Music inside the clip (a one-clip video on a model that makes its own sound); off = music is added in the editor.
  const [music, setMusic] = useState(false);
  const [camera, setCamera] = useState(defaultFormat === "review" && modelSpeaks(defaultModel) ? "handheld" : defaultCamera === "static" || defaultCamera === "handheld" ? defaultCamera : "gentle");
  const [cameraTouched, setCameraTouched] = useState(false);
  const [videoAudio, setVideoAudio] = useState(defaultAudio);
  const [topic, setTopic] = useState("");
  // Optional material the draft must be based on (a checked article, notes).
  const [source, setSource] = useState("");
  const [shots, setShots] = useState(4);
  const [seconds, setSeconds] = useState(4);
  const [title, setTitle] = useState("");
  // What kind of video: the structure the AI is told to follow. Product needs a
  // catalog product that has pictures (so its real look can be kept).
  const [mode, setMode] = useState<DraftMode>(
    MODE_OPTIONS.some((m) => m.value === defaultFormat && (m.value !== "review" || modelSpeaks(defaultModel)))
      ? (defaultFormat as DraftMode)
      : "general",
  );
  const [productId, setProductId] = useState("");
  const [products, setProducts] = useState<PickableProduct[] | null>(null);
  // The profile's library, and who of it appears in THIS film (nobody by default: each film has its own cast).
  const [cast, setCast] = useState<CastMember[]>([]);
  const [castIds, setCastIds] = useState<string[]>([]);
  // Continue step by step after the draft (cast, places, pictures of every shot, then the clips).
  const [flow, setFlow] = useState(false);
  const [busy, setBusy] = useState(false);
  const [errors, setErrors] = useState<Record<string, string>>({});

  const totalSeconds = (mode === "review" || mode === "singletake" ? 1 : shots) * seconds;

  // The lengths the profile's video model takes (Kling: 3 to 15; Veo: 4, 6 or 8).
  const [pricing, setPricing] = useState<StudioPricing | null>(null);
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
    // A review needs a model whose people speak (Gemini Omni): another model goes back to the product format.
    if (mode === "review" && !modelSpeaks(model)) setMode("product");
    // A single take needs a model that cuts inside a clip.
    if (mode === "singletake" && pricingFor(pricing, model)?.multiPrompt !== true) setMode("general");
    const options = pricingFor(pricing, model)?.seconds;
    if (options && options.length > 0 && !options.includes(seconds)) {
      setSeconds(options.reduce((best, s) => (Math.abs(s - seconds) < Math.abs(best - seconds) ? s : best), options[0]));
    }
  }

  // The profile's cast (the AI is told who exists) and the products that have
  // pictures (a product video is about one of them).
  useEffect(() => {
    let cancelled = false;
    listCast(profileId)
      .then((r) => {
        if (!cancelled) setCast(r.cast);
      })
      .catch(() => {
        /* non-fatal: the note about the cast just stays hidden */
      });
    listPickableProducts()
      .then((p) => {
        if (!cancelled) setProducts(p);
      })
      .catch(() => {
        if (!cancelled) setProducts([]);
      });
    return () => {
      cancelled = true;
    };
  }, [profileId]);
  // A style reference (an example frame of the drawing style) is not a character: it is the
  // profile's look, never offered here.
  const storyCast = cast.filter((m) => m.role !== "style");
  const chosenProduct = products?.find((p) => p.id === productId);
  const modeHint = MODE_OPTIONS.find((m) => m.value === mode)?.hint ?? "";
  const needsProduct = (mode === "product" || mode === "review") && !chosenProduct;
  const review = mode === "review";
  const singleTake = mode === "singletake";
  const oneClip = review || singleTake;
  // Beats in every shot: for a model that cuts inside a clip, in the formats that are not one clip already.
  const beatsAllowed = !oneClip && pricingFor(pricing, videoModel)?.multiPrompt === true;
  const beatMax = pricingFor(pricing, videoModel)?.maxBeats ?? 4;
  // Music only in ONE clip (several shots would each get different music) and only on a model that makes sound.
  const musicAllowed = oneClip && pricingFor(pricing, videoModel)?.provider === "google";
  // A review is ONE clip: its length is the seconds below, and the shots box is hidden.
  const effShots = oneClip ? 1 : shots;
  const explainer = mode === "explainer";

  // A narrated shot is as long as its narration needs, up to the length chosen
  // here. 4 seconds holds under 40 Thai characters, too little for a sentence, so
  // switching to Explainer starts from about 8 seconds (the nearest the model takes).
  function changeMode(next: DraftMode) {
    setMode(next);
    // A single take is ONE clip: start it at the longest the model makes (the owner may shorten it).
    if (next === "singletake") setSeconds(secondsOptions[secondsOptions.length - 1] ?? seconds);
    if (!cameraTouched) setCamera(next === "review" ? "handheld" : next === "product" ? "static" : defaultCamera === "static" ? "static" : "gentle");
    if (next === "explainer" && seconds < 6) {
      const eight = secondsOptions.filter((s) => s <= 8);
      setSeconds(eight.length ? Math.max(...eight) : seconds);
    }
  }

  // The draft costs a few cents (fal bills per token), so ask first.
  function confirmDraft() {
    modal.confirm({
      title: "Draft this video?",
      content: (
        <>
          <p style={{ margin: "0 0 8px" }}>
            {review
              ? `The AI writes ONE clip of ${seconds} s as 2 to 4 timed parts, with the Thai line the person says in each. `
              : singleTake
              ? `The AI writes ONE clip of ${seconds} s told as up to ${beatMax} timed parts, with cuts between views. `
              : explainer
              ? `The AI writes the shot list and the Thai narration for ${shots} shot${shots === 1 ? "" : "s"} of up to ${seconds} s each (each shot's length follows its narration). `
              : `The AI writes the shot list for ${shots} shot${shots === 1 ? "" : "s"} of ${seconds} s (${totalSeconds} s in all). `}
            It costs a few cents at most,
            charged to your fal.ai credits; fal bills per token, so the exact cost
            is shown once it is done.
          </p>
          <p style={{ margin: 0 }}>
            It makes no pictures and no clips: you read and change the shots first.
            {flow ? " Then the step-by-step page opens; each paid step asks its price first." : ""}
          </p>
        </>
      ),
      okText: "Draft it",
      cancelText: "Cancel",
      onOk: () => draft(),
    });
  }

  async function draft() {
    setBusy(true);
    setErrors({});
    try {
      const r = await draftVideo({
        profileId,
        topic,
        source: source.trim() || undefined,
        shots: effShots,
        seconds,
        title: title.trim() || undefined,
        mode,
        productId: mode === "product" || mode === "review" ? productId : undefined,
        videoModel,
        videoAudio,
        aspect,
        camera,
        castIds,
        beatShots: beatsAllowed && beatShots ? true : undefined,
        music: musicAllowed && music ? true : undefined,
      });
      refreshCredits();
      message.success(`Drafted with ${r.model}. It cost ${formatUsd(r.costUsd)}.`);
      if (r.tightenedShots) {
        message.info(`AI เกลาบทพูดให้สั้นลงเพื่อให้พูดทันเวลา ${r.tightenedShots} ช็อต`, 6);
      }
      if (r.longLineShots) {
        message.warning(
          `บทพูด ${r.longLineShots} ช็อตยังยาวเกินเวลาของจังหวะ (AI ย่อไม่พอ) ตัดบทพูดเองในหน้าวิดีโอ`,
          8,
        );
      }
      if (r.tooLongShots) {
        message.warning(
          `บทพากย์ ${r.tooLongShots} ช็อตยาวกว่าช็อตที่ยาวที่สุด (${seconds} วินาที) ย่อบทหรือเพิ่มความยาวช็อตในหน้าวิดีโอ`,
          8,
        );
      }
      if (flow && onWorkflow) {
        // The workflow keeps the video's own format in its state for the pages that need it (a review or a single take is ONE clip).
        try {
          const created = await createWorkflow({ profileId, videoId: r.video.id, idea: topic.trim() });
          if (mode === "review" || mode === "singletake") {
            try {
              await saveWorkflowState(created.id, { v: 1, format: mode });
              created.state = { ...created.state, v: 1, format: mode };
            } catch {
              message.warning("เริ่ม workflow แล้ว แต่ตั้งรูปแบบไม่สำเร็จ ลบ workflow แล้วเริ่มใหม่", 8);
            }
          }
          onWorkflow(created);
          return;
        } catch (err) {
          message.error(`เขียนร่างแล้ว แต่เริ่ม workflow ไม่สำเร็จ: ${err instanceof Error ? err.message : "error"} (วิดีโอร่างอยู่ในรายการ Videos)`, 8);
        }
      }
      onDrafted(r.video);
    } catch (err) {
      if (err instanceof ApiError && err.fieldErrors) {
        setErrors(err.fieldErrors as Record<string, string>);
      } else {
        message.error(err instanceof Error ? err.message : "The draft failed.");
      }
    } finally {
      setBusy(false);
    }
  }

  return (
    <div>
      <Typography.Paragraph type="secondary">
        Say what the video is about. The AI writes the scene and, for each shot, what
        the starting picture shows and how the clip moves. You can write the topic in
        Thai or English; the prompts it writes are in English.
      </Typography.Paragraph>

      <Typography.Text>แบบวิดีโอ · Format</Typography.Text>
      <div style={{ marginTop: 4 }}>
        <div style={{ display: "flex", flexWrap: "wrap", gap: 8 }}>
          {(MODE_OPTIONS.filter((m) => (m.value !== "review" || modelSpeaks(videoModel)) && (m.value !== "singletake" || pricingFor(pricing, videoModel)?.multiPrompt === true)).map((m) => ({ value: m.value, label: m.label }))).map((o) => (
            <Button key={o.value} type={o.value === mode ? "primary" : "default"} onClick={() => changeMode(o.value)}>
              {o.label}
            </Button>
          ))}
        </div>
      </div>
      <Typography.Paragraph type="secondary" style={{ margin: "6px 0 16px", fontSize: 13 }}>
        {modeHint}
      </Typography.Paragraph>
      {musicAllowed && (
        <div style={{ margin: "-4px 0 16px" }}>
          <Checkbox checked={music} onChange={(e) => setMusic(e.target.checked)}>
            ใส่เพลงในคลิป · Music in the clip
          </Checkbox>
          <Typography.Text type="secondary" style={{ display: "block", fontSize: 12, marginLeft: 24 }}>
            คลิปเดียวจึงใส่เพลงได้โดยไม่มีรอยต่อ แต่เพลงจะติดอยู่ในคลิป เอาออกภายหลังไม่ได้ ไม่ติ๊ก = ไม่มีเพลง ไปใส่ในโปรแกรมตัดต่อ
          </Typography.Text>
        </div>
      )}
      {beatsAllowed && (
        <div style={{ margin: "-4px 0 16px" }}>
          <Checkbox checked={beatShots} onChange={(e) => setBeatShots(e.target.checked)}>
            แบ่งแต่ละช็อตเป็นหลายจังหวะ (ตัดภาพในคลิปเดียว)
          </Checkbox>
          <Typography.Text type="secondary" style={{ display: "block", fontSize: 12, marginLeft: 24 }}>
            ทุกช็อตเล่าเป็นจังหวะเรียงเวลา มีตัดภาพกลางคลิป รูปเริ่มต้นรูปเดียวต่อหนึ่งช็อต จึงใช้รูปน้อยลงและเสียค่าสร้างรูปน้อยลง
            (Gemini Omni, Kling 4.0)
          </Typography.Text>
        </div>
      )}

      {(mode === "product" || mode === "review") && (
        <div style={{ marginBottom: 16 }}>
          <Typography.Text>สินค้า · Product</Typography.Text>
          {products !== null && products.length === 0 ? (
            <Alert
              type="warning"
              showIcon
              style={{ marginTop: 4 }}
              title="ยังไม่มีสินค้าที่มีรูป เพิ่มรูปสินค้าที่หน้า Products ก่อน เพื่อให้คงหน้าตาจริงของสินค้า"
            />
          ) : (
            <Select
              value={productId || undefined}
              onChange={setProductId}
              loading={products === null}
              placeholder="เลือกสินค้า"
              style={{ width: "100%", marginTop: 4 }}
              options={(products ?? []).map((p) => ({
                value: p.id,
                label: `${p.name} (${p.pictures.length} รูป)`,
              }))}
            />
          )}
          {chosenProduct && (
            <Typography.Text type="secondary" style={{ display: "block", marginTop: 4, fontSize: 13 }}>
              สภาพที่มีรูป:{" "}
              {chosenProduct.pictures.map((p) => p.label || "ไม่มีชื่อสภาพ").join(", ")} AI จะเขียนช็อตให้ใช้สินค้าเฉพาะในสภาพเหล่านี้
            </Typography.Text>
          )}
          {errors.productId && (
            <Typography.Text type="danger" style={{ display: "block", marginTop: 4 }}>
              {errors.productId}
            </Typography.Text>
          )}
        </div>
      )}

      {storyCast.length > 0 && (
        <div style={{ marginBottom: 12 }}>
          <Typography.Text>ใครอยู่ในเรื่องนี้ · Who is in this film (จากคลังของช่อง):</Typography.Text>
          <div>
            <Checkbox.Group
              value={castIds}
              onChange={(v) => setCastIds(v as string[])}
              options={storyCast.map((m) => ({
                value: m.id,
                label: `${m.name} (${CAST_ROLES.find((r) => r.value === m.role)?.label.split(" · ")[0] ?? m.role})`,
              }))}
            />
          </div>
          <Typography.Text type="secondary" style={{ fontSize: 12 }}>
            ไม่ติ๊ก = เรื่องนี้ไม่มีตัวละครประจำ ที่ติ๊กจะถูกคัดลอกเข้า Cast ของเรื่องนี้ และ AI จะเขียนช็อตให้มีพวกเขาเมื่อเรื่องต้องการ
            เพิ่มหรือแก้ภายหลังได้ในหน้าเรื่อง ตอนสร้างภาพคุณยังเป็นคนติ๊กเองว่าใครอยู่ในภาพ
          </Typography.Text>
        </div>
      )}

      <Typography.Text>Topic</Typography.Text>
      <Input.TextArea
        value={topic}
        onChange={(e) => setTopic(e.target.value)}
        autoSize={{ minRows: 4, maxRows: 10 }}
        maxLength={1000}
        showCount
        status={errors.topic ? "error" : undefined}
        placeholder={
          explainer
            ? "เช่น อธิบายว่า การขาดดุลแคลอรี่คืออะไร ทำไมลดน้ำหนักได้ และข้อควรระวัง สำหรับคนที่เพิ่งเริ่มดูแลตัวเอง"
            : "e.g. A cat is startled by a plastic bag, plays with it, and ends up proud of it. Funny, quick, loops."
        }
      />
      {errors.topic && (
        <Typography.Text type="danger" style={{ display: "block", marginTop: 4 }}>
          {errors.topic}
        </Typography.Text>
      )}

      <div style={{ marginTop: 20 }}>
        <Typography.Text>เนื้อหาต้นทาง · Source material (ไม่บังคับ)</Typography.Text>
        <Typography.Text type="secondary" style={{ display: "block", fontSize: 12 }}>
          วางบทความหรือโน้ตที่คุณตรวจแล้วว่าถูกต้อง AI จะใช้ข้อเท็จจริงและตัวเลขจากข้อความนี้เท่านั้น ไม่เติมเอง
          ส่วนที่เนื้อหาไม่ครอบคลุมจะถูกตัดออก ช่วยให้ตรวจบทพากย์เทียบกับต้นทางเดียวได้ (ภาษาไหนก็ได้)
        </Typography.Text>
        <Input.TextArea
          value={source}
          onChange={(e) => setSource(e.target.value)}
          autoSize={{ minRows: 3, maxRows: 12 }}
          maxLength={8000}
          showCount
          status={errors.source ? "error" : undefined}
          placeholder="เช่น วางข้อความจากบทความหรือแนวทางโภชนาการที่เชื่อถือได้ที่นี่"
          style={{ marginTop: 4 }}
        />
        {errors.source && (
          <Typography.Text type="danger" style={{ display: "block", marginTop: 4 }}>
            {errors.source}
          </Typography.Text>
        )}
      </div>

      <div style={{ marginTop: 28 }}>
        <Typography.Text>โมเดลวิดีโอ · Video model</Typography.Text>
        <div style={{ marginTop: 4 }}>
          <VideoModelField model={videoModel} audio={videoAudio} onChange={changeModel} pricing={pricing} aspect={aspect} />
        </div>
        <div style={{ marginTop: 12 }}>
          <Typography.Text>ขนาดภาพ · Frame shape</Typography.Text>
          <div style={{ marginTop: 4 }}>
            <AspectField value={aspect} onChange={setAspect} pricing={pricing} model={videoModel} />
          </div>
          {errors.aspect && (
            <Typography.Text type="danger" style={{ display: "block", marginTop: 4 }}>
              {errors.aspect}
            </Typography.Text>
          )}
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
            <InputNumber min={1} max={12} precision={0} value={shots} onChange={(v) => setShots(typeof v === "number" ? v : 4)} />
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
        <div style={{ alignSelf: "end" }}>
          <Typography.Text type="secondary">
            {oneClip ? "one clip" : explainer ? `up to ${totalSeconds} seconds in all` : `${totalSeconds} seconds in all`}
          </Typography.Text>
        </div>
      </div>

      <div style={{ marginTop: 16 }}>
        <Typography.Text>Title (optional)</Typography.Text>
        <Input
          value={title}
          onChange={(e) => setTitle(e.target.value)}
          maxLength={120}
          status={errors.title ? "error" : undefined}
          placeholder="The AI suggests one if you leave it empty"
        />
        {errors.title && <Typography.Text type="danger">{errors.title}</Typography.Text>}
      </div>

      {onWorkflow && (
        <div style={{ marginTop: 16 }}>
          <Checkbox checked={flow} onChange={(e) => setFlow(e.target.checked)}>
            ทำต่อทีละขั้น (Workflow)
          </Checkbox>
          <Typography.Text type="secondary" style={{ display: "block", fontSize: 12, marginLeft: 24 }}>
            หลังร่างเสร็จ เปิดหน้าที่พาไปทีละขั้น: ตัวละคร → ฉาก → รูปของทุกช็อต → กดสร้างคลิป ขั้นที่เสียเงินถามราคาก่อนเสมอ ไม่ติ๊กก็ได้ แล้วเริ่มทีหลังจากหน้าวิดีโอ
          </Typography.Text>
        </div>
      )}

      <Button
        type="primary"
        style={{ marginTop: 20 }}
        loading={busy}
        disabled={topic.trim().length < 3 || needsProduct}
        onClick={confirmDraft}
      >
        {flow && onWorkflow ? "Draft and start the workflow" : "Draft the video"}
      </Button>
      {busy && (
        <Typography.Text type="secondary" style={{ marginLeft: 12 }}>
          Writing the draft… this can take up to a minute.
        </Typography.Text>
      )}
    </div>
  );
}
