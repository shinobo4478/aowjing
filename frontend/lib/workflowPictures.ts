// What the workflow does next for the pictures of a video's shots. Pure: no imports, so it
// can be run on its own (scripts/workflowPictures.smoke.mjs).
//
// The rules come from how a draft is written (see scriptwriter/prompt.go):
// - every shot has a STARTING picture;
// - a shot may have an END picture (`endPicturePrompt`, only a pose or position changes),
//   and when it has, the NEXT shot starts from that end picture ("chained"), so the next
//   shot's starting picture is not made at all: it is the previous shot's end picture;
// - an end picture is made from its shot's starting picture, so it waits for it.

export type SlotKind = "start" | "end";

/** What the planner needs to know about a shot. */
export interface PlanShot {
  id: string;
  picturePrompt: string;
  endPicturePrompt: string;
  /** The stored starting / end picture ("" = none). */
  imageId: string;
  endImageId: string;
  /** The shot starts from a pasted link (so it has a picture, just not a stored one). */
  hasImageUrl: boolean;
}

export type SlotStatus = "pending" | "succeeded" | "failed";

/** A picture request that was made for a slot. `imageId` is its first candidate, once succeeded. */
export interface SlotInfo {
  status: SlotStatus;
  imageId: string;
}

export type PlanAction =
  /** Set the shot's starting / end picture to this stored picture (costs nothing). */
  | { type: "assign"; shotId: string; kind: SlotKind; imageId: string }
  /** Ask the image model for the slot's picture (costs a picture). */
  | { type: "request"; shotId: string; kind: SlotKind };

export interface Plan {
  actions: PlanAction[];
  /** Slots that wait for a pending request or for a picture another slot gives. */
  waiting: number;
  /** Slots whose request failed (the owner decides whether to try again). */
  failed: { shotId: string; kind: SlotKind }[];
  /** Every shot has its starting picture and every needed end picture. */
  done: boolean;
}

export const slotKey = (shotId: string, kind: SlotKind) => `shot:${shotId}:${kind}`;

/** The shot starts from the previous shot's end picture instead of a picture of its own. */
export function isChained(shots: PlanShot[], i: number): boolean {
  return i > 0 && needsEnd(shots, i - 1);
}

/** A shot has an end picture to make: a prompt for it, a shot after it to carry on into, and a
 *  STORED starting picture to make it from (a shot that starts from a pasted link is left alone). */
export function needsEnd(shots: PlanShot[], i: number): boolean {
  const s = shots[i];
  return i < shots.length - 1 && s.endPicturePrompt.trim() !== "" && !(s.hasImageUrl && s.imageId === "");
}

const hasStart = (s: PlanShot) => s.imageId !== "" || s.hasImageUrl;

/**
 * What to do now, given the shots as they are and the requests made so far. Run it again
 * after every change: each call only looks one step ahead (an end picture needs its
 * starting picture first, a chained start needs the end picture before it).
 */
export function planPictures(shots: PlanShot[], slots: Record<string, SlotInfo | undefined>): Plan {
  const actions: PlanAction[] = [];
  const failed: Plan["failed"] = [];
  let waiting = 0;
  let done = true;

  const slot = (shot: PlanShot, kind: SlotKind) => {
    const info = slots[slotKey(shot.id, kind)];
    if (!info) {
      actions.push({ type: "request", shotId: shot.id, kind });
    } else if (info.status === "pending") {
      waiting++;
    } else if (info.status === "succeeded" && info.imageId !== "") {
      actions.push({ type: "assign", shotId: shot.id, kind, imageId: info.imageId });
    } else {
      failed.push({ shotId: shot.id, kind });
    }
  };

  shots.forEach((shot, i) => {
    if (!hasStart(shot)) {
      done = false;
      if (isChained(shots, i)) {
        const prevEnd = shots[i - 1].endImageId;
        if (prevEnd !== "") actions.push({ type: "assign", shotId: shot.id, kind: "start", imageId: prevEnd });
        else waiting++; // the previous shot's end picture comes first
      } else {
        slot(shot, "start");
      }
    }
    if (needsEnd(shots, i) && shot.endImageId === "") {
      done = false;
      if (hasStart(shot)) slot(shot, "end");
      else waiting++; // its starting picture comes first
    }
  });

  return { actions, waiting, failed, done };
}

/**
 * How many pictures the image model will be asked for in all, from the shots as they are
 * now: the starting pictures that are not chained, and the end pictures. Used for the price
 * the owner confirms. (A chained start costs nothing: it is the previous end picture.)
 */
export function countPictures(shots: PlanShot[]): number {
  let n = 0;
  shots.forEach((shot, i) => {
    if (!hasStart(shot) && !isChained(shots, i)) n++;
    if (needsEnd(shots, i) && shot.endImageId === "") n++;
  });
  return n;
}

/** A cast member as far as choosing who goes into a picture is concerned. */
export interface CastPick {
  id: string;
  role: string;
  /** How many pictures of it the request would carry. */
  pictureCount: number;
}

/**
 * Which cast members go into the shot pictures, within the request's picture limit. The style
 * reference always rides along and so does the profile's lead character (whether or not the
 * workflow's Caster step added anyone: the lead is usually the profile's own, which the Caster does
 * not propose again, and without its picture "the lead character" in a prompt has no face); then
 * the members added in this workflow (`preferred`). With no `preferred` (the step was skipped)
 * it is the lead and the style reference. Members that would not fit are left out, in that order of
 * priority.
 */
export function pickCastIds(members: CastPick[], preferred: string[] | null, budget: number): string[] {
  const usable = members.filter((m) => m.pictureCount > 0);
  const rank = (m: CastPick): number => {
    if (m.role === "style") return 0;
    if (m.role === "hero") return 1;
    if (preferred && preferred.includes(m.id)) return 2;
    return -1; // not wanted
  };
  const ordered = usable.filter((m) => rank(m) >= 0).sort((a, b) => rank(a) - rank(b));
  const out: string[] = [];
  let used = 0;
  for (const m of ordered) {
    if (used + m.pictureCount > budget) continue;
    out.push(m.id);
    used += m.pictureCount;
  }
  return out;
}

/**
 * True when a picture prompt frames the lead character tightly ("Close framing on the lead
 * character's face…", "Close-up of the lead character…"). Other characters and objects are not in
 * such a frame, and sending their pictures anyway makes the model pull them in (a close-up of the
 * lead came back as the co-star's face), so only the lead and the style reference go along.
 */
export function isCloseOnLead(prompt: string): boolean {
  const close = /\b(?:extreme\s+)?close(?:[- ]?up|\s+framing|\s+on|\s+view)\b|\bface\b|\bportrait\b/i.test(prompt);
  return close && /\blead character\b/i.test(prompt);
}

/** Words in front of a Thai name that the prompts often drop ("น้องเชื้อโรค" is written "เชื้อโรค"). */
const NAME_PREFIXES = ["น้อง", "พี่", "คุณ", "เจ้า", "ลุง", "ป้า", "ตัว"];

/** The ways a member's name may appear in a prompt: the whole name, each part of it ("Mali (cat)" →
 *  "Mali", "cat"), and each of those without a leading "น้อง", "พี่"... Lower-cased, at least 2 characters. */
export function nameVariants(name: string): string[] {
  const out = new Set<string>();
  const add = (s: string) => {
    const t = s.trim().toLowerCase();
    if (t.length >= 2) out.add(t);
  };
  for (const part of [name, ...name.split(/[()\s,/·-]+/)]) {
    add(part);
    const p = part.trim();
    for (const prefix of NAME_PREFIXES) {
      if (p.startsWith(prefix) && p.length > prefix.length) add(p.slice(prefix.length));
    }
  }
  return [...out];
}

/** True when any of the prompts names the member (the Thai twin of a prompt uses the names). */
export function isNamedIn(name: string, ...prompts: string[]): boolean {
  const text = prompts.join("\n").toLowerCase();
  return nameVariants(name).some((v) => text.includes(v));
}

/**
 * The noun a member's English note is about: the last long word before "with / that / wearing / in /
 * on / has / of" or a comma, e.g. "Small spacecraft with a round body" gives "spacecraft". The writer
 * refers to a prop or a co-star by such a plain noun (never by its Thai name), so the name alone
 * never matches.
 */
export function noteHeadNoun(note: string): string {
  const head = note.toLowerCase().split(/\b(?:with|that|who|wearing|in|on|holding|has|of)\b|[,.;(]/)[0] ?? "";
  const words = head.match(/[a-z]{4,}/g) ?? [];
  return words.length > 0 ? words[words.length - 1] : "";
}

/** True when a prompt names the member: by its name, or by the plain noun its note is about. */
export function memberNamedIn(m: { name: string; note?: string; callName?: string }, ...prompts: string[]): boolean {
  if (isNamedIn(m.name, ...prompts)) return true;
  // The call name is the very words the writer was told to use for this member.
  const call = (m.callName ?? "").trim().toLowerCase();
  if (call !== "" && prompts.join("\n").toLowerCase().includes(call)) return true;
  const noun = noteHeadNoun(m.note ?? "");
  return noun !== "" && new RegExp("\\b" + noun + "s?\\b", "i").test(prompts.join("\n"));
}

/** A cast member as far as "is it in THIS shot's picture" is concerned. */
export interface ShotCastMember {
  id: string;
  role: string;
  name: string;
  /** The member's English note (optional): its noun counts as naming it. */
  note?: string;
  /** Its call name (optional): the words the English prompts use for it. */
  callName?: string;
}

/**
 * Of the members chosen for the film, the ones that go into ONE shot's picture. The style reference
 * always goes. A co-star or a prop goes only when the shot's own picture prompt names it: sending a
 * member the shot does not mention makes the model draw it anyway (a germ that only appears in shot
 * 3 turned up in shot 1). The lead goes when the prompt names it ("the lead character" in English,
 * or its name) AND ALSO when the prompt names no one else (an unnamed protagonist is still the lead);
 * it stays out when the shot names only other members, because a shot of the co-star alone must
 * not get the lead's face drawn in. Whoever the owner wants in a picture the prompt does not name
 * can be ticked in that shot's own picture dialog.
 */
export function castForShot(ids: string[], members: ShotCastMember[], ...prompts: string[]): string[] {
  const byId = new Map(members.map((m) => [m.id, m]));
  const text = prompts.join("\n");
  // The members other than the lead that this shot names.
  const present = ids.filter((id) => {
    const m = byId.get(id);
    return m !== undefined && m.role !== "style" && m.role !== "hero" && memberNamedIn(m, text);
  });
  return ids.filter((id) => {
    const m = byId.get(id);
    if (!m) return false;
    if (m.role === "style") return true;
    if (m.role === "hero") return /\blead character\b/i.test(text) || memberNamedIn(m, text) || present.length === 0;
    return present.includes(id);
  });
}
