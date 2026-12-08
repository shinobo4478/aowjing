// Picks the files a code film import needs out of a whole folder chosen in the browser
// (<input webkitdirectory> gives every file under it, with a path like "mars-water/out/video.mp4").
// Only files at the folder's TOP level count: out/video.mp4 is the picture without sound,
// the finished film is <folder>.mp4 beside build.sh.

export interface PickedFile {
  name: string;
  /** "mars-water/mars-water.mp4" (the browser's webkitRelativePath). */
  webkitRelativePath: string;
  size: number;
}

export interface FilmPick<F extends PickedFile> {
  folder: string;
  video?: F;
  poster?: F;
  cover?: F;
  srt?: F;
  treatment?: F;
  facts?: F;
  credits?: F;
  /** The top-level mp4 files when more than one was there (the screen says which was taken). */
  otherVideos: F[];
}

const lower = (s: string) => s.toLowerCase();

export function pickFilmFiles<F extends PickedFile>(files: F[]): FilmPick<F> {
  const folder = files[0]?.webkitRelativePath.split("/")[0] ?? "";
  const top = files.filter((f) => {
    const parts = f.webkitRelativePath.split("/");
    return parts.length === 2 && parts[0] === folder;
  });
  const named = (...names: string[]) => top.find((f) => names.includes(lower(f.name)));

  const mp4s = top.filter((f) => lower(f.name).endsWith(".mp4"));
  const video =
    mp4s.find((f) => lower(f.name) === lower(folder) + ".mp4") ??
    [...mp4s].sort((a, b) => b.size - a.size)[0];

  const srts = top
    .filter((f) => lower(f.name).endsWith(".srt"))
    .sort((a, b) => a.name.localeCompare(b.name));
  const srt = srts.find((f) => lower(f.name).startsWith("subtitles_th")) ?? srts[0];

  return {
    folder,
    video,
    poster: named("poster.jpg", "poster.jpeg", "poster.png"),
    cover: named("cover.jpg", "cover.jpeg", "cover.png"),
    srt,
    treatment: named("treatment.md"),
    facts: named("facts.md"),
    credits: named("credits", "credits.md", "credits.txt"),
    otherVideos: mp4s.filter((f) => f !== video),
  };
}

/** "1:00" from milliseconds. */
export function formatFilmLength(ms: number) {
  const s = Math.round(ms / 1000);
  return `${Math.floor(s / 60)}:${String(s % 60).padStart(2, "0")}`;
}

/** "8.5 MB" */
export function formatMB(bytes: number) {
  return `${(bytes / 1024 / 1024).toFixed(1)} MB`;
}
