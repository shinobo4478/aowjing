"use client";

import { Segmented, Typography } from "antd";
import { modelTakesAspect, pricingFor, type StudioPricing } from "@/lib/types";

/** The shapes to offer when the list from the server has not loaded yet. */
const FALLBACK = [
  { key: "9:16", label: "9:16", w: 9, h: 16 },
  { key: "16:9", label: "16:9", w: 16, h: 9 },
  { key: "1:1", label: "1:1", w: 1, h: 1 },
  { key: "3:4", label: "3:4", w: 3, h: 4 },
  { key: "4:3", label: "4:3", w: 4, h: 3 },
];

/** A small rectangle of the shape, so the choice can be seen. */
function Shape({ w, h }: { w: number; h: number }) {
  const long = 16;
  const k = long / Math.max(w, h);
  return (
    <span
      aria-hidden
      style={{
        display: "inline-block",
        width: Math.round(w * k),
        height: Math.round(h * k),
        border: "1.5px solid currentColor",
        borderRadius: 2,
        marginRight: 6,
        verticalAlign: "middle",
      }}
    />
  );
}

/**
 * Chooses the frame shape of a video: made once, when the video is made, and applied to its pictures (cut to exactly
 * the shape) and to the clips of the models that can be told one; the others follow the picture. A shape the chosen
 * video model cannot make (Veo: only 9:16 and 16:9) is shown but not selectable.
 */
export default function AspectField({
  value,
  onChange,
  pricing,
  model,
  disabled,
}: {
  value: string;
  onChange: (aspect: string) => void;
  pricing?: StudioPricing | null;
  /** The video model chosen: its shapes limit the choice. */
  model?: string;
  disabled?: boolean;
}) {
  const list = pricing?.aspects?.length ? pricing.aspects : FALLBACK;
  const info = model ? pricingFor(pricing ?? null, model) : undefined;
  const label = list.find((a) => a.key === value)?.label ?? value;
  return (
    <div>
      <Segmented<string>
        aria-label="Frame shape"
        value={value}
        disabled={disabled}
        onChange={onChange}
        options={list.map((a) => ({
          value: a.key,
          disabled: !modelTakesAspect(info, a.key),
          label: (
            <span>
              <Shape w={a.w} h={a.h} />
              {a.key}
            </span>
          ),
        }))}
      />
      <Typography.Text type="secondary" style={{ display: "block", fontSize: 12, marginTop: 4 }}>
        {label} · รูปทุกรูปของวิดีโอนี้ถูกตัดให้ได้สัดส่วนนี้เป๊ะ และคลิปของโมเดลที่ตั้งสัดส่วนได้ (Veo, Seedance)
        ก็ทำตามนี้ ส่วนโมเดลอื่นตามรูป{info && !modelTakesAspect(info, value) ? " · โมเดลนี้ทำสัดส่วนนี้ไม่ได้" : ""}
      </Typography.Text>
    </div>
  );
}
