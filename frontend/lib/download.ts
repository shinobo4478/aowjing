/** A file name from a label: letters (Thai too), digits, spaces become "-", nothing else. */
export function fileNameFrom(label: string, fallback = "picture"): string {
  const name = label
    .trim()
    .replace(/[\\/:*?"<>|,]+/g, " ")
    .replace(/\s+/g, "-")
    .slice(0, 80);
  return name || fallback;
}

const EXT: Record<string, string> = { "image/jpeg": "jpg", "image/png": "png", "image/webp": "webp", "image/gif": "gif" };

/**
 * Saves a picture to the owner's computer. The API is on another origin, so <a download> would only
 * open it: the picture is fetched with the session cookie and saved from a blob. A pasted link that
 * refuses to be fetched (another site's CORS) is opened in a new tab instead, where it can be saved.
 */
export async function downloadPicture(src: string, label: string): Promise<void> {
  try {
    const r = await fetch(src, { credentials: "include" });
    if (!r.ok) throw new Error(`http ${r.status}`);
    const blob = await r.blob();
    const ext = EXT[blob.type] ?? "jpg";
    const url = URL.createObjectURL(blob);
    const a = document.createElement("a");
    a.href = url;
    a.download = `${fileNameFrom(label)}.${ext}`;
    document.body.appendChild(a);
    a.click();
    a.remove();
    setTimeout(() => URL.revokeObjectURL(url), 10_000);
  } catch {
    window.open(src, "_blank", "noopener");
  }
}
