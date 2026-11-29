"use client";

import { Select, Switch, Typography } from "antd";
import { formatUsd } from "@/lib/format";
import { perSecondUsd, pricingFor, VIDEO_MODEL_OPTIONS, type StudioPricing } from "@/lib/types";

/**
 * Picks the video model and whether clips have sound, for ONE video. The profile's own
 * setting is only what this starts at; each video keeps what was chosen here. Used by
 * New video, Draft with AI and the video's own page.
 */
export default function VideoModelField({
  model,
  audio,
  onChange,
  pricing,
  disabled,
}: {
  model: string;
  audio: boolean;
  onChange: (model: string, audio: boolean) => void;
  /** When given, the price per second of the chosen model is shown. */
  pricing?: StudioPricing | null;
  disabled?: boolean;
}) {
  const per = perSecondUsd(pricingFor(pricing ?? null, model), audio);
  return (
    <div>
      <div style={{ display: "flex", gap: 16, flexWrap: "wrap", alignItems: "center" }}>
        <Select
          aria-label="Video model"
          style={{ minWidth: 220 }}
          value={model}
          options={VIDEO_MODEL_OPTIONS}
          disabled={disabled}
          onChange={(m) => onChange(m, audio)}
        />
        <label style={{ display: "inline-flex", gap: 8, alignItems: "center" }}>
          <Switch
            size="small"
            checked={audio}
            disabled={disabled}
            onChange={(a) => onChange(model, a)}
          />
          <span>เสียงในคลิป · Sound</span>
        </label>
      </div>
      <Typography.Text type="secondary" style={{ display: "block", fontSize: 12, marginTop: 4 }}>
        {per !== undefined ? `≈ ${formatUsd(per)} ต่อวินาที${audio ? " (มีเสียง)" : " (เงียบ)"} · ` : ""}
        คลิปที่เคยสร้างแล้วไม่เปลี่ยน ช็อตที่สร้างหลังจากนี้ใช้ค่านี้ Veo รับความยาว 4, 6 หรือ 8 วินาทีเท่านั้น
      </Typography.Text>
    </div>
  );
}
