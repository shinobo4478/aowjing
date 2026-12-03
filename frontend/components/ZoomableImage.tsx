"use client";

import { useState, type CSSProperties, type ReactElement } from "react";
import { Button, Image } from "antd";
import { downloadPicture } from "@/lib/download";

/** The preview's own buttons (zoom, rotate…) followed by "ดาวน์โหลด", which saves the picture. */
function withDownload(src: string, name: string) {
  return function actions(original: ReactElement) {
    return (
      <div style={{ display: "flex", alignItems: "center", gap: 12 }}>
        {original}
        <Button
          size="small"
          shape="round"
          onClick={(e) => {
            e.stopPropagation();
            void downloadPicture(src, name);
          }}
        >
          ⬇ ดาวน์โหลด
        </Button>
      </div>
    );
  };
}

/**
 * A picture that opens large when clicked (antd's Image preview: full screen,
 * zoom, close with Esc, and a download button). The pictures are served by the API with the session
 * cookie, so this is a plain <img> under the hood, not next/image. `downloadName` names the saved
 * file (the alt text when left out).
 */
export function ZoomableImage({
  src,
  alt,
  width,
  height,
  style,
  downloadName,
}: {
  src: string;
  alt: string;
  width: number;
  height: number;
  style?: CSSProperties;
  downloadName?: string;
}) {
  return (
    <Image
      src={src}
      alt={alt}
      width={width}
      height={height}
      style={{ objectFit: "cover", borderRadius: 10, display: "block", ...style }}
      preview={{ cover: "ขยาย", actionsRender: withDownload(src, downloadName ?? alt) }}
    />
  );
}

/**
 * A "ขยาย" button that opens a picture large, for a picture that already has
 * another click action (a candidate the owner picks by clicking it), where
 * making the picture itself zoomable would clash with that.
 */
export function ZoomLink({ src, label = "ขยาย", downloadName = "picture" }: { src: string; label?: string; downloadName?: string }) {
  const [open, setOpen] = useState(false);
  return (
    <>
      <Button
        type="link"
        size="small"
        onClick={(e) => {
          e.stopPropagation();
          setOpen(true);
        }}
        style={{ padding: 0, height: "auto", fontSize: 12 }}
      >
        {label}
      </Button>
      {/* The preview opens from this hidden image; it renders in a portal. */}
      <Image
        src={src}
        alt=""
        style={{ display: "none" }}
        preview={{ open, onOpenChange: (v: boolean) => setOpen(v), actionsRender: withDownload(src, downloadName) }}
      />
    </>
  );
}
