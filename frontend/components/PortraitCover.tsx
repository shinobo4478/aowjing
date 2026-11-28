import Stripe from "@/components/Stripe";
import { imageSrc } from "@/lib/api";
import { tapeColor } from "@/lib/tape";

/** The cover of a card is PORTRAIT, 3:4: tall enough to show most of a shot's picture (9:16,
 *  which would make the card too thin) and the person in it. */
export const COVER_ASPECT = "3 / 4";

/**
 * A card's cover: the picture with, under it, a band of the tape stripe of `id` (a profile
 * id, so a profile's videos share its colour); without a picture the stripe fills the cover.
 */
export default function PortraitCover({ id, imageId }: { id: string; imageId: string }) {
  if (!imageId) {
    return (
      <div style={{ aspectRatio: COVER_ASPECT, overflow: "hidden" }}>
        <Stripe color={tapeColor(id)} size={14} style={{ width: "100%", height: "100%" }} />
      </div>
    );
  }
  return (
    <div>
      <div style={{ aspectRatio: COVER_ASPECT, overflow: "hidden" }}>
        {/* The API serves it with the session cookie and it is a picture of unknown size, so next/image cannot optimize it. */}
        {/* eslint-disable-next-line @next/next/no-img-element */}
        <img
          src={imageSrc(imageId)}
          alt=""
          style={{ width: "100%", height: "100%", objectFit: "cover", objectPosition: "50% 25%", display: "block" }}
        />
      </div>
      <Stripe color={tapeColor(id)} size={8} style={{ width: "100%", height: 10 }} />
    </div>
  );
}
