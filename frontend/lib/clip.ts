import type { PricingLipsync, Shot } from "./types";

/** What one attempt at a shot will be: its length and price. */
export interface ShotClipInfo {
  talking: boolean;
  /** The clip's length in seconds (0 for a talking shot that has no voice-over yet). */
  seconds: number;
  /** The list price of one attempt; undefined when it is not known. */
  usd: number | undefined;
  /** Why a talking shot cannot be made yet (no voice-over, too long), "" when it can. */
  problem: string;
  /** The lip-sync model of a talking shot. */
  lipsync?: PricingLipsync;
}

const MIN_SECONDS = 3;
const MAX_SECONDS = 15;

/** The length a talking shot is made at: the voice-over rounded UP to a whole second, never
 *  under 3. Mirrors studio.LipsyncSeconds in the backend (the backend decides; this shows it). */
export function lipsyncSeconds(durationMs: number): number {
  return Math.max(MIN_SECONDS, Math.ceil(durationMs / 1000));
}

/**
 * The length and price of an attempt at `shot`. An ordinary shot is `seconds` (the length typed
 * on its card, else the saved one) at the video model's price per second; a talking shot is the
 * length of its voice-over at the lip-sync model's price, and says what is missing when it cannot
 * be made yet.
 */
export function shotClipInfo(
  shot: Pick<Shot, "lipsyncModel" | "seconds" | "voice">,
  lipsyncModels: PricingLipsync[] | undefined,
  perSecond: number | undefined,
  seconds: number = shot.seconds,
): ShotClipInfo {
  if (shot.lipsyncModel === "") {
    return { talking: false, seconds, usd: perSecond === undefined ? undefined : perSecond * seconds, problem: "" };
  }
  const lipsync = lipsyncModels?.find((m) => m.key === shot.lipsyncModel);
  if (!shot.voice) {
    return { talking: true, seconds: 0, usd: undefined, problem: "ต้องสร้างเสียงพากย์ของช็อตนี้ก่อน", lipsync };
  }
  // The clip is made from the voice-over plus a short lead-in of silence (same rule as the backend).
  const s = lipsyncSeconds(shot.voice.durationMs + (lipsync?.leadInMs ?? 0));
  const max = lipsync?.maxSeconds ?? MAX_SECONDS;
  if (s > max) {
    return {
      talking: true,
      seconds: s,
      usd: undefined,
      problem: `เสียงพร้อมช่วงนิ่งนำหน้ายาว ${s} วินาที ช็อตคนพูดรับได้ไม่เกิน ${max} วินาที ย่อบทแล้วสร้างเสียงใหม่`,
      lipsync,
    };
  }
  return { talking: true, seconds: s, usd: lipsync ? lipsync.usdPerSecond * s : undefined, problem: "", lipsync };
}
