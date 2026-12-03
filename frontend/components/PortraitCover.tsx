import Stripe from "@/components/Stripe";
import { imageSrc } from "@/lib/api";
import { tapeColor } from "@/lib/tape";

/** The cover of a card is PORTRAIT, 3:4: tall enough to show most of a shot's picture (9:16,
 *  which would make the card too thin) and the person in it. */
export const COVER_ASPECT = "3 / 4";

/** What the band over the bottom of the cover says: e.g. ["2 shots", "16 s"] (left, right). */
export type BandMeta = [string, string];

/** A see-through black band laid over the bottom of the cover (40% black, the picture blurred behind
 *  it), with plain chalk text: `meta[0]` on the left, `meta[1]` on the right. */
function GlassBand({ meta }: { meta: BandMeta }) {
  const [left, right] = meta;
  return (
    <div
      style={{
        position: "absolute",
        left: 0,
        right: 0,
        bottom: 0,
        height: 24,
        display: "flex",
        alignItems: "center",
        justifyContent: "space-between",
        gap: 8,
        padding: "0 10px",
        background: "rgba(0, 0, 0, 0.4)",
        backdropFilter: "blur(6px)",
        WebkitBackdropFilter: "blur(6px)",
        color: "#f4efe6",
        fontSize: 11,
        fontWeight: 600,
        letterSpacing: 0.2,
        whiteSpace: "nowrap",
      }}
    >
      <span>{left}</span>
      <span>{right}</span>
    </div>
  );
}

/**
 * A card's cover: the picture with, under it, a band of the tape stripe of `id` (a profile
 * id, so a profile's videos share its colour); without a picture the stripe fills the cover.
 * With `meta` (a video's ["2 shots", "16 s"]) there is no stripe band under the picture: the
 * numbers sit on a see-through black band over the bottom of the cover instead.
 */
export default function PortraitCover({ id, imageId, meta }: { id: string; imageId: string; meta?: BandMeta }) {
  if (!imageId) {
    return (
      <div style={{ aspectRatio: COVER_ASPECT, overflow: "hidden", position: "relative" }}>
        <Stripe color={tapeColor(id)} size={14} style={{ width: "100%", height: "100%" }} />
        {meta && <GlassBand meta={meta} />}
      </div>
    );
  }
  return (
    <div>
      <div style={{ aspectRatio: COVER_ASPECT, overflow: "hidden", position: "relative" }}>
        {/* The API serves it with the session cookie and it is a picture of unknown size, so next/image cannot optimize it. */}
        {/* eslint-disable-next-line @next/next/no-img-element */}
        <img
          src={imageSrc(imageId)}
          alt=""
          style={{ width: "100%", height: "100%", objectFit: "cover", objectPosition: "50% 25%", display: "block" }}
        />
        {meta && <GlassBand meta={meta} />}
      </div>
      {!meta && <Stripe color={tapeColor(id)} size={8} style={{ width: "100%", height: 10 }} />}
    </div>
  );
}
