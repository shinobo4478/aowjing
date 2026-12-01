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
export function splitIntoBeats(prompt: string, promptTh: string, seconds: number): Beat[] {
  const first = Math.min(BEAT_LIMITS.maxSeconds, Math.max(BEAT_LIMITS.minSeconds, seconds));
  return [
    { prompt, promptTh, seconds: first },
    { prompt: "", promptTh: "", seconds: 4 },
  ];
}

/** Why a set of beats cannot be saved or made yet; "" when it can. */
export function beatsProblem(beats: Beat[]): string {
  if (beats.length === 0) return "";
  if (beats.length < BEAT_LIMITS.min) return "ต้องมีอย่างน้อย 2 จังหวะ";
  if (beats.some((b) => b.prompt.trim() === "")) return "ทุกจังหวะต้องมีข้อความ English (กด “แปลเป็นอังกฤษ”)";
  if (beats.some((b) => b.seconds < BEAT_LIMITS.minSeconds || b.seconds > BEAT_LIMITS.maxSeconds))
    return `แต่ละจังหวะ ${BEAT_LIMITS.minSeconds}–${BEAT_LIMITS.maxSeconds} วินาที`;
  if (beatsTotal(beats) > BEAT_LIMITS.maxTotal) return `รวมกันไม่เกิน ${BEAT_LIMITS.maxTotal} วินาที`;
  return "";
}
