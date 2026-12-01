"use client";

import { useState } from "react";
import { App, Checkbox, Segmented, Space, Typography } from "antd";
import { setShotCast } from "@/lib/api";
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
  onChanged,
}: {
  videoId: string;
  shot: Shot;
  cast: CastMember[];
  disabled?: boolean;
  onChanged: (shot: Shot) => void;
}) {
  const { message } = App.useApp();
  const [saving, setSaving] = useState(false);
  const members = cast.filter((m) => m.role !== "style");
  if (members.length === 0) return null;
  const custom = shot.castIds !== null;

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
    </Space>
  );
}
