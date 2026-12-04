"use client";

import { useEffect, useState } from "react";
import Link from "next/link";
import { App, Button, Checkbox, Form, Input, Modal, Select, Space, Spin, Tag, Typography } from "antd";
import {
  codeFilmSrc,
  getCodeFilmPostDraft,
  listChannels,
  listYouTubeAccounts,
  publishCodeFilm,
} from "@/lib/api";
import type { Channel, CodeFilm, CodeFilmVersion, YouTubeAccount, YouTubePrivacy } from "@/lib/types";
import { mobileModal } from "@/lib/ui";

interface Values {
  title: string;
  description: string;
  privacy: YouTubePrivacy;
  synthetic: boolean;
}

/** YouTube's description limit is 5000 BYTES (a Thai letter takes 3). */
const MAX_DESCRIPTION_BYTES = 5000;
const bytes = (s: string) => new TextEncoder().encode(s).length;
const isYouTubePlatform = (p: string) => /you\s*tube|^yt$/i.test(p.trim());

/**
 * Posts one version of a code film to one of the profile's channels. A channel connected to YouTube
 * gets an automatic upload; any other channel gets what is needed to post it by hand (the film to
 * download, the title and description to copy), since the app has no other platform integration yet.
 */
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
    <Modal title={`โพสต์ฟิล์ม · v${version.number}`} open={open} onCancel={onClose} footer={null} destroyOnHidden {...mobileModal}>
      {open && <PostForm profileId={profileId} film={film} version={version} onClose={onClose} onPosted={onPosted} />}
    </Modal>
  );
}

interface Loaded {
  channels: Channel[];
  ytConfigured: boolean;
  ytByChannel: Record<string, YouTubeAccount>;
  initial: Values;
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
  const [data, setData] = useState<Loaded | null>(null);
  const [channelId, setChannelId] = useState("");
  const [busy, setBusy] = useState(false);
  const title = Form.useWatch("title", form) ?? "";
  const description = Form.useWatch("description", form) ?? "";

  useEffect(() => {
    let cancelled = false;
    Promise.all([listChannels(profileId), listYouTubeAccounts(profileId), getCodeFilmPostDraft(film.id, version.id)])
      .then(([ch, yt, draft]) => {
        if (cancelled) return;
        const ytByChannel = Object.fromEntries(yt.accounts.map((a) => [a.channelId, a]));
        setData({
          channels: ch,
          ytConfigured: yt.configured,
          ytByChannel,
          initial: { title: draft.title, description: draft.description, privacy: "private", synthetic: draft.synthetic },
        });
        // Start on a channel the app can post to by itself, else the first one.
        setChannelId((ch.find((c) => ytByChannel[c.id]) ?? ch[0])?.id ?? "");
      })
      .catch((err) => {
        if (!cancelled) message.error(err instanceof Error ? err.message : "Failed to prepare the post.");
      });
    return () => {
      cancelled = true;
    };
  }, [profileId, film.id, version.id, message]);

  if (!data) {
    return (
      <div style={{ padding: 32, textAlign: "center" }}>
        <Spin />
      </div>
    );
  }
  const channelsLink = <Link href={`/profiles/${profileId}?tab=channels`}>Channels</Link>;
  if (data.channels.length === 0) {
    return <Typography.Paragraph>Profile นี้ยังไม่มีช่อง: เพิ่มช่องที่ {channelsLink} ก่อน</Typography.Paragraph>;
  }

  const channel = data.channels.find((c) => c.id === channelId) ?? data.channels[0];
  const yt = data.ytByChannel[channel.id];
  const over = yt !== undefined && bytes(description) > MAX_DESCRIPTION_BYTES;

  async function onFinish(v: Values) {
    if (!yt) return;
    setBusy(true);
    try {
      const r = await publishCodeFilm({
        filmId: film.id,
        versionId: version.id,
        channelId: channel.id,
        title: v.title.trim(),
        description: v.description,
        privacy: v.privacy,
        synthetic: v.synthetic,
      });
      onPosted();
      onClose();
      modal.success({
        title: `อัปโหลดขึ้น YouTube (${yt.youtubeTitle || channel.name}) แล้ว`,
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

  async function copy(text: string, what: string) {
    try {
      await navigator.clipboard.writeText(text);
      message.success(`คัดลอก${what}แล้ว`);
    } catch {
      message.error("คัดลอกไม่ได้: เลือกข้อความแล้วคัดลอกเอง");
    }
  }

  return (
    <Form form={form} layout="vertical" requiredMark={false} initialValues={data.initial} onFinish={onFinish}>
      <Form.Item label="ช่อง" extra="ช่องของ Profile นี้ (ตั้งที่ Channels)">
        <Select
          value={channel.id}
          onChange={setChannelId}
          options={data.channels.map((c) => {
            const acct = data.ytByChannel[c.id];
            return {
              value: c.id,
              label: (
                <Space size={6}>
                  <span>{c.name}</span>
                  <Typography.Text type="secondary">· {c.platform}</Typography.Text>
                  {acct ? (
                    <Tag color="red" style={{ marginInlineEnd: 0 }}>
                      YouTube{acct.youtubeTitle ? `: ${acct.youtubeTitle}` : ""}
                    </Tag>
                  ) : (
                    <Tag style={{ marginInlineEnd: 0 }}>โพสต์เอง</Tag>
                  )}
                </Space>
              ),
            };
          })}
        />
      </Form.Item>

      {!yt && (
        <Typography.Paragraph type="secondary" style={{ fontSize: 13 }}>
          {isYouTubePlatform(channel.platform)
            ? data.ytConfigured
              ? <>ช่องนี้ยังไม่ได้เชื่อม YouTube: กด Connect ที่ {channelsLink} แล้วแอปจะอัปโหลดให้เอง หรือโพสต์เองด้วยไฟล์และข้อความข้างล่าง</>
              : <>เซิร์ฟเวอร์ยังไม่ได้ตั้งค่า YouTube (OAuth client) จึงอัปโหลดเองไม่ได้: โพสต์เองด้วยไฟล์และข้อความข้างล่าง</>
            : <>แอปยังโพสต์ไปที่ “{channel.platform}” เองไม่ได้: ดาวน์โหลดฟิล์ม แล้วคัดลอกชื่อและคำอธิบายไปโพสต์เอง (ช่องที่เชื่อม YouTube ใน {channelsLink} แอปจะอัปโหลดให้)</>}
        </Typography.Paragraph>
      )}

      <Form.Item
        label="ชื่อวิดีโอ"
        name="title"
        rules={
          yt
            ? [
                { required: true, message: "ต้องมีชื่อ" },
                { max: 100, message: "ไม่เกิน 100 ตัวอักษร" },
                { pattern: /^[^<>]*$/, message: "YouTube ไม่รับ < หรือ >" },
              ]
            : []
        }
      >
        <Input maxLength={yt ? 100 : undefined} showCount={!!yt} />
      </Form.Item>
      <Form.Item
        label="คำอธิบาย"
        name="description"
        extra={
          <span style={{ color: over ? "#d4380d" : undefined }}>
            {yt && `${bytes(description)} / ${MAX_DESCRIPTION_BYTES} ไบต์ (อักษรไทยใช้ 3 ไบต์) · `}ร่างจาก logline, ลิงก์ใน
            FACTS และ CREDITS (ตัดบรรทัดที่มี path ในเครื่องออกแล้ว) แก้ได้ก่อนโพสต์
          </span>
        }
        rules={yt ? [{ pattern: /^[^<>]*$/, message: "YouTube ไม่รับ < หรือ >" }] : []}
      >
        <Input.TextArea rows={10} />
      </Form.Item>

      {yt ? (
        <>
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
        </>
      ) : (
        <Space wrap>
          <Button type="primary" href={`${codeFilmSrc(version.videoUrl)}?download=1`}>
            ⬇ ดาวน์โหลดฟิล์ม (.mp4)
          </Button>
          <Button onClick={() => copy(title, "ชื่อ")}>คัดลอกชื่อ</Button>
          <Button onClick={() => copy(description, "คำอธิบาย")}>คัดลอกคำอธิบาย</Button>
        </Space>
      )}
    </Form>
  );
}
