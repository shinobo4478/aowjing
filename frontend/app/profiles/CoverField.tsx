"use client";

import { useEffect, useRef, useState } from "react";
import { App, Button, Typography, Upload } from "antd";
import { ApiError, imageSrc, removeProfileCover, setProfileCover } from "@/lib/api";
import type { Profile } from "@/lib/types";

/** What the owner did with the cover in the form: picked a new picture, or removed
 *  the current one. Applied after the profile itself is saved. */
export interface CoverChange {
  file: File | null;
  remove: boolean;
}

export const NO_COVER_CHANGE: CoverChange = { file: null, remove: false };

const MAX_BYTES = 4 << 20; // mirrors maxCoverBytes in backend/internal/profiles/cover.go

/** The problem with a picked file, or null. The server checks the size in pixels. */
export function coverFileError(file: File): string | null {
  if (file.type !== "image/jpeg" && file.type !== "image/png") return "Use a JPG or PNG picture.";
  if (file.size > MAX_BYTES) return `The picture is too large; a cover can be at most ${MAX_BYTES >> 20} MB.`;
  return null;
}

/**
 * The cover of a profile in its form: the picture shown beside the colour stripe in
 * the Profiles list and cards. A picked file is previewed and sent when the form is
 * saved (so Cancel changes nothing); "Remove" clears the current one.
 */
export default function CoverField({
  coverImageId,
  onChange,
}: {
  /** The stored cover ("" = none). */
  coverImageId: string;
  onChange: (change: CoverChange) => void;
}) {
  const { message } = App.useApp();
  const [picked, setPicked] = useState<{ file: File; preview: string } | null>(null);
  const [removed, setRemoved] = useState(false);

  // A preview URL holds the file in memory until revoked.
  const pickedRef = useRef(picked);
  useEffect(() => {
    pickedRef.current = picked;
  }, [picked]);
  useEffect(
    () => () => {
      if (pickedRef.current) URL.revokeObjectURL(pickedRef.current.preview);
    },
    [],
  );

  function pick(file: File) {
    const problem = coverFileError(file);
    if (problem) {
      message.error(problem);
      return;
    }
    if (picked) URL.revokeObjectURL(picked.preview);
    setPicked({ file, preview: URL.createObjectURL(file) });
    setRemoved(false);
    onChange({ file, remove: false });
  }

  function clear() {
    if (picked) URL.revokeObjectURL(picked.preview);
    setPicked(null);
    setRemoved(coverImageId !== "");
    onChange({ file: null, remove: coverImageId !== "" });
  }

  const shown = picked ? picked.preview : removed || coverImageId === "" ? "" : imageSrc(coverImageId);

  return (
    <div style={{ marginBottom: 24 }}>
      <Typography.Text>Cover picture (optional)</Typography.Text>
      <div style={{ display: "flex", gap: 16, alignItems: "center", flexWrap: "wrap", marginTop: 6 }}>
        <div
          style={{
            width: 160,
            height: 90,
            borderRadius: 12,
            overflow: "hidden",
            border: shown ? "1px solid var(--acmp-rule)" : "1px dashed var(--acmp-dashed)",
            display: "flex",
            alignItems: "center",
            justifyContent: "center",
            background: "var(--acmp-inset)",
          }}
        >
          {shown ? (
            // A local blob: URL or the API's own picture, which next/image cannot optimize.
            // eslint-disable-next-line @next/next/no-img-element
            <img src={shown} alt="Cover preview" style={{ width: "100%", height: "100%", objectFit: "cover" }} />
          ) : (
            <Typography.Text type="secondary" style={{ fontSize: 12, textAlign: "center", padding: 8 }}>
              No cover: the first picture of the latest video is used, else the stripe alone
            </Typography.Text>
          )}
        </div>
        <div style={{ display: "flex", gap: 8, flexWrap: "wrap" }}>
          <Upload
            accept="image/png,image/jpeg"
            maxCount={1}
            showUploadList={false}
            beforeUpload={(file) => {
              pick(file);
              return false; // it is sent when the form is saved
            }}
          >
            <Button>{shown ? "Change…" : "Choose a picture…"}</Button>
          </Upload>
          {shown && (
            <Button type="text" onClick={clear}>
              Remove
            </Button>
          )}
        </div>
      </div>
      <Typography.Text type="secondary" style={{ display: "block", fontSize: 12, marginTop: 6 }}>
        JPG or PNG, up to 4 MB, at least 300 px a side. Shown next to the colour stripe in the Profiles list and cards. Without one, the starting picture of shot 1 of the latest video is used.
      </Typography.Text>
    </div>
  );
}

/** Applies what the owner did with the cover to a saved profile (a separate call to
 *  the server) and returns the profile as it now is. */
export async function applyCover(id: string, current: Profile, change: CoverChange): Promise<Profile> {
  if (change.file) return setProfileCover(id, change.file);
  if (change.remove) return removeProfileCover(id);
  return current;
}

/** A readable reason a cover call failed (the server's message about the file, if any). */
export function coverErrorMessage(err: unknown): string {
  if (err instanceof ApiError && err.fieldErrors) {
    const first = Object.values(err.fieldErrors)[0];
    if (first) return String(first);
  }
  return err instanceof Error ? err.message : "The cover picture could not be saved.";
}
