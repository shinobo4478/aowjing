"use client";

import { useState } from "react";
import { App, Button, Typography } from "antd";
import { keepClip } from "@/lib/api";

/** One line about a clip's stored copy: kept until a date (with a renew button) or expired.
 *  Nothing is shown for a clip that was never stored. */
export default function StoredNote({
  generationId,
  storedUntil,
  storedExpired,
}: {
  generationId: string;
  storedUntil: string;
  storedExpired: boolean;
}) {
  const { message } = App.useApp();
  const [until, setUntil] = useState(storedUntil);
  const [busy, setBusy] = useState(false);

  if (!storedUntil) return null;

  async function renew() {
    setBusy(true);
    try {
      const r = await keepClip(generationId);
      setUntil(r.storedUntil);
      message.success("เก็บคลิปนี้ต่ออีกแล้ว");
    } catch (err) {
      message.error(err instanceof Error ? err.message : "ต่ออายุไม่สำเร็จ");
    } finally {
      setBusy(false);
    }
  }

  if (storedExpired && until === storedUntil) {
    return (
      <Typography.Text type="secondary" style={{ fontSize: 12, display: "block" }}>
        ไฟล์ที่เก็บไว้หมดอายุแล้ว (ใช้ลิงก์ของ fal ได้ถ้ายังไม่ตาย)
      </Typography.Text>
    );
  }
  return (
    <Typography.Text type="secondary" style={{ fontSize: 12, display: "block" }}>
      เก็บไฟล์ไว้ถึง {new Date(until).toLocaleDateString("th-TH", { day: "numeric", month: "short", year: "numeric" })}
      <Button size="small" type="link" loading={busy} onClick={() => void renew()} style={{ padding: "0 0 0 6px" }}>
        ต่ออายุ
      </Button>
    </Typography.Text>
  );
}
