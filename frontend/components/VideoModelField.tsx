"use client";

import { Select, Switch, Typography } from "antd";
import { formatUsd } from "@/lib/format";
import { modelTakesAspect, perSecondUsd, pricingFor, providerOfModel, videoModelsFor, type StudioPricing } from "@/lib/types";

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
  aspect,
}: {
  model: string;
  audio: boolean;
  onChange: (model: string, audio: boolean) => void;
  /** When given, the price per second of the chosen model is shown. */
  pricing?: StudioPricing | null;
  disabled?: boolean;
  /** The video's frame shape: a model that cannot make it (Veo: only 9:16 and 16:9) is not selectable. */
  aspect?: string;
}) {
  const info = pricingFor(pricing ?? null, model);
  // A model that always makes sound (Kling 4.0): the switch is on and locked, the price is the same.
  const soundFixed = info?.soundFixedOn === true;
  const soundOn = soundFixed ? true : audio;
  const per = perSecondUsd(info, soundOn);
  return (
    <div>
      <div style={{ display: "flex", gap: 16, flexWrap: "wrap", alignItems: "center" }}>
        <Select
          aria-label="Video model"
          style={{ minWidth: 220 }}
          value={model}
          options={videoModelsFor(providerOfModel(model)).map((o) => ({
            ...o,
            disabled: aspect !== undefined && !modelTakesAspect(pricingFor(pricing ?? null, o.value), aspect),
          }))}
          disabled={disabled}
          onChange={(m) => {
            // Moving to a model whose sound cannot be switched off sets it on (that is the truth and the
            // price), moving away from one sets it back off (the default).
            const to = pricingFor(pricing ?? null, m);
            const from = pricingFor(pricing ?? null, model);
            onChange(m, to?.soundFixedOn ? true : from?.soundFixedOn ? false : audio);
          }}
        />
        <label style={{ display: "inline-flex", gap: 8, alignItems: "center" }}>
          <Switch
            size="small"
            checked={soundOn}
            disabled={disabled || soundFixed}
            onChange={(a) => onChange(model, a)}
          />
          <span>เสียงในคลิป · Sound</span>
        </label>
      </div>
      <Typography.Text type="secondary" style={{ display: "block", fontSize: 12, marginTop: 4 }}>
        {per !== undefined ? `≈ ${formatUsd(per)} ต่อวินาที${soundFixed ? "" : soundOn ? " (มีเสียง)" : " (เงียบ)"}${info?.resolution ? ` · ${info.resolution}` : ""} · ` : ""}
        {soundFixed ? "โมเดลนี้มีเสียงติดมาเสมอ ปิดไม่ได้ (ปิดเสียงเองตอนตัดต่อ) · " : ""}
        คลิปที่เคยสร้างแล้วไม่เปลี่ยน ช็อตที่สร้างหลังจากนี้ใช้ค่านี้ Veo รับความยาว 4, 6 หรือ 8 วินาทีเท่านั้น
      </Typography.Text>
    </div>
  );
}
