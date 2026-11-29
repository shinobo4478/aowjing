"use client";

import { App, Button, Space, Typography } from "antd";
import { shotVoiceSrc, videoExportSrc } from "@/lib/api";
import { formatDateTime } from "@/lib/format";
import type { Shot } from "@/lib/types";
import PlayAll from "./PlayAll";

/**
 * What to take into the editor, in the video's order: for each shot the clip in
 * use (the one chosen, else the newest successful), its voice-over to download,
 * and the narration text. A fal link is kept at least 7 days, so download what is
 * wanted soon. Shots not made yet are listed so a gap is visible. "Copy plan" and
 * "Download plan" give the same list as plain text (clip links and narration, in
 * order) to keep next to the editor; the voice-overs are files in this app, so they
 * are downloaded here, not linked from the text.
 */
export default function ClipList({
  videoId,
  title,
  shots,
}: {
  videoId: string;
  title: string;
  shots: Shot[];
}) {
  const { message } = App.useApp();
  const ready = shots.filter((s) => s.take?.output);
  const totalSeconds = ready.reduce((n, s) => n + (s.take?.seconds ?? 0), 0);

  async function copy(text: string, done: string) {
    try {
      await navigator.clipboard.writeText(text);
      message.success(done);
    } catch {
      message.error("Couldn't copy — your browser blocked clipboard access.");
    }
  }

  /** The video as plain text: one block per shot, in order. */
  function planText(): string {
    const blocks = shots.map((s) => {
      const lines = [`Shot ${s.position} · ${s.take?.seconds ?? s.seconds} s`];
      lines.push(s.take?.output ? `clip: ${s.take.output}` : "clip: (not made yet)");
      if (s.voice) lines.push(`voice-over: ${(s.voice.durationMs / 1000).toFixed(1)} s (download it from the app)`);
      if (s.take?.talking) lines.push("talking clip: its own sound IS the voice-over, in sync with the mouth; use the clip's audio, do not lay the voice-over file over it");
      if (s.narrationTh.trim() !== "") lines.push(`narration: ${s.narrationTh.trim()}`);
      return lines.join("\n");
    });
    return `${title}\n${ready.length} of ${shots.length} shots made · ${totalSeconds} s\n\n${blocks.join("\n\n")}\n`;
  }

  function downloadPlan() {
    const url = URL.createObjectURL(new Blob([planText()], { type: "text/plain;charset=utf-8" }));
    const a = document.createElement("a");
    a.href = url;
    a.download = `${title.replace(/[\\/:*?"<>|]+/g, " ").trim() || "video"}-plan.txt`;
    a.click();
    URL.revokeObjectURL(url);
  }

  return (
    <div style={{ marginTop: 24 }}>
      <Typography.Text strong>Clips for your editor</Typography.Text>
      <Typography.Paragraph type="secondary" style={{ margin: "4px 0 8px" }}>
        {ready.length} of {shots.length} shot{shots.length === 1 ? "" : "s"} made
        {ready.length > 0 ? ` · ${totalSeconds} seconds` : ""}. fal keeps each file
        at least 7 days: open a clip and save it before then.
      </Typography.Paragraph>

      <ol style={{ margin: 0, paddingLeft: 20 }}>
        {shots.map((s) => (
          <li key={s.id} style={{ margin: "4px 0" }}>
            Shot {s.position} · {s.seconds} s ·{" "}
            {s.take?.output ? (
              <>
                <a href={s.take.output} target="_blank" rel="noreferrer">
                  Open clip
                </a>
                <Typography.Text type="secondary" style={{ fontSize: 12 }}>
                  {" "}
                  ({s.takeChosen ? "your chosen take" : "newest take"},{" "}
                  {formatDateTime(s.take.createdAt)})
                </Typography.Text>
              </>
            ) : (
              <Typography.Text type="secondary">not made yet</Typography.Text>
            )}
            {s.voice && (
              <>
                {" · "}
                <a
                  href={shotVoiceSrc(videoId, s.id, s.voice.createdAt)}
                  target="_blank"
                  rel="noreferrer"
                  download={`shot-${s.position}-voice.mp3`}
                >
                  Voice-over
                </a>
                <Typography.Text type="secondary" style={{ fontSize: 12 }}>
                  {" "}
                  ({(s.voice.durationMs / 1000).toFixed(1)} s{s.voice.current ? "" : ", the narration has changed since"})
                </Typography.Text>
              </>
            )}
            {s.take?.talking && (
              <Typography.Text type="secondary" style={{ fontSize: 12 }}>
                {" "}
                · 🗣 คลิปคนพูด: เสียงพากย์อยู่ในคลิปแล้ว ใช้เสียงของคลิป อย่าวางไฟล์เสียงซ้อน
              </Typography.Text>
            )}
            {s.narrationTh.trim() !== "" && !s.voice && (
              <Typography.Text type="warning" style={{ fontSize: 12 }}>
                {" "}
                · narration has no voice-over yet
              </Typography.Text>
            )}
          </li>
        ))}
      </ol>

      <Space size={8} wrap style={{ marginTop: 8 }}>
        <PlayAll videoId={videoId} shots={shots} />
        <Button
          size="small"
          disabled={ready.length === 0}
          onClick={() => void copy(ready.map((s) => s.take!.output).join("\n"), "Links copied, one per line, in order.")}
        >
          Copy all links
        </Button>
        <Button size="small" onClick={() => void copy(planText(), "Plan copied: clip links and narration, in order.")}>
          Copy plan
        </Button>
        <Button size="small" onClick={downloadPlan}>
          Download plan (.txt)
        </Button>
        {/* One zip with a video/ and an audio/ folder (and plan.txt). The server reads
            each clip from fal while it writes it, so the download starts at once and
            runs as long as the clips take. */}
        <Button
          size="small"
          type="primary"
          disabled={ready.length === 0 && !shots.some((s) => s.voice)}
          href={videoExportSrc(videoId)}
        >
          ⬇ Download all (.zip)
        </Button>
      </Space>
    </div>
  );
}
