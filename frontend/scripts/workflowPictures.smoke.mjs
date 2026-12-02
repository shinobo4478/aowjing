// Smoke test for lib/workflowPictures.ts: the order in which a workflow asks for the pictures
// of a video's shots. No test framework is installed, so it runs on plain node:
//   node --experimental-strip-types scripts/workflowPictures.smoke.mjs
// Exit code 1 when a case fails.
import { castForShot, noteHeadNoun, countPictures, isChained, isCloseOnLead, nameVariants, needsEnd, pickCastIds, planPictures, slotKey } from "../lib/workflowPictures.ts";

const shot = (id, over = {}) => ({
  id, picturePrompt: `picture of ${id}`, endPicturePrompt: "", imageId: "", endImageId: "", hasImageUrl: false, ...over,
});

let failures = 0;
function check(name, got, want) {
  const g = JSON.stringify(got);
  const w = JSON.stringify(want);
  if (g !== w) {
    failures++;
    console.error(`FAIL ${name}\n  got:  ${g}\n  want: ${w}`);
  } else {
    console.log(`ok   ${name}`);
  }
}

// Three shots, no ends: three independent starting pictures, all requested at once.
{
  const shots = [shot("a"), shot("b"), shot("c")];
  const p = planPictures(shots, {});
  check("no ends: every start is requested", p.actions, [
    { type: "request", shotId: "a", kind: "start" },
    { type: "request", shotId: "b", kind: "start" },
    { type: "request", shotId: "c", kind: "start" },
  ]);
  check("no ends: not done, nothing waiting", [p.done, p.waiting, p.failed], [false, 0, []]);
  check("no ends: price counts 3", countPictures(shots), 3);
}

// Shot a chains into b (a has an end prompt). b has no picture of its own: it waits for a's end.
{
  const shots = [shot("a", { endPicturePrompt: "Only the pose changes." }), shot("b"), shot("c")];
  check("chained flags", [isChained(shots, 0), isChained(shots, 1), isChained(shots, 2), needsEnd(shots, 0), needsEnd(shots, 2)], [false, true, false, true, false]);
  check("a chain costs a start, an end and c's start (b is free)", countPictures(shots), 3);

  // Round 1: a's start and c's start are asked for; a's end waits for a's start; b waits for a's end.
  let p = planPictures(shots, {});
  check("round 1", p.actions, [
    { type: "request", shotId: "a", kind: "start" },
    { type: "request", shotId: "c", kind: "start" },
  ]);
  check("round 1 waiting (a end, b start)", p.waiting, 2);

  // Round 2: a's start request succeeded and was assigned; c is still pending.
  const withStarts = [shot("a", { endPicturePrompt: "Only the pose changes.", imageId: "IMG-A" }), shot("b"), shot("c")];
  p = planPictures(withStarts, {
    [slotKey("a", "start")]: { status: "succeeded", imageId: "IMG-A" },
    [slotKey("c", "start")]: { status: "pending", imageId: "" },
  });
  check("round 2: a's end can be requested now", p.actions, [{ type: "request", shotId: "a", kind: "end" }]);
  check("round 2: b waits, c pending", p.waiting, 2);

  // Round 3: a's end succeeded: assign it to a; b is still unassigned (needs a's end stored first).
  p = planPictures(withStarts, {
    [slotKey("a", "end")]: { status: "succeeded", imageId: "IMG-A-END" },
    [slotKey("c", "start")]: { status: "succeeded", imageId: "IMG-C" },
  });
  check("round 3: assign a's end and c's start", p.actions, [
    { type: "assign", shotId: "a", kind: "end", imageId: "IMG-A-END" },
    { type: "assign", shotId: "c", kind: "start", imageId: "IMG-C" },
  ]);

  // Round 4: a's end is stored: b's start becomes that same picture, at no cost.
  const withEnd = [shot("a", { endPicturePrompt: "Only the pose changes.", imageId: "IMG-A", endImageId: "IMG-A-END" }), shot("b"), shot("c", { imageId: "IMG-C" })];
  p = planPictures(withEnd, {});
  check("round 4: b starts from a's end picture", p.actions, [{ type: "assign", shotId: "b", kind: "start", imageId: "IMG-A-END" }]);

  // Done.
  const all = [shot("a", { endPicturePrompt: "x", imageId: "1", endImageId: "2" }), shot("b", { imageId: "2" }), shot("c", { imageId: "3" })];
  p = planPictures(all, {});
  check("done", [p.done, p.actions, p.waiting], [true, [], 0]);
}

// A chain of three: b also has an end, which needs b's start (= a's end) first.
{
  const shots = [shot("a", { endPicturePrompt: "x", imageId: "1", endImageId: "2" }), shot("b", { endPicturePrompt: "y" }), shot("c")];
  let p = planPictures(shots, {});
  check("chain of 3: b start assigned, b end waits, c waits", [p.actions, p.waiting], [[{ type: "assign", shotId: "b", kind: "start", imageId: "2" }], 2]);
  const next = [shot("a", { endPicturePrompt: "x", imageId: "1", endImageId: "2" }), shot("b", { endPicturePrompt: "y", imageId: "2" }), shot("c")];
  p = planPictures(next, {});
  check("chain of 3: now b's end is requested", p.actions, [{ type: "request", shotId: "b", kind: "end" }]);
}

// The last shot never has an end picture, even with a prompt left over.
{
  const shots = [shot("a", { imageId: "1" }), shot("b", { imageId: "2", endPicturePrompt: "leftover" })];
  check("the last shot's end prompt is ignored", [needsEnd(shots, 1), planPictures(shots, {}).done], [false, true]);
}

// A failed request is reported, never silently retried (a retry costs again).
{
  const shots = [shot("a"), shot("b", { imageId: "2" })];
  const p = planPictures(shots, { [slotKey("a", "start")]: { status: "failed", imageId: "" } });
  check("failed slot", [p.actions, p.failed, p.done], [[], [{ shotId: "a", kind: "start" }], false]);
}

// A shot that starts from a pasted link has its picture; it is not requested.
{
  const shots = [shot("a", { hasImageUrl: true }), shot("b")];
  check("a link counts as a starting picture", planPictures(shots, {}).actions, [{ type: "request", shotId: "b", kind: "start" }]);
}

// A shot that starts from a pasted link cannot get an end picture made from it.
{
  const shots = [shot("a", { hasImageUrl: true, endPicturePrompt: "x" }), shot("b")];
  check("a link start has no end picture to make", [needsEnd(shots, 0), planPictures(shots, {}).actions], [false, [{ type: "request", shotId: "b", kind: "start" }]]);
}

// Who goes into the pictures: the style reference and the profile's lead always, then the workflow's members, within the limit.
{
  const m = [
    { id: "style", role: "style", pictureCount: 1 },
    { id: "lead", role: "hero", pictureCount: 1 },
    { id: "new-costar", role: "costar", pictureCount: 1 },
    { id: "new-prop", role: "prop", pictureCount: 1 },
    { id: "old-prop", role: "prop", pictureCount: 2 },
    { id: "empty", role: "costar", pictureCount: 0 },
  ];
  // The Caster added a co-star and a prop; the lead is the profile's own and must still be in every picture.
  check("the profile's lead stays when the Caster added others", pickCastIds(m, ["new-costar", "new-prop"], 5), ["style", "lead", "new-costar", "new-prop"]);
  check("skipped: the lead + style", pickCastIds(m, null, 5), ["style", "lead"]);
  check("the limit drops what does not fit, not the lead", pickCastIds(m, ["new-costar", "new-prop"], 2), ["style", "lead"]);
  check("no one with no picture", pickCastIds(m, ["empty"], 5), ["style", "lead"]);
}

// A tight frame on the lead sends no other character or object.
{
  check("close framing on the lead", isCloseOnLead("Close framing on the lead character's face as she turns her head, three bottles behind her shoulder."), true);
  check("close-up of the lead", isCloseOnLead("Close-up of the lead character holding the cup."), true);
  check("medium shot with two people", isCloseOnLead("Medium shot of the lead character beside the training partner."), false);
  check("close-up of an object", isCloseOnLead("Close-up of the bottle on the bench."), false);
}

if (failures > 0) {
  console.error(`${failures} case(s) failed`);
  process.exit(1);
}
console.log("all cases passed");

// A shot's picture carries only who it names (plus the lead and the style frame).
{
  const members = [
    { id: "style", role: "style", name: "Style" },
    { id: "bear", role: "hero", name: "น้องหมี" },
    { id: "germ", role: "costar", name: "น้องเชื้อโรค (สีเขียว)" },
    { id: "brush", role: "prop", name: "แปรงสีฟัน" },
  ];
  const ids = ["style", "bear", "germ", "brush"];
  check("a shot that never names the germ leaves it out", castForShot(ids, members, "หมีตัวกลมๆ ใส่ชุดนอนยืนหน้าอ่างล้างหน้า", "A round bear in star pyjamas at the sink."), ["style", "bear"]);
  check("the Thai name with its title dropped still counts", castForShot(ids, members, "เชื้อโรคโผล่ขึ้นมาจากอ่างล้างหน้า", ""), ["style", "germ"]);
  check("a named prop comes along", castForShot(ids, members, "หมีหยิบแปรงสีฟัน", ""), ["style", "bear", "brush"]);
  check("a part of the name in brackets counts", castForShot(ids, members, "ตัวสีเขียวยืนบนขอบอ่าง", ""), ["style", "germ"]);
  check("an unknown id is dropped", castForShot(["ghost", "bear"], members, ""), ["bear"]);
  check("name variants", nameVariants("น้องเชื้อโรค (สีเขียว)").includes("เชื้อโรค"), true);
}

// Two similar characters are told apart by their call names (the words the writer was told to use).
{
  const sisters = [
    { id: "elder", role: "hero", name: "มะลิ", callName: "the older sister" },
    { id: "younger", role: "costar", name: "ดอกไม้", callName: "the younger sister" },
  ];
  const both = ["elder", "younger"];
  check("only the younger sister is named", castForShot(both, sisters, "The younger sister laughs at the table."), ["younger"]);
  check("only the older sister is named", castForShot(both, sisters, "The older sister waves."), ["elder"]);
  check("both are named", castForShot(both, sisters, "The older sister hugs the younger sister."), ["elder", "younger"]);
  check("a call name is matched without case", castForShot(both, sisters, "THE YOUNGER SISTER sits."), ["younger"]);
}

// A shot of the co-star alone does not get the lead's face; an unnamed protagonist still does.
{
  const members = [
    { id: "style", role: "style", name: "Style" },
    { id: "bear", role: "hero", name: "น้องหมี" },
    { id: "germ", role: "costar", name: "น้องเชื้อโรค" },
  ];
  const ids = ["style", "bear", "germ"];
  check("co-star alone: no lead", castForShot(ids, members, "เชื้อโรคตัวเขียวนั่งบนขอบอ่าง", "A small green germ sits on the sink edge."), ["style", "germ"]);
  check("lead and co-star together", castForShot(ids, members, "หมีมองเชื้อโรค", ""), ["style", "bear", "germ"]);
  check("the lead named by its role word", castForShot(ids, members, "", "The lead character brushes slowly."), ["style", "bear"]);
  check("the lead named by its role word beside the co-star", castForShot(ids, members, "เชื้อโรคมองขึ้น", "The germ looks up at the lead character."), ["style", "bear", "germ"]);
  check("nobody named: the lead stays", castForShot(ids, members, "ห้องน้ำตอนกลางคืน", "A bathroom at night."), ["style", "bear"]);
}

// A prop the writer calls by a plain noun ("spacecraft") still counts as named, through its note.
{
  const members = [
    { id: "style", role: "style", name: "Style" },
    { id: "craft", role: "prop", name: "ยานวอยเอเจอร์จำลอง", note: "Small spacecraft with a round body, two flat side panels, one dish antenna" },
    { id: "bottle", role: "prop", name: "กระติก", note: "Green water bottle with the cap open" },
  ];
  const ids = ["style", "craft", "bottle"];
  check("the note's noun names the prop", castForShot(ids, members, "A small spacecraft with two side panels sits beside Earth.", ""), ["style", "craft"]);
  check("another prop's noun stays out", castForShot(ids, members, "A big blue circle representing Earth.", ""), ["style"]);
  check("a word inside another word does not count", castForShot(ids, members, "A spacecraftsman waves.", ""), ["style"]);
  check("the head noun of the note", noteHeadNoun("Small spacecraft with a round body"), "spacecraft");
}
