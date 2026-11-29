"use client";

import { Button, Checkbox, Typography } from "antd";
import { imageSrc } from "@/lib/api";
import { formatUsd } from "@/lib/format";
import { shotClipInfo } from "@/lib/clip";
import type { PricingLipsync, Shot } from "@/lib/types";
import { openShot } from "./openShot";

/** A shot that would be made by "Generate approved": approved, not already made
 *  and not being made now. */
export function isReadyToMake(s: Shot): boolean {
  return s.approved && s.latest?.status !== "succeeded" && s.latest?.status !== "pending";
}

/** How many shots "Generate approved" would make, their seconds and price (undefined: not known). */
function readyTotals(shots: Shot[], lipsyncModels: PricingLipsync[] | undefined, perSecond: number | undefined) {
  const ready = shots.filter(isReadyToMake);
  // A talking shot is as long as its voice-over and priced by its own model.
  const infos = ready.map((s) => shotClipInfo(s, lipsyncModels, perSecond));
  const seconds = infos.reduce((n, i) => n + i.seconds, 0);
  const price = infos.some((i) => i.usd === undefined) ? undefined : infos.reduce((n, i) => n + (i.usd ?? 0), 0);
  return { count: ready.length, seconds, price };
}

/**
 * The bar at the bottom of the screen: how many OK'd shots are waiting, what they cost, and the one
 * button that makes them (the confirmation then states the exact price before anything is spent).
 */
export function GenerateDock({
  shots,
  perSecond,
  lipsyncModels,
  busy,
  onMakeApproved,
}: {
  shots: Shot[];
  perSecond: number | undefined;
  lipsyncModels?: PricingLipsync[];
  busy: boolean;
  onMakeApproved: () => void;
}) {
  const t = readyTotals(shots, lipsyncModels, perSecond);
  const approved = shots.filter((x) => x.approved).length;
  return (
    <div
      style={{
        position: "sticky",
        bottom: 16,
        zIndex: 6,
        margin: "24px auto 0",
        maxWidth: 640,
        display: "flex",
        alignItems: "center",
        justifyContent: "space-between",
        gap: 14,
        padding: "10px 10px 10px 22px",
        borderRadius: 999,
        border: "1px solid var(--acmp-rule)",
        background: "color-mix(in srgb, var(--acmp-panel) 88%, transparent)",
        backdropFilter: "blur(14px)",
        boxShadow: "0 8px 30px rgba(0, 0, 0, 0.25)",
      }}
    >
      <span style={{ minWidth: 0 }}>
        {t.count === 0 ? (
          approved === 0 ? (
            "ติ๊ก OK ที่ช็อตที่ภาพและโจทย์ถูกต้องแล้ว"
          ) : (
            "ช็อตที่ OK ทำครบแล้ว"
          )
        ) : (
          <>
            ติ๊ก OK แล้ว <strong>{t.count} ช็อต</strong> · {t.seconds} วินาที
            {t.price !== undefined && (
              <>
                {" "}
                · <strong>≈ {formatUsd(t.price)}</strong>
              </>
            )}
          </>
        )}
      </span>
      <Button type="primary" shape="round" disabled={busy || t.count === 0} onClick={onMakeApproved}>
        {t.count === 0 ? "สร้างคลิป" : `สร้างคลิป ${t.count} ช็อต`}
      </Button>
    </div>
  );
}

/**
 * The video's pictures side by side, in order — a contact sheet. Look at the
 * whole sequence here (it costs cents) and approve the shots that are right;
 * then make all the approved ones with the bar at the bottom (one confirmation),
 * instead of paying for each clip to find out the sequence does not hold together.
 * On a wide screen it stays under the header while the shots scroll.
 */
export default function Storyboard({
  shots,
  busy,
  onApprove,
}: {
  shots: Shot[];
  busy: boolean;
  onApprove: (shot: Shot, approved: boolean) => void;
}) {
  return (
    <div
      className="acmp-sticky-sb"
      style={{ margin: "8px 0 20px", padding: "10px 14px", borderRadius: 22, border: "1px solid var(--acmp-rule)" }}
    >
      <Typography.Text strong>Storyboard</Typography.Text>
      <Typography.Text type="secondary" style={{ marginLeft: 12, fontSize: 13 }}>
        ติ๊ก OK ที่ช็อตที่ภาพและโจทย์ถูกต้อง การแก้ช็อตจะล้าง OK
      </Typography.Text>
      <div style={{ display: "flex", gap: 10, overflowX: "auto", padding: "8px 0 2px" }}>
        {shots.map((s) => {
          const hasPicture = s.imageId !== "" || s.imageUrl !== "";
          // A talking shot needs no motion prompt (its picture and voice-over are the input).
          const canApprove = (s.prompt.trim() !== "" || s.lipsyncModel !== "") && hasPicture;
          return (
            <div key={s.id} style={{ flex: "0 0 auto", width: 60 }}>
              <button
                type="button"
                aria-label={`Go to shot ${s.position}`}
                onClick={() => openShot(s.id)}
                style={{
                  padding: 0,
                  background: "none",
                  border: s.approved ? "2px solid var(--acmp-succeeded)" : "2px solid transparent",
                  borderRadius: 14,
                  cursor: "pointer",
                  display: "block",
                }}
              >
                {hasPicture ? (
                  // Served by the API with the session cookie (or a pasted link),
                  // so next/image cannot optimize it.
                  // eslint-disable-next-line @next/next/no-img-element
                  <img
                    src={s.imageId ? imageSrc(s.imageId) : s.imageUrl}
                    alt={`Shot ${s.position}`}
                    style={{ width: 56, height: 100, objectFit: "cover", display: "block", borderRadius: 8 }}
                  />
                ) : (
                  <div
                    style={{
                      width: 56,
                      height: 100,
                      border: "1px dashed var(--acmp-dashed)",
                      borderRadius: 8,
                      display: "flex",
                      alignItems: "center",
                      justifyContent: "center",
                    }}
                  >
                    <Typography.Text type="secondary" style={{ fontSize: 11 }}>
                      no picture
                    </Typography.Text>
                  </div>
                )}
              </button>
              <div style={{ fontSize: 12, marginTop: 2 }}>
                {s.position} · {s.lipsyncModel !== "" ? "🗣" : `${s.seconds}s`}
                {s.endImageId !== "" && s.lipsyncModel === "" && " · →end"}
                {s.latest?.status === "succeeded" && " · made"}
                {s.latest?.status === "pending" && " · …"}
              </div>
              <Checkbox
                checked={s.approved}
                disabled={busy || (!canApprove && !s.approved)}
                onChange={(e) => onApprove(s, e.target.checked)}
              >
                <span style={{ fontSize: 12 }}>OK</span>
              </Checkbox>
            </div>
          );
        })}
      </div>
    </div>
  );
}
