// Smoke test for lib/beats.ts (no test framework is installed):
//   node --experimental-strip-types scripts/beats.smoke.mjs
import { BEAT_LIMITS, beatsProblem, beatsText, beatsTotal, splitIntoBeats } from "../lib/beats.ts";

let failed = 0;
function check(name, got, want) {
  const ok = JSON.stringify(got) === JSON.stringify(want);
  if (!ok) failed++;
  console.log(`${ok ? "ok  " : "FAIL"} ${name}${ok ? "" : `\n  got:  ${JSON.stringify(got)}\n  want: ${JSON.stringify(want)}`}`);
}

const two = [
  { prompt: "The bear leans over the sink.", promptTh: "หมีชะโงกดูอ่าง", seconds: 4 },
  { prompt: "Cut to a low camera inside the sink.", promptTh: "ตัดไปกล้องต่ำในอ่าง", seconds: 5 },
];
check("total", beatsTotal(two), 9);
check("english text joined", beatsText(two, false), "The bear leans over the sink. Cut to a low camera inside the sink.");
check("thai text joined", beatsText(two, true), "หมีชะโงกดูอ่าง ตัดไปกล้องต่ำในอ่าง");
check("two good beats have no problem", beatsProblem(two), "");
check("no beats have no problem", beatsProblem([]), "");
check("one beat is a problem", beatsProblem([two[0]]) !== "", true);
check("an empty English beat is a problem", beatsProblem([two[0], { ...two[1], prompt: " " }]) !== "", true);
check("a beat that is too short", beatsProblem([two[0], { ...two[1], seconds: 2 }]) !== "", true);
check("a total over 30", beatsProblem([{ ...two[0], seconds: 15 }, { ...two[1], seconds: 15 }, { ...two[1], seconds: 3 }]) !== "", true);
const split = splitIntoBeats("walks to the sink", "เดินไปที่อ่าง", 5);
check("splitting keeps the motion as beat 1 and adds an empty beat 2", [split.length, split[0].prompt, split[0].seconds, split[1].prompt], [2, "walks to the sink", 5, ""]);
check("splitting keeps beat 1 within a beat's limits", [splitIntoBeats("a", "", 25)[0].seconds, splitIntoBeats("a", "", 1)[0].seconds], [BEAT_LIMITS.maxSeconds, BEAT_LIMITS.minSeconds]);

if (failed > 0) {
  console.error(`${failed} case(s) failed`);
  process.exit(1);
}
console.log("all cases passed");
