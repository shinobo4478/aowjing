"use client";

import { useEffect, useState } from "react";
import { App, Button, Modal, Popover, Spin, Tag, Typography } from "antd";
import Tally from "@/components/Tally";
import { clipSrc, listShotAttempts, setShotTake } from "@/lib/api";
import { formatDateTime } from "@/lib/format";
import { mobileModal } from "@/lib/ui";
import type { Shot, ShotAttempt } from "@/lib/types";

/** The height of every take in the grid: a made clip and the stand-in for one that failed or is still
 *  being made are the same size, so the cards line up. */
const TAKE_HEIGHT = 340;

/**
 * Every attempt at a shot, newest first, side by side, to compare the takes and
 * pick the one to use. The take in use is what the shot shows and what the
 * download list links to; without a choice it is the newest successful one.
 */
export default function TakesModal({
  open,
  videoId,
  shot,
  onClose,
  onChanged,
}: {
  open: boolean;
  videoId: string;
  shot: Shot | null;
  onClose: () => void;
  /** The shot after a take was chosen (or the choice cleared). */
  onChanged: (shot: Shot) => void;
}) {
  return (
    <Modal
      title={shot ? `Takes of shot ${shot.position}` : "Takes"}
      open={open}
      onCancel={onClose}
      footer={null}
      width={760}
      destroyOnHidden
      {...mobileModal}
    >
      {open && shot && (
        <Takes videoId={videoId} shot={shot} onChanged={onChanged} />
      )}
    </Modal>
  );
}

function Takes({
  videoId,
  shot,
  onChanged,
}: {
  videoId: string;
  shot: Shot;
  onChanged: (shot: Shot) => void;
}) {
  const { message } = App.useApp();
  const [attempts, setAttempts] = useState<ShotAttempt[] | null>(null);
  const [busy, setBusy] = useState(false);
  // The take in use. Kept here so the tags follow a choice made in this dialog.
  const [inUse, setInUse] = useState(shot.take?.id ?? "");
  const [chosen, setChosen] = useState(shot.takeChosen);

  useEffect(() => {
    let cancelled = false;
    listShotAttempts(videoId, shot.id)
      .then((r) => {
        if (!cancelled) setAttempts(r.attempts);
      })
      .catch((err) => {
        message.error(err instanceof Error ? err.message : "Failed to load the takes.");
        if (!cancelled) setAttempts([]);
      });
    return () => {
      cancelled = true;
    };
  }, [videoId, shot.id, message]);

  async function choose(generationId: string) {
    setBusy(true);
    try {
      const next = await setShotTake(videoId, shot.id, generationId);
      setInUse(next.take?.id ?? "");
      setChosen(next.takeChosen);
      onChanged(next);
    } catch (err) {
      message.error(err instanceof Error ? err.message : "Failed to choose the take.");
    } finally {
      setBusy(false);
    }
  }

  if (attempts === null) {
    return (
      <div style={{ textAlign: "center", padding: 32 }}>
        <Spin />
      </div>
    );
  }

  return (
    <div>
      <Typography.Paragraph type="secondary">
        The take in use is the one this shot shows and the download list links to.
        {chosen
          ? " You chose it."
          : " Nothing is chosen, so the newest successful one is used."}
      </Typography.Paragraph>
      {chosen && (
        <Button size="small" disabled={busy} onClick={() => void choose("")} style={{ marginBottom: 12 }}>
          Go back to the newest successful take
        </Button>
      )}

      <div style={{ display: "flex", flexWrap: "wrap", gap: 16 }}>
        {attempts.map((a, i) => (
          <div key={a.id} style={{ width: 200 }}>
            <div style={{ marginBottom: 4 }}>
              <Tally status={a.status} />
              {a.id === inUse && (
                <Tag color="green" style={{ marginLeft: 8 }}>
                  in use
                </Tag>
              )}
            </div>
            {a.status === "succeeded" && a.output ? (
              <video
                controls
                preload="metadata"
                src={clipSrc(a)}
                style={{ width: "100%", height: TAKE_HEIGHT, objectFit: "contain", borderRadius: 10, background: "#000", display: "block" }}
              />
            ) : (
              <TakeStandIn
                failed={a.status === "failed"}
                error={a.error}
              />
            )}
            <div style={{ fontSize: 12, marginTop: 4 }}>
              Take {attempts.length - i} · {a.seconds} s · {formatDateTime(a.createdAt)}
            </div>
            {a.status === "succeeded" && a.id !== inUse && (
              <Button size="small" disabled={busy} onClick={() => void choose(a.id)} style={{ marginTop: 4 }}>
                Use this take
              </Button>
            )}
          </div>
        ))}
      </div>
    </div>
  );
}

/**
 * What a take shows when it has no clip: it looks like a video that did not load (a black
 * player with a greyed control bar) and is the same size as a made clip, so the takes line up.
 * A failed take says so in an overlay, with a button that opens the reason on request (it can be
 * a whole error reply from fal); one still being made says that instead.
 */
function TakeStandIn({ failed, error }: { failed: boolean; error: string }) {
  return (
    <div
      style={{
        position: "relative",
        width: "100%",
        height: TAKE_HEIGHT,
        borderRadius: 10,
        background: "#000",
        overflow: "hidden",
      }}
    >
      <div
        style={{
          position: "absolute",
          inset: 0,
          display: "flex",
          flexDirection: "column",
          alignItems: "center",
          justifyContent: "center",
          gap: 10,
          padding: 12,
          textAlign: "center",
        }}
      >
        {failed ? (
          <>
            <span style={{ color: "#ff8f8f", fontWeight: 600 }}>ไม่สำเร็จ</span>
            <Popover
              trigger="click"
              placement="bottom"
              title="Why it failed"
              content={
                <div style={{ maxWidth: 300, maxHeight: 220, overflow: "auto", fontSize: 12, overflowWrap: "anywhere" }}>
                  {error || "No reason was recorded."}
                </div>
              }
            >
              <Button size="small" ghost style={{ color: "#fff", borderColor: "rgba(255,255,255,0.6)" }}>
                ดู error
              </Button>
            </Popover>
          </>
        ) : (
          <span style={{ color: "rgba(255,255,255,0.75)", fontSize: 12 }}>Still being made…</span>
        )}
      </div>
      {/* The greyed control bar of a player with nothing to play. */}
      <div
        aria-hidden
        style={{
          position: "absolute",
          left: 0,
          right: 0,
          bottom: 0,
          height: 36,
          display: "flex",
          alignItems: "center",
          gap: 8,
          padding: "0 10px",
          color: "rgba(255,255,255,0.35)",
          fontSize: 11,
          background: "linear-gradient(transparent, rgba(255,255,255,0.08))",
        }}
      >
        <span>▶</span>
        <span>0:00 / 0:00</span>
        <span style={{ flex: 1, height: 3, borderRadius: 2, background: "rgba(255,255,255,0.15)" }} />
        <span>⋮</span>
      </div>
    </div>
  );
}
