"use client";

import { Segmented, Typography } from "antd";

/** How the camera behaves in a video's clips. Mirrors studio.CameraGentle / CameraStatic / CameraHandheld. */
export type CameraMotion = "gentle" | "static" | "handheld";

export const CAMERA_OPTIONS: { value: CameraMotion; label: string; hint: string }[] = [
  {
    value: "gentle",
    label: "ขยับเบาๆ · Gentle",
    hint: "ช็อตส่วนใหญ่ได้กล้องซูมเข้าช้าๆ เล็กน้อย (ประมาณสองในสามของช็อต) ช็อตที่ต่อกันด้วยภาพจบ ช็อตภาพกว้าง และช็อตสั้นยังนิ่ง เหมาะกับคลิปเด็ก หนังสั้น และคลิปให้ความรู้",
  },
  {
    value: "static",
    label: "นิ่ง · Static",
    hint: "ทุกช็อตกล้องนิ่ง ไม่ซูม เหมาะกับคลิปสินค้าที่ต้องแสดงสินค้าตรงตามจริงและไม่ให้โมเดลแต่งภาพเพิ่ม",
  },
  {
    value: "handheld",
    label: "ถือมือ · Handheld",
    hint: "ดูเหมือนคลิปที่คนถือมือถือถ่ายเอง สั่นเล็กน้อยตามธรรมชาติ เหมาะกับรีวิวสไตล์ UGC / เซลฟี่ ทุกช็อตเขียนกล้องแบบเดียวกันและไม่มีการเปิดมุมใหม่",
  },
];

/**
 * Chooses how the camera behaves in the clips of a video. It only decides what the script helper writes as
 * each shot's camera sentence (Draft, "ให้ AI แก้ช็อตนี้", the reviewer), so changing it later does not touch
 * shots already written.
 */
export default function CameraField({
  value,
  onChange,
  disabled,
}: {
  value: string;
  onChange: (camera: CameraMotion) => void;
  disabled?: boolean;
}) {
  const hint = CAMERA_OPTIONS.find((o) => o.value === value)?.hint;
  return (
    <div>
      <Segmented<CameraMotion>
        aria-label="Camera movement"
        value={value === "static" || value === "handheld" ? value : "gentle"}
        disabled={disabled}
        onChange={onChange}
        options={CAMERA_OPTIONS.map((o) => ({ value: o.value, label: o.label }))}
      />
      {hint && (
        <Typography.Text type="secondary" style={{ display: "block", fontSize: 12, marginTop: 4 }}>
          {hint}
        </Typography.Text>
      )}
    </div>
  );
}
