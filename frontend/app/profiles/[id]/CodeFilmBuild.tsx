"use client";

import { useEffect, useRef, useState } from "react";
import { Alert, App, Button, Card, Checkbox, Collapse, Popconfirm, Space, Tag, Typography } from "antd";
import { buildCodeFilm, getCodeFilmBuild } from "@/lib/api";
import { formatFull } from "@/lib/format";
import type { CodeFilm, CodeFilmBuild, CodeFilmVersion } from "@/lib/types";

export const logStyle = {
  fontFamily: "ui-monospace, SFMono-Regular, Consolas, monospace",
  whiteSpace: "pre-wrap",
  wordBreak: "break-word",
  fontSize: 12,
  lineHeight: 1.5,
  margin: 0,
  maxHeight: 360,
  overflow: "auto",
  padding: 10,
  borderRadius: 8,
  background: "rgba(127,127,127,0.10)",
} as const;

/** The film's status as a tag: ready / editing (Claude is changing the folder) / building / failed (the last build's outcome). */
export function FilmStatusTag({ status }: { status: string }) {
  if (status === "editing") return <Tag color="processing">Claude กำลังแก้…</Tag>;
  if (status === "building") return <Tag color="processing">กำลัง build…</Tag>;
  if (status === "failed") return <Tag color="error">build ล่าสุดไม่สำเร็จ</Tag>;
  return <Tag color="green">พร้อม</Tag>;
}

/** "−14.0 LUFS" */
export function formatLufs(v: number | null) {
  return v === null ? "–" : `${v.toFixed(1)} LUFS`;
}

/** The readcheck problem lines of a version (none for an import: it was never checked here). */
export function readcheckLines(v: CodeFilmVersion) {
  return v.readcheck ? v.readcheck.split("\n").filter(Boolean) : [];
}

function elapsed(from: string, to?: string) {
  if (!from) return "";
  const s = Math.max(0, Math.round(((to ? Date.parse(to) : Date.now()) - Date.parse(from)) / 1000));
  return `${Math.floor(s / 60)}:${String(s % 60).padStart(2, "0")}`;
}

/** The output, scrolled to its end while it grows (unless the owner scrolled up to read). */
function LiveLog({ text }: { text: string }) {
  const ref = useRef<HTMLPreElement>(null);
  const stick = useRef(true);
  useEffect(() => {
    const el = ref.current;
    if (el && stick.current) el.scrollTop = el.scrollHeight;
  }, [text]);
  return (
    <pre
      ref={ref}
      style={logStyle}
      onScroll={(e) => {
        const el = e.currentTarget;
        stick.current = el.scrollHeight - el.scrollTop - el.clientHeight < 24;
      }}
    >
      {text || "(ยังไม่มีข้อความจาก build.sh)"}
    </pre>
  );
}

/**
 * "🔨 Build ใหม่" and the build running now or run last: runs the film's build.sh on the
 * computer that runs the app (only shown when its folder is there), follows its log, and
 * calls onFinished when it starts and when it ends, so the page reloads the film (and the new version).
 */
export default function BuildPanel({ film, onFinished }: { film: CodeFilm; onFinished: () => void }) {
  const { message } = App.useApp();
  const [build, setBuild] = useState<CodeFilmBuild>(film.build);
  const [voice, setVoice] = useState(false);
  const [starting, setStarting] = useState(false);
  const [, tick] = useState(0);
  const running = build.status === "building";
  // Claude is changing the folder (an edit request): a build now would wait for it.
  const editing = film.status === "editing";

  // Poll the small status reply while it runs; reload the film when it ends.
  useEffect(() => {
    if (!running) return;
    let alive = true;
    const t = setInterval(() => {
      tick((n) => n + 1);
      getCodeFilmBuild(film.id)
        .then((b) => {
          if (!alive) return;
          setBuild(b);
          if (b.status !== "building") {
            if (b.status === "ready") message.success("Build เสร็จ ได้เวอร์ชันใหม่แล้ว");
            else message.error(b.error || "Build ไม่สำเร็จ");
            onFinished();
          }
        })
        .catch(() => {});
    }, 2000);
    return () => {
      alive = false;
      clearInterval(t);
    };
  }, [running, film.id, message, onFinished]);

  if (!film.sourceDirExists) return null;

  async function start() {
    setStarting(true);
    try {
      const f = await buildCodeFilm(film.id, voice);
      setBuild(f.build);
      // Reload the page's film too, so its status row says "building".
      onFinished();
    } catch (err) {
      message.error(err instanceof Error ? err.message : "เริ่ม build ไม่ได้");
    } finally {
      setStarting(false);
    }
  }

  const neverBuilt = !build.startedAt;
  return (
    <Card
      size="small"
      style={{ marginTop: 16 }}
      title={
        <Space size={8} wrap>
          <span>Build จากโฟลเดอร์</span>
          {!neverBuilt && <FilmStatusTag status={build.status} />}
          {!neverBuilt && (
            <Typography.Text type="secondary" style={{ fontSize: 12, fontWeight: "normal" }}>
              {running
                ? `เริ่ม ${formatFull(build.startedAt)} · ${elapsed(build.startedAt)}`
                : `${formatFull(build.finishedAt || build.startedAt)} · ใช้เวลา ${elapsed(build.startedAt, build.finishedAt)}`}
              {build.voice ? " · อัดเสียงพากย์ใหม่" : ""}
            </Typography.Text>
          )}
        </Space>
      }
    >
      <Space wrap align="center">
        <Popconfirm
          title="Build ฟิล์มใหม่จากโฟลเดอร์?"
          description={
            <div style={{ maxWidth: 320 }}>
              รัน build.sh ในโฟลเดอร์ {film.sourceDir} บนเครื่องนี้ ไม่เสียเงิน ใช้เวลาหลายนาที ไฟล์ {film.folder}.mp4,
              poster, cover.jpg และ .srt ในโฟลเดอร์จะถูกเขียนทับ ได้ผลเป็นเวอร์ชันใหม่ (เวอร์ชันเดิมยังอยู่)
              {voice && " · VOICE=1 อัดเสียงพากย์ใหม่ด้วย edge-tts (ต้องต่อเน็ต ฟรี) แล้วตรวจเสียงพูดไทยก่อน"}
            </div>
          }
          okText="Build"
          onConfirm={start}
          disabled={running || editing}
        >
          <Button type="primary" loading={starting} disabled={running || editing}>
            🔨 Build ใหม่
          </Button>
        </Popconfirm>
        <Checkbox checked={voice} disabled={running} onChange={(e) => setVoice(e.target.checked)}>
          อัดเสียงพากย์ใหม่ (VOICE=1)
        </Checkbox>
      </Space>

      {build.status === "failed" && build.error && (
        <Alert type="error" showIcon style={{ marginTop: 12 }} title={build.error} />
      )}
      {running && (
        <div style={{ marginTop: 12 }}>
          <LiveLog text={build.log} />
        </div>
      )}
      {!running && !neverBuilt && build.log && (
        <Collapse
          size="small"
          ghost
          style={{ marginTop: 8 }}
          defaultActiveKey={build.status === "failed" ? ["log"] : []}
          items={[{ key: "log", label: "Log ของ build ล่าสุด", children: <LiveLog text={build.log} /> }]}
        />
      )}
    </Card>
  );
}
