// Smoke test for lib/codeFilm.ts (no test framework is installed):
//   node --experimental-strip-types scripts/codeFilm.smoke.mjs
import { formatFilmLength, formatMB, pickFilmFiles } from "../lib/codeFilm.ts";

let failed = 0;
function check(name, got, want) {
  const ok = JSON.stringify(got) === JSON.stringify(want);
  if (!ok) failed++;
  console.log(`${ok ? "ok  " : "FAIL"} ${name}${ok ? "" : `\n  got:  ${JSON.stringify(got)}\n  want: ${JSON.stringify(want)}`}`);
}
const f = (path, size = 10) => ({ name: path.split("/").pop(), webkitRelativePath: path, size });

// The real mars-water folder, as the browser lists it (some files).
const mars = [
  f("mars-water/build.sh"),
  f("mars-water/CREDITS"),
  f("mars-water/FACTS.md"),
  f("mars-water/TREATMENT.md"),
  f("mars-water/mars-water.mp4", 8_956_089),
  f("mars-water/out/video.mp4", 20_000_000),
  f("mars-water/poster.jpg"),
  f("mars-water/cover.jpg"),
  f("mars-water/cover.js"),
  f("mars-water/storyboard.jpg"),
  f("mars-water/subtitles_th.srt"),
  f("mars-water/stills/t_0.00.jpg"),
  f("mars-water/fonts/OFL-Jost.txt"),
];
const p = pickFilmFiles(mars);
const name = (x) => x?.webkitRelativePath ?? null;
check("folder", p.folder, "mars-water");
check("the finished film, not out/video.mp4", name(p.video), "mars-water/mars-water.mp4");
check("poster", name(p.poster), "mars-water/poster.jpg");
check("cover.jpg, never cover.js", name(p.cover), "mars-water/cover.jpg");
check("srt", name(p.srt), "mars-water/subtitles_th.srt");
check("treatment / facts / credits", [name(p.treatment), name(p.facts), name(p.credits)], [
  "mars-water/TREATMENT.md",
  "mars-water/FACTS.md",
  "mars-water/CREDITS",
]);
check("no other top-level mp4", p.otherVideos.length, 0);

// No <folder>.mp4: the largest top-level mp4; several srt files: subtitles_th first.
const other = pickFilmFiles([
  f("moon/a.mp4", 5),
  f("moon/final.mp4", 50),
  f("moon/subtitles_en.srt"),
  f("moon/subtitles_th.srt"),
  f("moon/out/huge.mp4", 999),
]);
check("largest top-level mp4", name(other.video), "moon/final.mp4");
check("other mp4 listed", other.otherVideos.map(name), ["moon/a.mp4"]);
check("Thai subtitles preferred", name(other.srt), "moon/subtitles_th.srt");
check("missing files are undefined", [other.poster, other.cover, other.treatment, other.credits], [undefined, undefined, undefined, undefined]);
check("an empty pick", pickFilmFiles([]).video, undefined);

check("length", formatFilmLength(60000), "1:00");
check("length rounds", formatFilmLength(75400), "1:15");
check("MB", formatMB(8_956_089), "8.5 MB");

if (failed) {
  console.log(`${failed} failed`);
  process.exit(1);
}
console.log("all ok");
