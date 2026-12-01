"use client";

import { useEffect, useRef, useState } from "react";
import { Button, Modal, Space, Typography } from "antd";
import { clipSrc, shotVoiceSrc } from "@/lib/api";
import { mobileModal } from "@/lib/ui";
import type { Shot } from "@/lib/types";

/**
 * "เล่นทั้งวิดีโอ": plays every shot's take in order, each with its voice-over, so
 * the whole video's pace can be judged before it is cut in the editor. Shots with no
 * take yet are skipped (the dialog says how many). Nothing is joined or saved: it is
 * the clips' own links and the stored narration audio, played one after the other.
 */
export default function PlayAll({ videoId, shots }: { videoId: string; shots: Shot[] }) {
  const [open, setOpen] = useState(false);
  const playable = shots.filter((s) => s.take?.output);
  return (
    <>
      <Button size="small" disabled={playable.length === 0} onClick={() => setOpen(true)}>
        ▶ เล่นทั้งวิดีโอ
      </Button>
      <PlayAllModal videoId={videoId} shots={shots} open={open} onClose={() => setOpen(false)} />
    </>
  );
}

/** The dialog alone, opened by whoever holds `open` (a video card loads the shots first). */
export function PlayAllModal({
  videoId,
  shots,
  open,
  onClose,
}: {
  videoId: string;
  shots: Shot[];
  open: boolean;
  onClose: () => void;
}) {
  const playable = shots.filter((s) => s.take?.output);
  return (
    <Modal title="เล่นทั้งวิดีโอ" open={open} onCancel={onClose} footer={null} width={420} destroyOnHidden {...mobileModal}>
      {open && <Player videoId={videoId} shots={playable} skipped={shots.length - playable.length} />}
    </Modal>
  );
}

function Player({ videoId, shots, skipped }: { videoId: string; shots: Shot[]; skipped: number }) {
  const [i, setI] = useState(0);
  const [playing, setPlaying] = useState(true);
  const video = useRef<HTMLVideoElement>(null);
  const audio = useRef<HTMLAudioElement>(null);
  // Which of the two (clip, voice) has finished the current shot; the next shot
  // starts when both have (a shot with no voice-over only waits for its clip).
  const done = useRef({ video: false, audio: false });

  const shot = shots[i];
  // A talking clip carries the voice-over itself, in sync with the mouth: it plays with its own
  // sound and the separate voice-over is not played over it.
  const ownAudio = shot.take?.talking === true;
  const voiceSrc = shot.voice && !ownAudio ? shotVoiceSrc(videoId, shot.id, shot.voice.createdAt) : undefined;
  const total = shots.reduce((n, s) => n + (s.take?.seconds ?? s.seconds), 0);

  useEffect(() => {
    done.current = { video: false, audio: voiceSrc === undefined };
  }, [i, voiceSrc]);

  function advance() {
    if (i < shots.length - 1) setI(i + 1);
    else setPlaying(false);
  }
  function finished(which: "video" | "audio") {
    done.current[which] = true;
    if (done.current.video && done.current.audio) advance();
  }
  function toggle() {
    const v = video.current;
    const a = audio.current;
    if (playing) {
      v?.pause();
      a?.pause();
      setPlaying(false);
    } else {
      setPlaying(true);
      void v?.play().catch(() => undefined);
    }
  }
  function go(next: number) {
    setI(Math.min(Math.max(next, 0), shots.length - 1));
    setPlaying(true);
  }

  return (
    <div>
      {/* One element per shot (keyed), so each starts fresh from its own start. The
          clip is muted while a voice-over plays: it is silent or Chinese/English. */}
      <video
        key={shot.id}
        ref={video}
        src={clipSrc(shot.take!)}
        autoPlay={playing}
        muted={voiceSrc !== undefined}
        playsInline
        onPlay={() => {
          const a = audio.current;
          if (!a) return;
          a.currentTime = video.current?.currentTime ?? 0;
          void a.play().catch(() => undefined);
        }}
        onPause={() => audio.current?.pause()}
        onEnded={() => finished("video")}
        style={{ width: "100%", maxHeight: 520, borderRadius: 10, background: "#000" }}
      />
      {voiceSrc !== undefined && (
        <audio key={`${shot.id}-voice`} ref={audio} src={voiceSrc} preload="auto" onEnded={() => finished("audio")} />
      )}

      <Typography.Text type="secondary" style={{ display: "block", fontSize: 12, marginTop: 6 }}>
        Shot {shot.position} · {i + 1} / {shots.length} · รวม {total} วินาที
        {skipped > 0 ? ` · ข้าม ${skipped} ช็อตที่ยังไม่มีคลิป` : ""}
      </Typography.Text>
      {shot.narrationTh.trim() !== "" && (
        <Typography.Paragraph style={{ margin: "6px 0 0" }}>{shot.narrationTh}</Typography.Paragraph>
      )}
      {ownAudio && (
        <Typography.Text type="secondary" style={{ display: "block", fontSize: 12, marginTop: 4 }}>
          🗣 คลิปคนพูด: เสียงมากับคลิปและตรงกับปาก
        </Typography.Text>
      )}
      {!ownAudio && voiceSrc === undefined && shot.narrationTh.trim() !== "" && (
        <Typography.Text type="warning" style={{ fontSize: 12 }}>
          ช็อตนี้มีบทแต่ยังไม่ได้สร้างเสียง
        </Typography.Text>
      )}

      <Space style={{ marginTop: 12 }} wrap>
        <Button size="small" disabled={i === 0} onClick={() => go(i - 1)}>
          ◀ ก่อนหน้า
        </Button>
        <Button size="small" type="primary" onClick={toggle}>
          {playing ? "⏸ หยุด" : "▶ เล่น"}
        </Button>
        <Button size="small" disabled={i === shots.length - 1} onClick={() => go(i + 1)}>
          ถัดไป ▶
        </Button>
        <Button size="small" type="text" onClick={() => go(0)}>
          เริ่มใหม่
        </Button>
      </Space>
    </div>
  );
}
