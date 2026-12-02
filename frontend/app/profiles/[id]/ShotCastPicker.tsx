"use client";

import { useState } from "react";
import { App, Checkbox, Segmented, Space, Typography } from "antd";
import { setShotCast, setShotClipRefs } from "@/lib/api";
import type { CastMember, Shot } from "@/lib/types";

/**
 * "Who is in this shot": for a model that is given the characters' reference pictures (Gemini Omni), only
 * the ticked members' pictures go with the clip, so someone who is not in the shot is never drawn into it.
 * "ทุกคน" (the default, null on the server) sends the whole cast of the video. Saved at once; it does not
 * touch the shot's OK.
 */
export default function ShotCastPicker({
  videoId,
  shot,
  cast,
  disabled,
  clipRefsEnabled,
  onChanged,
}: {
  videoId: string;
  shot: Shot;
  cast: CastMember[];
  disabled?: boolean;
  /** The video's model sends reference pictures with a clip (Gemini Omni): show the choice of what the clip is given. */
  clipRefsEnabled?: boolean;
  onChanged: (shot: Shot) => void;
}) {
  const { message } = App.useApp();
  const [saving, setSaving] = useState(false);
  const members = cast.filter((m) => m.role !== "style");
  if (members.length === 0) return null;
  const custom = shot.castIds !== null;

  async function saveClipRefs(mode: "auto" | "frame" | "refs" | "task" | "refonly") {
    setSaving(true);
    try {
      onChanged(await setShotClipRefs(videoId, shot.id, mode));
    } catch (err) {
      message.error(err instanceof Error ? err.message : "Failed to save the choice.");
    } finally {
      setSaving(false);
    }
  }

  async function save(ids: string[] | null) {
    setSaving(true);
    try {
      onChanged(await setShotCast(videoId, shot.id, ids));
    } catch (err) {
      message.error(err instanceof Error ? err.message : "Failed to save who is in the shot.");
    } finally {
      setSaving(false);
    }
  }

  return (
    <Space size={8} wrap style={{ marginBottom: 4 }}>
      <Typography.Text type="secondary" style={{ fontSize: 12 }}>
        ใครอยู่ในช็อต {shot.position}
      </Typography.Text>
      <Segmented
        size="small"
        value={custom ? "pick" : "all"}
        disabled={disabled || saving}
        options={[
          { value: "all", label: "อัตโนมัติ" },
          { value: "pick", label: "เลือกเอง" },
        ]}
        onChange={(v) => void save(v === "all" ? null : members.map((m) => m.id))}
      />
      {custom && (
        <Checkbox.Group
          disabled={disabled || saving}
          value={shot.castIds ?? []}
          options={members.map((m) => ({ value: m.id, label: m.name }))}
          onChange={(ids) => void save(ids as string[])}
        />
      )}
      {custom && (shot.castIds ?? []).length === 0 && (
        <Typography.Text type="secondary" style={{ fontSize: 12 }}>
          ไม่มีใครในช็อตนี้ (ไม่ส่งรูปตัวละคร)
        </Typography.Text>
      )}
      {clipRefsEnabled && (
        <div style={{ flexBasis: "100%" }}>
          <Space size={8} wrap>
            <Typography.Text type="secondary" style={{ fontSize: 12 }}>
              รูปที่ส่งให้ตอนสร้างคลิป
            </Typography.Text>
            <Segmented
              size="small"
              value={shot.clipRefs ?? "auto"}
              disabled={disabled || saving}
              options={[
                { value: "auto", label: "อัตโนมัติ" },
                { value: "frame", label: "รูปที่เจนเอง (เฟรมแรกอย่างเดียว)" },
                { value: "refs", label: "รูปอ้างอิง (ไม่เกิน 10 วินาที)" },
                { value: "task", label: "ทดลอง: บังคับโหมดรูปอ้างอิง" },
                { value: "refonly", label: "ทดลอง: รูปอ้างอิงล้วน (ไม่ส่งเฟรมแรก)" },
              ]}
              onChange={(v) => void saveClipRefs(v as "auto" | "frame" | "refs" | "task" | "refonly")}
            />
          </Space>
          <Typography.Text type="secondary" style={{ display: "block", fontSize: 12, marginTop: 2 }}>
            Gemini ไม่รับรูปอ้างอิงถ้าคลิปยาวเกิน 10 วินาที: อัตโนมัติ = ส่งรูปอ้างอิงเมื่อคลิปไม่เกิน 10 วินาที นอกนั้นส่งเฟรมแรกอย่างเดียว (ยาน/ตัวละครที่อยู่ในรูปเริ่มต้นแล้วจะยังอยู่) · ตัวเลือกทดลอง: ส่งรูปอ้างอิงพร้อมสั่ง Google ให้ใช้โหมด reference_to_video ได้ทุกความยาว ผลลองแล้ว: เฟรมแรกไม่ถูกล็อกและพื้นหลังรูป caster รั่ว · ตัวเลือกรูปอ้างอิงล้วน ไม่ส่งเฟรมแรกเลย ให้ตัวละครมาจากรูป caster อย่างเดียว ฉากเปิดบอกด้วยข้อความ (ต้องมีตัวละครในช็อตอย่างน้อยหนึ่งตัว)
          </Typography.Text>
        </div>
      )}
    </Space>
  );
}
