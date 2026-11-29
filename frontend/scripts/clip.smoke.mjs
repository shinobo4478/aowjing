// Checks the length/price helper of lib/clip.ts: node --experimental-strip-types scripts/clip.smoke.mjs
import assert from "node:assert/strict";
import { lipsyncSeconds, shotClipInfo } from "../lib/clip.ts";

const omni = { key: "omnihuman-1.5", label: "OmniHuman", resolution: "720p", usdPerSecond: 0.16, takesPrompt: true, leadInMs: 400, maxSeconds: 15 };
const voice = (ms) => ({ durationMs: ms });

// the length follows the audio, rounded up, never under 3 s (same rule as studio.LipsyncSeconds)
assert.equal(lipsyncSeconds(1200), 3);
assert.equal(lipsyncSeconds(3000), 3);
assert.equal(lipsyncSeconds(3001), 4);
assert.equal(lipsyncSeconds(8400), 9);

// an ordinary shot: the typed length at the video model's price
let i = shotClipInfo({ lipsyncModel: "", seconds: 5, voice: null }, [omni], 0.084, 6);
assert.deepEqual([i.talking, i.seconds, i.problem], [false, 6, ""]);
assert.ok(Math.abs(i.usd - 0.504) < 1e-9);
assert.equal(shotClipInfo({ lipsyncModel: "", seconds: 5, voice: null }, [omni], undefined).usd, undefined);

// a talking shot: the audio's length at its own price, and what is missing
i = shotClipInfo({ lipsyncModel: "omnihuman-1.5", seconds: 5, voice: voice(8400) }, [omni], 0.084);
// 8.4 s of voice + 0.4 s of lead-in = 8.8 s, billed up to 9 s
assert.deepEqual([i.talking, i.seconds, i.problem], [true, 9, ""]);
assert.ok(Math.abs(i.usd - 1.44) < 1e-9);
// 5.723 s + 0.4 s = 6.123 s, up to 7 s
assert.equal(shotClipInfo({ lipsyncModel: "omnihuman-1.5", seconds: 5, voice: voice(5723) }, [omni], 0.084).seconds, 7);
i = shotClipInfo({ lipsyncModel: "omnihuman-1.5", seconds: 5, voice: null }, [omni], 0.084);
assert.ok(i.talking && i.problem !== "" && i.usd === undefined);
i = shotClipInfo({ lipsyncModel: "omnihuman-1.5", seconds: 5, voice: voice(14700) }, [omni], 0.084); // + lead-in is over 15 s
assert.ok(i.problem !== "" && i.usd === undefined);
i = shotClipInfo({ lipsyncModel: "gone", seconds: 5, voice: voice(4000) }, [omni], 0.084);
assert.equal(i.usd, undefined); // an unknown model has no price rather than a wrong one

console.log("clip.smoke: ok");
