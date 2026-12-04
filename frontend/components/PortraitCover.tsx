import type { ReactNode } from "react";
import Stripe from "@/components/Stripe";
import { imageSrc } from "@/lib/api";
import { tapeColor } from "@/lib/tape";

/** The cover of a card is PORTRAIT, 3:4: tall enough to show most of a shot's picture (9:16,
 *  which would make the card too thin) and the person in it. */
export const COVER_ASPECT = "3 / 4";

/** What the band over the bottom of the cover says: e.g. ["2 shots", "16 s"] (left, right). */
export type BandMeta = [ReactNode, ReactNode];

/** A small video-camera mark (drawn here: the app has no icon package). */
export function VideoIcon({ size = 13 }: { size?: number }) {
  return (
    <svg width={size} height={size} viewBox="0 0 24 24" aria-hidden fill="currentColor" style={{ display: "block" }}>
      <rect x="2" y="6" width="14" height="12" rx="2.5" />
      <path d="M17.5 10.2 22 7.5v9l-4.5-2.7z" />
    </svg>
  );
}

/** The see-through black glass of the band and the corner chip: 40% black, the picture blurred behind it. */
const glass = {
  background: "rgba(0, 0, 0, 0.4)",
  backdropFilter: "blur(6px)",
  WebkitBackdropFilter: "blur(6px)",
  color: "#f4efe6",
  fontWeight: 600,
  letterSpacing: 0.2,
  whiteSpace: "nowrap",
} as const;

/** A small glass chip in the cover's top-right corner (e.g. a video's date). */
function GlassChip({ children, big }: { children: ReactNode; big?: boolean }) {
  return (
    <div
      style={{
        ...glass,
        position: "absolute",
        top: big ? 10 : 8,
        right: big ? 10 : 8,
        fontSize: big ? 13 : 11,
        lineHeight: big ? "20px" : "16px",
        padding: big ? "3px 10px" : "2px 8px",
        borderRadius: 999,
      }}
    >
      {children}
    </div>
  );
}

/** A see-through black band laid over the bottom of the cover (40% black, the picture blurred behind
 *  it), with plain chalk text: `meta[0]` on the left, `meta[1]` on the right. */
function GlassBand({
  meta,
  onClick,
  title,
  big,
}: {
  meta: BandMeta;
  onClick?: () => void;
  title?: string;
  big?: boolean;
}) {
  const [left, right] = meta;
  return (
    <div
      // A clickable band is its own target (styled in globals.css: it lights up on hover and the card under it does not).
      className={onClick ? "acmp-glass-band is-link" : "acmp-glass-band"}
      role={onClick ? "button" : undefined}
      tabIndex={onClick ? 0 : undefined}
      title={title}
      aria-label={title}
      onClick={
        onClick
          ? (e) => {
              e.stopPropagation();
              onClick();
            }
          : undefined
      }
      onKeyDown={
        onClick
          ? (e) => {
              if (e.key === "Enter" || e.key === " ") {
                e.preventDefault();
                e.stopPropagation();
                onClick();
              }
            }
          : undefined
      }
      style={{
        cursor: onClick ? "pointer" : undefined,
        position: "absolute",
        left: 0,
        right: 0,
        bottom: 0,
        height: big ? 34 : 24,
        display: "flex",
        alignItems: "center",
        justifyContent: "space-between",
        gap: 8,
        padding: big ? "0 14px" : "0 10px",
        ...glass,
        fontSize: big ? 13 : 11,
      }}
    >
      <span style={{ display: "flex", alignItems: "center", gap: 5 }}>{left}</span>
      <span style={{ display: "flex", alignItems: "center", gap: 5 }}>{right}</span>
    </div>
  );
}

/**
 * A card's cover: the picture with, under it, a band of the tape stripe of `id` (a profile
 * id, so a profile's videos share its colour); without a picture the stripe fills the cover.
 * With `meta` (a video's ["2 shots", "16 s"]) there is no stripe band under the picture: the
 * numbers sit on a see-through black band over the bottom of the cover instead. `onBandClick` makes
 * that band a button of its own (the card's own click is not triggered); `bandTitle` is its tooltip.
 * `bigBand` is for Default-size cards: a taller band with bigger text. `corner` is shown as a glass chip in
 * the top-right corner (a video's date).
 */
export default function PortraitCover({
  id,
  imageId,
  meta,
  onBandClick,
  bandTitle,
  bigBand,
  corner,
  src,
}: {
  id: string;
  imageId: string;
  /** A picture URL to show instead of a stored picture (a code film's poster). */
  src?: string;
  meta?: BandMeta;
  onBandClick?: () => void;
  bandTitle?: string;
  bigBand?: boolean;
  corner?: ReactNode;
}) {
  const band = (
    <>
      {meta && <GlassBand meta={meta} onClick={onBandClick} title={bandTitle} big={bigBand} />}
      {corner != null && <GlassChip big={bigBand}>{corner}</GlassChip>}
    </>
  );
  if (!imageId && !src) {
    return (
      <div style={{ aspectRatio: COVER_ASPECT, overflow: "hidden", position: "relative" }}>
        <Stripe color={tapeColor(id)} size={14} style={{ width: "100%", height: "100%" }} />
        {band}
      </div>
    );
  }
  return (
    <div>
      <div style={{ aspectRatio: COVER_ASPECT, overflow: "hidden", position: "relative" }}>
        {/* The API serves it with the session cookie and it is a picture of unknown size, so next/image cannot optimize it. */}
        {/* eslint-disable-next-line @next/next/no-img-element */}
        <img
          src={src || imageSrc(imageId)}
          alt=""
          style={{ width: "100%", height: "100%", objectFit: "cover", objectPosition: "50% 25%", display: "block" }}
        />
        {band}
      </div>
      {!meta && <Stripe color={tapeColor(id)} size={8} style={{ width: "100%", height: 10 }} />}
    </div>
  );
}
