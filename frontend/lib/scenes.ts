import type { Shot, Video, VideoScene } from "./types";

/** The place a shot is made in: its own scene when it has one, else the video's (the single scene of a video
 *  that happens in one place, or an older one). `imageId` is the picture of the place to send along ("" when
 *  none); `scene` is the scene row of the shot, undefined when it uses the video's. */
export function sceneOfShot(
  shot: Pick<Shot, "sceneId">,
  video: Pick<Video, "scene" | "sceneTh">,
  scenes: VideoScene[],
): { text: string; textTh: string; imageId: string; scene?: VideoScene; label: string } {
  const own = shot.sceneId ? scenes.find((s) => s.id === shot.sceneId) : undefined;
  if (own) {
    return { text: own.scene.trim(), textTh: own.sceneTh.trim(), imageId: own.imageId, scene: own, label: sceneLabel(own, scenes) };
  }
  return { text: video.scene.trim(), textTh: video.sceneTh.trim(), imageId: "", label: "ฉากหลัก" };
}

/** A short name for a scene: its label, else "ฉาก N" by position. */
export function sceneLabel(scene: VideoScene, scenes: VideoScene[]): string {
  if (scene.name.trim() !== "") return scene.name.trim();
  const i = scenes.findIndex((s) => s.id === scene.id);
  return `ฉาก ${(i < 0 ? scene.position : i + 1).toString()}`;
}
