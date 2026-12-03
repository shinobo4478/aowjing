"use client";

import { useState } from "react";
import { Alert, Button, Form, Input, Select, Switch, Typography } from "antd";
import { ApiError } from "@/lib/api";
import CoverField, { NO_COVER_CHANGE, type CoverChange } from "./CoverField";
import NarratorField from "./NarratorField";
import {
  DEFAULT_VIDEO_MODEL,
  DEFAULT_VIDEO_STYLE,
  PROVIDER_OPTIONS,
  firstVideoModelFor,
  makesVideo,
  modelSpeaks,
  videoModelsFor,
  VIDEO_STYLE_OPTIONS,
  type ProfileInput,
} from "@/lib/types";

interface Props {
  initial?: ProfileInput;
  /** The stored cover picture of the profile being edited ("" or left out = none). */
  coverImageId?: string;
  submitLabel: string;
  /** `cover` is what the owner did with the cover picture: the caller applies it after
   *  the profile is saved (it is a separate call). */
  onSubmit: (input: ProfileInput, cover: CoverChange) => Promise<void>;
}

const EMPTY: ProfileInput = {
  name: "",
  niche: "",
  description: "",
  provider: "text",
  videoStyle: DEFAULT_VIDEO_STYLE,
  videoModel: DEFAULT_VIDEO_MODEL,
  videoAudio: false,
  lookNotes: "",
  narratorVoice: "",
  defaultFormat: "general",
  defaultCamera: "gentle",
  storyTone: "",
  storyPacing: "",
  pictureText: false,
};

export default function ProfileForm({ initial, coverImageId = "", submitLabel, onSubmit }: Props) {
  const [form] = Form.useForm<ProfileInput>();
  const [cover, setCover] = useState<CoverChange>(NO_COVER_CHANGE);
  const [formError, setFormError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  async function handleFinish(values: ProfileInput) {
    setBusy(true);
    setFormError(null);
    try {
      await onSubmit({
        name: values.name.trim(),
        niche: values.niche.trim(),
        description: (values.description ?? "").trim(),
        provider: values.provider,
        // The style field is only on screen for fal profiles, and onFinish
        // leaves out fields that are not on screen; read the stored value so a
        // text profile keeps (and sends) its style.
        videoStyle: form.getFieldValue("videoStyle") ?? DEFAULT_VIDEO_STYLE,
        videoModel: form.getFieldValue("videoModel") ?? DEFAULT_VIDEO_MODEL,
        videoAudio: !!form.getFieldValue("videoAudio"),
        lookNotes: String(form.getFieldValue("lookNotes") ?? "").trim(),
        narratorVoice: String(form.getFieldValue("narratorVoice") ?? "").trim(),
        defaultFormat: String(form.getFieldValue("defaultFormat") ?? "general"),
        defaultCamera: String(form.getFieldValue("defaultCamera") ?? "gentle"),
        storyTone: String(form.getFieldValue("storyTone") ?? "").trim(),
        storyPacing: String(form.getFieldValue("storyPacing") ?? "").trim(),
        pictureText: !!form.getFieldValue("pictureText"),
      }, cover);
    } catch (err) {
      if (err instanceof ApiError && err.fieldErrors) {
        form.setFields(
          Object.entries(err.fieldErrors).map(([name, message]) => ({
            name: name as keyof ProfileInput,
            errors: [message as string],
          })),
        );
      } else {
        setFormError(err instanceof Error ? err.message : "Something went wrong.");
      }
    } finally {
      setBusy(false);
    }
  }

  return (
    <Form
      form={form}
      layout="vertical"
      requiredMark="optional"
      initialValues={initial ?? EMPTY}
      onFinish={handleFinish}
    >
      {formError && (
        <Form.Item>
          <Alert type="error" showIcon title={formError} />
        </Form.Item>
      )}

      <Form.Item
        label="Name"
        name="name"
        rules={[
          { required: true, message: "Name is required." },
          { min: 2, message: "Name must be at least 2 characters." },
          { max: 80, message: "Name must be 80 characters or fewer." },
        ]}
      >
        <Input placeholder="Retro Arcade Vault" />
      </Form.Item>

      <Form.Item
        label="Niche"
        name="niche"
        rules={[
          { required: true, message: "Niche is required." },
          { min: 2, message: "Niche must be at least 2 characters." },
        ]}
      >
        <Input placeholder="retro gaming history" />
      </Form.Item>

      <Form.Item
        label="Description"
        name="description"
        rules={[{ max: 600, message: "Description must be 600 characters or fewer." }]}
      >
        <Input.TextArea
          rows={4}
          placeholder="Audience, do and don't, anything else about the channel… (tone and pacing have their own boxes below)"
        />
      </Form.Item>

      <CoverField coverImageId={coverImageId} onChange={setCover} />

      <Form.Item
        label="Generator"
        name="provider"
        rules={[{ required: true, message: "Pick a generator." }]}
        extra="What this profile generates with by default."
      >
        <Select
          options={PROVIDER_OPTIONS}
          onChange={(p) => {
            // The video model follows the generator: it starts on that generator's first model.
            if (makesVideo(p)) form.setFieldValue("videoModel", firstVideoModelFor(p));
          }}
        />
      </Form.Item>

      {/* Only a profile whose generator makes video has a video style. */}
      <Form.Item noStyle dependencies={["provider"]}>
        {({ getFieldValue }) =>
          makesVideo(getFieldValue("provider")) ? (
            <Form.Item
              label="Video style"
              name="videoStyle"
              rules={[{ required: true, message: "Pick a video style." }]}
              extra="How this profile's clips look. The style decides the wording added to prompts; the video model is chosen below."
            >
              <Select options={VIDEO_STYLE_OPTIONS} />
            </Form.Item>
          ) : null
        }
      </Form.Item>

      <Form.Item noStyle dependencies={["provider"]}>
        {({ getFieldValue }) =>
          makesVideo(getFieldValue("provider")) ? (
            <Form.Item
              label="Look notes (optional)"
              name="lookNotes"
              rules={[{ max: 1200, message: "Look notes must be 1200 characters or fewer." }]}
              extra="This profile's OWN look, written in English: outline weight, colours (names or hex codes), how things are drawn. Added to every picture prompt of this profile, on top of the style above. Every profile can look different. A picture of the look (the style frame) holds it better than words."
            >
              <Input.TextArea
                rows={4}
                placeholder="e.g. thick black outlines, warm pastel palette (peach #FFB88C, mint #A8E6CF, butter yellow #FFE29A), rounded friendly shapes, paper-cut feel"
              />
            </Form.Item>
          ) : null
        }
      </Form.Item>

      <Form.Item noStyle dependencies={["provider"]}>
        {({ getFieldValue }) =>
          makesVideo(getFieldValue("provider")) ? (
            <Form.Item
              label="ตัวอักษรในภาพ · Text in pictures"
              name="pictureText"
              valuePropName="checked"
              extra="เปิด: AI ใส่ข้อความสั้นๆ ในภาพได้เมื่อช่วยให้เข้าใจ เช่น ป้ายชื่อ ตัวเลข หัวข้อ (ภาษาไทยได้) โดยเขียนคำที่ต้องการไว้ในเครื่องหมายคำพูดในพรอมต์ภาพ เช่น the text &quot;โลก&quot; above it · ปิด: ไม่มีตัวอักษรในภาพเลย (ใส่ซับในแอปตัดต่อ) · โมเดลภาพสะกดภาษาไทยผิดได้ ควรดูก่อนใช้"
            >
              <Switch checkedChildren="On" unCheckedChildren="Off" />
            </Form.Item>
          ) : null
        }
      </Form.Item>

      <Form.Item noStyle dependencies={["provider"]}>
        {({ getFieldValue }) =>
          makesVideo(getFieldValue("provider")) ? (
            <>
              <Form.Item
                label="โทนการเล่าเรื่อง · Story tone (optional)"
                name="storyTone"
                rules={[{ max: 1000, message: "Must be 1000 characters or fewer." }]}
                extra="น้ำเสียงของช่อง: พูดกับผู้ชมแบบไหน (เป็นกันเอง จริงจัง ขี้เล่น ประชด) ใช้คำแบบไหน ตลกแค่ไหน AI ใช้ตอน Draft, แก้ช็อต และตรวจ เพื่อให้ทุกเรื่องฟังเป็นช่องเดียวกัน เขียนเป็นภาษาไทยได้"
              >
                <Input.TextArea
                  rows={3}
                  placeholder="เช่น เป็นกันเอง พูดกับผู้ชมเหมือนเพื่อนสนิท ขี้เล่น ประชดเบาๆ ไม่ใช้ศัพท์ยาก ลงท้ายด้วย “ค่ะ” เสมอ ไม่ขู่ ไม่สั่ง"
                />
              </Form.Item>
              <Form.Item
                label="จังหวะการเล่า · Story pacing (optional)"
                name="storyPacing"
                rules={[{ max: 1000, message: "Must be 1000 characters or fewer." }]}
                extra="ความเร็วและจังหวะ: ฮุคเข้าเร็วแค่ไหน ช็อตหนึ่งมีกี่ไอเดีย ประโยคสั้นหรือยาว จุดพีคและตอนจบอยู่ตรงไหน AI ไม่ทำเกินความยาวหรือข้อจำกัดของโมเดลที่ตั้งไว้"
              >
                <Input.TextArea
                  rows={3}
                  placeholder="เช่น ฮุคเป็นคำถามภายใน 3 วินาทีแรก หนึ่งช็อตหนึ่งไอเดีย ประโยคสั้นไม่เกินสองท่อน พีคตอนกลางเรื่อง ปิดด้วยประโยคสรุปเดียวแล้วชวนติดตาม"
                />
              </Form.Item>
            </>
          ) : null
        }
      </Form.Item>

      <Form.Item noStyle dependencies={["provider"]}>
        {({ getFieldValue }) =>
          makesVideo(getFieldValue("provider")) ? (
            <Form.Item
              label="กล้อง · Camera"
              name="defaultCamera"
              extra="ค่าเริ่มต้นของวิดีโอใหม่ของช่องนี้: ขยับเบาๆ (ซูมเข้าช้าๆ ในช็อตส่วนใหญ่) หรือนิ่ง (เหมาะกับคลิปสินค้า) แต่ละวิดีโอเลือกเองได้"
            >
              <Select
                options={[
                  { value: "gentle", label: "ขยับเบาๆ · Gentle" },
                  { value: "static", label: "นิ่ง · Static (เช่น คลิปสินค้า)" },
                ]}
              />
            </Form.Item>
          ) : null
        }
      </Form.Item>

      <Form.Item noStyle dependencies={["provider"]}>
        {({ getFieldValue }) =>
          makesVideo(getFieldValue("provider")) ? (
            <Form.Item
              label="งานหลักของช่อง · Main format"
              name="defaultFormat"
              extra="ช่องนี้ส่วนใหญ่ทำคลิปแบบไหน: กล่อง Draft และ Workflow จะเริ่มที่แบบนี้ให้ (แต่ละเรื่องเลือกเปลี่ยนเองได้ และตัวละครเลือกต่อเรื่อง ไม่ผูกกับช่อง)"
            >
              <Select
                options={[
                  { value: "general", label: "ทั่วไป · General" },
                  { value: "film", label: "หนังสั้น · Film (ตลกเสียดสี เล่าด้วยภาพ)" },
                  { value: "product", label: "สินค้า · Product (เช่น Shopee Affiliate)" },
                  { value: "explainer", label: "ให้ความรู้ · Explainer (มีคนพากย์)" },
                  { value: "review", label: "รีวิว · Review (คนพูดในคลิปเดียว, Gemini Omni)" },
                ]}
              />
            </Form.Item>
          ) : null
        }
      </Form.Item>

      <Form.Item noStyle dependencies={["provider"]}>
        {({ getFieldValue }) =>
          makesVideo(getFieldValue("provider")) ? (
            <>
              <Form.Item
                label="Default video model"
                name="videoModel"
                rules={[{ required: true, message: "Pick a video model." }]}
                extra="The model a new video of this profile starts with (and clips made from a template use). Each video chooses its own when it is made and keeps it, so changing this does not touch videos already made. Models differ in price, in the clip lengths they take (Veo: 4, 6 or 8 seconds) and in how realistic they look."
              >
                <Select options={videoModelsFor(getFieldValue("provider"))} />
              </Form.Item>
              {!modelSpeaks(getFieldValue("videoModel")) && (
              <>
              <Form.Item
                label="เสียงพากย์ · Narrator voice (optional)"
                name="narratorVoice"
                extra="เสียงที่พูดบทพากย์ของช็อตทุกช็อตของ Profile นี้ เปลี่ยนได้ตลอดเวลา ช็อตที่สร้างเสียงไปแล้วยังใช้เสียงเดิมจนกว่าจะสร้างใหม่ ฟังและเลือกเสียงได้ที่ Settings → Thai voice samples เสียงมาตรฐานของ ElevenLabs จะหมดอายุ 31 ธ.ค. 2026"
              >
                <NarratorField />
              </Form.Item>
              <Form.Item
                label="Default sound"
                name="videoAudio"
                valuePropName="checked"
                extra="Whether a new video's clips ask the model for sound too (each video can change it). Off by default: narration is added separately, and clips with sound cost more."
              >
                <Switch checkedChildren="On" unCheckedChildren="Off" />
              </Form.Item>
              </>
              )}
              {modelSpeaks(getFieldValue("videoModel")) && (
                <Typography.Paragraph type="secondary" style={{ fontSize: 12 }}>
                  โมเดลนี้ให้คนในคลิปพูดบทเอง (เสียงปิดไม่ได้) จึงไม่มีเสียงพากย์แยกหรือสวิตช์เสียง บทพูดเขียนที่จังหวะของแต่ละช็อต
                </Typography.Paragraph>
              )}
            </>
          ) : null
        }
      </Form.Item>

      <Form.Item style={{ marginBottom: 0 }}>
        <Button type="primary" htmlType="submit" loading={busy}>
          {submitLabel}
        </Button>
      </Form.Item>
    </Form>
  );
}
