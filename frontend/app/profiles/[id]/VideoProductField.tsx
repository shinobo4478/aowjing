"use client";

import { useEffect, useState } from "react";
import { App, Select, Typography } from "antd";
import { listPickableProducts, setVideoProduct } from "@/lib/api";
import type { PickableProduct } from "@/lib/types";

/**
 * The catalog product this video is about. For a model that takes reference pictures (Gemini Omni) the product's
 * real pictures go along with every clip of the video, so the real product is in the clip without adding it to the
 * cast by hand. Only products that have pictures can be chosen.
 */
export default function VideoProductField({
  videoId,
  productId,
  disabled,
  onChanged,
}: {
  videoId: string;
  productId: string;
  disabled?: boolean;
  onChanged: (productId: string) => void;
}) {
  const { message } = App.useApp();
  const [products, setProducts] = useState<PickableProduct[] | null>(null);
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    let cancelled = false;
    listPickableProducts()
      .then((p) => !cancelled && setProducts(p))
      .catch(() => !cancelled && setProducts([]));
    return () => {
      cancelled = true;
    };
  }, []);

  async function change(next: string | undefined) {
    setBusy(true);
    try {
      const r = await setVideoProduct(videoId, next ?? "");
      onChanged(r.video.productId);
    } catch (err) {
      message.error(err instanceof Error ? err.message : "Could not save the product.");
    } finally {
      setBusy(false);
    }
  }

  return (
    <div>
      <Select
        allowClear
        style={{ minWidth: 260, maxWidth: "100%" }}
        placeholder="ไม่มีสินค้า (เลือกเพื่อส่งรูปจริงของสินค้าให้โมเดล)"
        value={productId || undefined}
        loading={products === null || busy}
        disabled={disabled}
        onChange={(v) => void change(v)}
        options={(products ?? []).map((p) => ({ value: p.id, label: `${p.name} (${p.pictures.length} รูป)` }))}
      />
      <Typography.Text type="secondary" style={{ display: "block", fontSize: 12, marginTop: 4 }}>
        รูปจริงของสินค้า (สูงสุด 2 รูปแรก) ถูกส่งไปกับทุกคลิปของวิดีโอนี้ เพิ่มรูปสินค้าได้ที่หน้า Products
      </Typography.Text>
    </div>
  );
}
