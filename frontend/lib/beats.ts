/**
 * A shot told as BEATS: an ordered list of (prompt, seconds) that one clip cuts between (Kling 4.0
 * multi_prompt). Mirrors videos/beats.go. While a shot has beats, its seconds are their sum and its
 * prompt their texts in order.
 */
export interface Beat {
  /** English: what the clip model receives. */
  prompt: string;
  /** The owner's Thai. */
  promptTh: string;
  seconds: number;
  /** The line the person says in this beat (Thai; Gemini Omni only). Numbers are written out in words. */
  say?: string;
}

/** Mirrors MaxBeats, MinBeats, MinBeatSeconds, MaxBeatSeconds and the 30 s a shot may hold. */
export const BEAT_LIMITS = { min: 2, max: 4, minSeconds: 3, maxSeconds: 15, maxTotal: 30 };

/** What the video's model takes (from GET /studio/pricing; Gemini Omni takes more and shorter parts than Kling 4.0). */
export interface BeatRules {
  min: number;
  max: number;
  minSeconds: number;
  maxSeconds: number;
  maxTotal: number;
}

/** The beat limits of a model: its own when the pricing reply gives them, else the cautious defaults. */
export function beatRulesFor(model?: { maxBeats?: number; minBeatSeconds?: number } | null): BeatRules {
  return {
    ...BEAT_LIMITS,
    max: model?.maxBeats || BEAT_LIMITS.max,
    minSeconds: model?.minBeatSeconds || BEAT_LIMITS.minSeconds,
  };
}

export const beatsTotal = (beats: Beat[]): number => beats.reduce((n, b) => n + b.seconds, 0);

/** The beats' texts in order (Thai or English), what the shot's own prompt holds while it has beats. */
export function beatsText(beats: Beat[], thai: boolean): string {
  return beats
    .map((b) => (thai ? b.promptTh : b.prompt).trim())
    .filter((t) => t !== "")
    .join(" ");
}

/** Turns an ordinary shot into two beats: its motion becomes beat 1 (its length, kept within a beat's
 *  limits) and an empty second beat is added for the cut. */
export function splitIntoBeats(prompt: string, promptTh: string, seconds: number, rules: BeatRules = BEAT_LIMITS): Beat[] {
  const first = Math.min(rules.maxSeconds, Math.max(rules.minSeconds, seconds));
  return [
    { prompt, promptTh, seconds: first },
    { prompt: "", promptTh: "", seconds: Math.max(rules.minSeconds, 4) },
  ];
}

// --- spoken lines must fit their beat (mirrors studio.BeatSaySeconds and scriptwriter.fitBeatsToSay) ---

/** Thai characters a person says in a second: the same guess as SPEECH_CHARS_PER_SECOND in narration.ts
 *  (not imported, so this file stays runnable on its own). */
const SAY_CHARS_PER_SECOND = 11;
/** The pause left after a line, before the cut to the next beat. */
export const SAY_TAIL_SECONDS = 0.3;

/** Seconds a person needs to say a line (white space not counted) plus the pause; 0 for no line. */
export function saySeconds(say?: string): number {
  const n = [...(say ?? "").replace(/\s+/g, "")].length;
  return n === 0 ? 0 : n / SAY_CHARS_PER_SECOND + SAY_TAIL_SECONDS;
}

/** The beat has a line that cannot be said in the beat's seconds. */
export const sayOverflows = (b: Beat): boolean => saySeconds(b.say) > b.seconds + 1e-9;

/**
 * Gives every beat with a line at least the seconds its line needs, taking them from the beats with room
 * to spare so the clip keeps its length. `beats` is null when the lines cannot fit even then (`needed` is
 * what they would take, `total` what the clip has): the lines must be shortened.
 */
export function fitBeatsToSay(
  beats: Beat[],
  minSeconds: number,
): { beats: Beat[] | null; needed: number; total: number } {
  const total = beatsTotal(beats);
  const floor = beats.map((b) => Math.max(minSeconds, Math.ceil(saySeconds(b.say) - 1e-9)));
  const needed = floor.reduce((n, f) => n + f, 0);
  if (needed > total) return { beats: null, needed, total };
  const out = beats.map((b, i) => ({ ...b, seconds: Math.max(b.seconds, floor[i]) }));
  while (beatsTotal(out) > total) {
    let best = -1;
    out.forEach((b, i) => {
      if (b.seconds > floor[i] && (best < 0 || b.seconds - floor[i] > out[best].seconds - floor[best])) best = i;
    });
    if (best < 0) break;
    out[best] = { ...out[best], seconds: out[best].seconds - 1 };
  }
  return { beats: out, needed, total };
}

/** Why a set of beats cannot be saved or made yet; "" when it can. */
export function beatsProblem(beats: Beat[], rules: BeatRules = BEAT_LIMITS): string {
  if (beats.length === 0) return "";
  if (beats.length < rules.min) return "ต้องมีอย่างน้อย 2 จังหวะ";
  if (beats.length > rules.max) return `โมเดลนี้ใส่ได้สูงสุด ${rules.max} จังหวะ`;
  if (beats.some((b) => b.prompt.trim() === "")) return "ทุกจังหวะต้องมีข้อความ English (กด “แปลเป็นอังกฤษ”)";
  if (beats.some((b) => b.seconds < rules.minSeconds || b.seconds > rules.maxSeconds))
    return `แต่ละจังหวะ ${rules.minSeconds}–${rules.maxSeconds} วินาที`;
  if (beatsTotal(beats) > rules.maxTotal) return `รวมกันไม่เกิน ${rules.maxTotal} วินาที`;
  return "";
}
