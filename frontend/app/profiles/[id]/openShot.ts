/** Unfold a shot's card and scroll to it (ShotCard listens for the event). */
export function openShot(shotId: string): void {
  window.dispatchEvent(new CustomEvent("shot-open", { detail: shotId }));
  setTimeout(() => document.getElementById(`shot-${shotId}`)?.scrollIntoView({ behavior: "smooth", block: "start" }), 80);
}
