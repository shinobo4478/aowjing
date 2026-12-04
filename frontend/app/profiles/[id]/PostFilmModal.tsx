"use client";

import { useEffect, useState } from "react";
import Link from "next/link";
import { App, Button, Checkbox, Form, Input, Modal, Select, Spin, Typography } from "antd";
import { getCodeFilmPostDraft, listYouTubeAccounts, publishCodeFilm } from "@/lib/api";
import type { CodeFilm, CodeFilmVersion, YouTubeAccount, YouTubePrivacy } from "@/lib/types";
import { mobileModal } from "@/lib/ui";

interface Values {
  channelId: string;
  title: string;
  description: string;
  privacy: YouTubePrivacy;
  synthetic: boolean;
}

/** YouTube's description limit is 5000 BYTES (a Thai letter takes 3). */
const MAX_DESCRIPTION_BYTES = 5000;
const bytes = (s: string) => new TextEncoder().encode(s).length;

/** Posts one version of a code film to a YouTube channel of the profile. */
export default function PostFilmModal({
  open,
  profileId,
  film,
  version,
  onClose,
  onPosted,
}: {
  open: boolean;
  profileId: string;
  film: CodeFilm;
  version: CodeFilmVersion;
  onClose: () => void;
  onPosted: () => void;
}) {
  return (
    <Modal title={`โพสต์ขึ้น YouTube · v${version.number}`} open={open} onCancel={onClose} footer={null} destroyOnHidden {...mobileModal}>
      {open && <PostForm profileId={profileId} film={film} version={version} onClose={onClose} onPosted={onPosted} />}
    </Modal>
  );
}

function PostForm({
  profileId,
  film,
  version,
  onClose,
  onPosted,
}: {
  profileId: string;
  film: CodeFilm;
  version: CodeFilmVersion;
  onClose: () => void;
  onPosted: () => void;
}) {
  const { message, modal } = App.useApp();
  const [form] = Form.useForm<Values>();
  const [accounts, setAccounts] = useState<YouTubeAccount[] | null>(null);
  const [configured, setConfigured] = useState(true);
  const [initial, setInitial] = useState<Values | null>(null);
  const [busy, setBusy] = useState(false);
  const description = Form.useWatch("description", form) ?? "";

  useEffect(() => {
    let cancelled = false;
    Promise.all([listYouTubeAccounts(profileId), getCodeFilmPostDraft(film.id, version.id)])
      .then(([acc, draft]) => {
        if (cancelled) return;
        setAccounts(acc.accounts);
        setConfigured(acc.configured);
        setInitial({
          channelId: acc.accounts[0]?.channelId ?? "",
          title: draft.title,
          description: draft.description,
          privacy: "private",
          synthetic: draft.synthetic,
        });
      })
      .catch((err) => {
        if (!cancelled) message.error(err instanceof Error ? err.message : "Failed to prepare the post.");
      });
    return () => {
      cancelled = true;
    };
  }, [profileId, film.id, version.id, message]);

  if (!accounts || !initial) {
    return (
      <div style={{ padding: 32, textAlign: "center" }}>
        <Spin />
      </div>
    );
  }
  if (!configured || accounts.length === 0) {
    return (
      <Typography.Paragraph>
        {configured
          ? "Profile นี้ยังไม่มีช่องที่เชื่อม YouTube ไว้: "
          : "เซิร์ฟเวอร์ยังไม่ได้ตั้งค่า YouTube (OAuth client): "}
        <Link href={`/profiles/${profileId}?tab=channels`}>ไปที่ Channels</Link> เพื่อเชื่อมช่องก่อน
      </Typography.Paragraph>
    );
  }

  async function onFinish(v: Values) {
    setBusy(true);
    try {
      const r = await publishCodeFilm({
        filmId: film.id,
        versionId: version.id,
        channelId: v.channelId,
        title: v.title.trim(),
        description: v.description,
        privacy: v.privacy,
        synthetic: v.synthetic,
      });
      onPosted();
      onClose();
      modal.success({
        title: "อัปโหลดขึ้น YouTube แล้ว",
        content: (
          <a href={r.url} target="_blank" rel="noreferrer">
            {r.url}
          </a>
        ),
      });
    } catch (err) {
      message.error(err instanceof Error ? err.message : "Upload failed.");
    } finally {
      setBusy(false);
    }
  }

  const over = bytes(description) > MAX_DESCRIPTION_BYTES;

  return (
    <Form form={form} layout="vertical" requiredMark={false} initialValues={initial} onFinish={onFinish}>
      <Form.Item label="ช่อง" name="channelId" rules={[{ required: true }]}>
        <Select
          options={accounts.map((a) => ({ value: a.channelId, label: a.youtubeTitle || "Connected channel" }))}
        />
      </Form.Item>
      <Form.Item
        label="ชื่อวิดีโอ"
        name="title"
        rules={[
          { required: true, message: "ต้องมีชื่อ" },
          { max: 100, message: "ไม่เกิน 100 ตัวอักษร" },
          { pattern: /^[^<>]*$/, message: "YouTube ไม่รับ < หรือ >" },
        ]}
      >
        <Input maxLength={100} showCount />
      </Form.Item>
      <Form.Item
        label="คำอธิบาย"
        name="description"
        extra={
          <span style={{ color: over ? "#d4380d" : undefined }}>
            {bytes(description)} / {MAX_DESCRIPTION_BYTES} ไบต์ (อักษรไทยใช้ 3 ไบต์) · ร่างจาก logline, ลิงก์ใน FACTS และ CREDITS
            (ตัดบรรทัดที่มี path ในเครื่องออกแล้ว) แก้ได้ก่อนโพสต์
          </span>
        }
        rules={[{ pattern: /^[^<>]*$/, message: "YouTube ไม่รับ < หรือ >" }]}
      >
        <Input.TextArea rows={10} />
      </Form.Item>
      <Form.Item label="การมองเห็น" name="privacy">
        <Select
          options={[
            { value: "private", label: "Private" },
            { value: "unlisted", label: "Unlisted" },
            { value: "public", label: "Public" },
          ]}
        />
      </Form.Item>
      <Form.Item
        name="synthetic"
        valuePropName="checked"
        extra="ส่งเป็น containsSyntheticMedia: ประกาศว่าวิดีโอมีเนื้อหาที่ดัดแปลงหรือสังเคราะห์ที่ดูสมจริง (เช่น เสียงพากย์ AI) ค่าเริ่มต้นตั้งได้ใน Settings → Code films"
      >
        <Checkbox>มีเนื้อหาที่ดัดแปลงหรือสังเคราะห์ (altered or synthetic content)</Checkbox>
      </Form.Item>
      <Typography.Paragraph type="secondary" style={{ fontSize: 13 }}>
        ไม่ส่งไฟล์ .srt เป็นคำบรรยาย (ซับฝังอยู่ในภาพแล้ว) โปรเจกต์ Google ที่ยังไม่ผ่านการตรวจจะอัปโหลดเป็น Private เสมอ
      </Typography.Paragraph>
      <Button type="primary" htmlType="submit" loading={busy} disabled={over}>
        อัปโหลดขึ้น YouTube
      </Button>
    </Form>
  );
}
