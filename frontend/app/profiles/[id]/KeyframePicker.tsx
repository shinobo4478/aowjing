"use client";

import { useEffect, useRef, useState } from "react";
import { Alert, App, Button, Checkbox, Segmented, Select, Typography, Upload } from "antd";
import {
  ApiError,
  createKeyframe,
  deleteKeyframe,
  getKeyframe,
  getKeyframeModels,
  getLatestKeyframe,
  getProfile,
  imageSrc,
  listCast,
  listVideoCast,
  listPickableProducts,
  uploadImage,
} from "@/lib/api";
import { shrinkPhoto } from "@/lib/photo";
import { formatUsd } from "@/lib/format";
import { memberNamedIn } from "@/lib/workflowPictures";
import { hasThaiOutsideQuotes, usePromptPair, type PromptPair, type PromptTexts } from "@/lib/promptPair";
import { CAST_ROLES, type CastMember, type Keyframe, type KeyframeModels, type PickableProduct } from "@/lib/types";
import { refreshCredits } from "../../CreditsBadge";
import { ZoomLink } from "@/components/ZoomableImage";
import PromptPairField from "./PromptPairField";

const POLL_EVERY_MS = 3000;
const POLL_MAX_TRIES = 120; // 6 minutes; an image takes seconds to a minute

/** What a redrawn photo becomes, for the hint above the photo box. */
const videoStyleName = (s: string) => (s === "3d" ? "3D แบบ Pixar" : s === "2d" ? "2D แบบวาดแบน" : s);

/** Most same-scene pictures one request may carry. Mirrors studio.MaxSceneReferences. */
const MAX_SCENE_PICTURES = 2;

/** Most different products one picture may show. Mirrors studio.MaxPictureProducts. */
const MAX_PICTURE_PRODUCTS = 2;

/**
 * Makes the starting picture of a clip: describe the scene, choose the image
 * model and how many candidates, then pick one. The profile's reference
 * pictures go along (unless switched off) so the character stays the same.
 *
 * `value` is the picked picture's id ("" = none yet). Without a `context` every
 * candidate that no clip uses is discarded when this goes away (the dialog
 * closes), so the unpicked ones do not pile up in the database. With a `context`
 * (a shot's start or end picture) the latest request is kept and shown again
 * when the dialog reopens; only one is kept per place, a new request replaces it.
 */
export default function KeyframePicker({
  profileId,
  videoId,
  videoProductId,
  shotCastIds,
  value,
  onChange,
  scenePictures = [],
  sameCamera = false,
  initialPrompt,
  onPromptChange,
  context,
  scenePrefix,
  aspect,
  restyleOnly = false,
}: {
  profileId: string;
  /** Making a picture for a CAST member from a real photo: the photo is required and nothing else
   *  (no scene, no other cast, no product) goes along. */
  restyleOnly?: boolean;
  /** The video the pictures are for: who may appear is THAT video's cast (plus the profile's style frame). Without it
   *  (the Generate dialog of a clip made from a template) the profile's library is offered. */
  videoId?: string;
  /** The catalog product the video is about ("" = none). For a picture in a video only this product is listed
   *  at first: the other products of the catalog stay behind a "add another product" link. */
  videoProductId?: string;
  /** Who the SHOT says is in its picture (ids of the video's cast; null/undefined = not set). When set, exactly
   *  those members (and the style frame) are ticked by default, instead of guessing from the prompt. */
  shotCastIds?: string[] | null;
  /** The video's frame shape; the pictures are made in it and cut to exactly it. */
  aspect?: string;
  value: string;
  onChange: (imageId: string) => void;
  /** Pictures of the same scene this one should match: the other shots of a
   *  video, in order. The first is chosen at the start (it is the "master"). */
  scenePictures?: { imageId: string; label: string }[];
  /** Making an END picture: the clip flows from the starting picture to this
   *  one, so the camera, room and light must stay exactly as they are and only
   *  the pose may change. */
  sameCamera?: boolean;
  /** The picture prompt to start from (a shot's saved one): the Thai the owner
   *  edits and the English the image model receives. */
  initialPrompt?: PromptTexts;
  /** Called whenever either text changes (typing or a translation), so the
   *  caller can keep both with the shot. */
  onPromptChange?: (prompt: PromptTexts) => void;
  /** What the pictures are for ("shot:<id>:start" / ":end"). With it the latest
   *  request is KEPT when the dialog closes and shown again when it reopens (a
   *  new request replaces it); without it (the Generate dialog) the request and
   *  its unpicked pictures are thrown away on close. */
  context?: string;
  /** The video's scene (English), put in front of the description when the pictures
   *  are made, so every shot of the video describes the same place. It is not part of
   *  what the owner types here. */
  scenePrefix?: string;
}) {
  const { message, modal } = App.useApp();
  const [info, setInfo] = useState<KeyframeModels | null>(null);
  const [cast, setCast] = useState<CastMember[]>([]);
  // What the owner ticked or unticked by hand; a member not in here follows the
  // default (the hero and the style reference are ticked, everyone else is not).
  const [ticks, setTicks] = useState<Record<string, boolean>>({});
  // Products that have pictures, and which of those pictures are ticked (by image
  // id). Nothing is ticked by default: the owner picks the state a shot needs.
  const [products, setProducts] = useState<PickableProduct[]>([]);
  const [productTicks, setProductTicks] = useState<Record<string, boolean>>({});
  // In a video, products other than the video's own are hidden until asked for.
  const [moreProducts, setMoreProducts] = useState(false);
  // The prompt is a Thai/English pair: the owner writes Thai; the English is what
  // the image model receives (translated before pictures are paid for).
  const raw = usePromptPair(
    sameCamera ? "endPicture" : "picture",
    initialPrompt?.thai ?? "",
    initialPrompt?.english ?? "",
  );
  // The same pair, telling the caller about every change.
  const pair: PromptPair = {
    ...raw,
    setTh: (text) => {
      raw.setTh(text);
      onPromptChange?.({ english: raw.en, thai: text });
    },
    setEn: (text) => {
      raw.setEn(text);
      onPromptChange?.({ english: text, thai: raw.th });
    },
    toEnglish: async () => {
      const english = await raw.toEnglish();
      onPromptChange?.({ english, thai: raw.th });
      return english;
    },
    toThai: async () => {
      const thai = await raw.toThai();
      onPromptChange?.({ english: raw.en, thai });
      return thai;
    },
    ensureEnglish: async () => {
      const english = await raw.ensureEnglish();
      onPromptChange?.({ english, thai: raw.th });
      return english;
    },
  };
  const [model, setModel] = useState("");
  const [count, setCount] = useState(2);
  // The same-scene pictures to send along. Starts with the first (the master).
  const [sceneIds, setSceneIds] = useState<string[]>(() =>
    scenePictures.slice(0, 1).map((p) => p.imageId),
  );
  const [keyframe, setKeyframe] = useState<Keyframe | null>(null);
  const [busy, setBusy] = useState(false);
  // A real photograph to redraw in the profile's style (3d or 2d), once uploaded: its stored id.
  const [sourceId, setSourceId] = useState("");
  const [uploadingSource, setUploadingSource] = useState(false);
  const [style, setStyle] = useState("");
  useEffect(() => {
    let cancelled = false;
    getProfile(profileId)
      .then((p) => {
        if (!cancelled) setStyle(p.videoStyle);
      })
      .catch(() => {
        /* the photo box simply stays hidden */
      });
    return () => {
      cancelled = true;
    };
  }, [profileId]);
  // (Not for an END picture: that one is made from the shot's own starting picture, only the pose changes.)
  const canRestyle = style !== "" && style !== "realistic" && !sameCamera;
  const restyling = canRestyle && sourceId !== "";

  async function pickSource(file: File) {
    if (file.type !== "image/jpeg" && file.type !== "image/png") {
      message.error("Use a JPG or PNG photo.");
      return;
    }
    setUploadingSource(true);
    try {
      const small = await shrinkPhoto(file);
      const img = await uploadImage(small);
      setSourceId(img.id);
    } catch (err) {
      const field = err instanceof ApiError && err.fieldErrors ? Object.values(err.fieldErrors)[0] : undefined;
      message.error(field ?? (err instanceof Error ? err.message : "Could not upload the photo."));
    } finally {
      setUploadingSource(false);
    }
  }

  // The newest request's id, kept for the unmount cleanup below.
  const keyframeIdRef = useRef<string | null>(null);
  useEffect(() => {
    keyframeIdRef.current = keyframe?.id ?? null;
  }, [keyframe]);
  useEffect(
    () => () => {
      if (context) return; // kept for the next time the dialog opens
      const id = keyframeIdRef.current;
      if (id) void deleteKeyframe(id).catch(() => {});
    },
    [context],
  );

  // Reopened: show the pictures made last time for this place (if still pending,
  // the polling below picks it up).
  const [restored, setRestored] = useState(false);
  useEffect(() => {
    if (!context) return;
    let cancelled = false;
    getLatestKeyframe(profileId, context)
      .then((k) => {
        if (cancelled || !k) return;
        setKeyframe((cur) => cur ?? k);
        setRestored(true);
      })
      .catch(() => {
        /* nothing to show; the owner can make new pictures */
      });
    return () => {
      cancelled = true;
    };
  }, [profileId, context]);

  useEffect(() => {
    let cancelled = false;
    getKeyframeModels()
      .then((m) => {
        if (cancelled) return;
        setInfo(m);
        setModel((cur) => cur || m.models[0]?.key || "");
      })
      .catch((err) =>
        message.error(
          err instanceof Error ? err.message : "Failed to load the picture models.",
        ),
      );
    // A video's cast, plus the profile's style frame (its look, always on offer); without a video, the library.
    (videoId
      ? Promise.all([listVideoCast(videoId), listCast(profileId)]).then(([v, lib]) => ({
          cast: [...lib.cast.filter((m) => m.role === "style"), ...v.cast],
        }))
      : listCast(profileId)
    )
      .then((r) => {
        if (!cancelled) setCast(r.cast);
      })
      .catch(() => {
        /* non-fatal: the cast list just stays empty */
      });
    listPickableProducts()
      .then((p) => {
        if (!cancelled) setProducts(p);
      })
      .catch(() => {
        /* non-fatal: no product ticks */
      });
    return () => {
      cancelled = true;
    };
  }, [profileId, videoId, message]);

  // While a request is pending, poll for the worker to finish it.
  const pendingId = keyframe?.status === "pending" ? keyframe.id : null;
  useEffect(() => {
    if (!pendingId) return;
    let tries = 0;
    const iv = setInterval(() => {
      tries += 1;
      getKeyframe(pendingId)
        .then((k) => {
          setKeyframe(k);
          if (k.status !== "pending") refreshCredits(); // the pictures were paid for
        })
        .catch(() => clearInterval(iv));
      if (tries >= POLL_MAX_TRIES) clearInterval(iv);
    }, POLL_EVERY_MS);
    return () => clearInterval(iv);
  }, [pendingId]);

  const chosenModel = info?.models.find((m) => m.key === model);
  // Who appears: the hero by default (if it has a picture), or what was ticked.
  const isTicked = (m: CastMember) =>
    m.imageIds.length > 0 &&
    (ticks[m.id] ??
      (m.role === "style" ||
        (shotCastIds != null
          ? shotCastIds.includes(m.id)
          : m.role === "hero" || (m.role !== "place" && memberNamedIn(m, pair.en, pair.th)))));
  const tickedCast = restyleOnly ? [] : cast.filter(isTicked);
  const castPictures = tickedCast.reduce((n, m) => n + m.imageIds.length, 0);
  // The ticked product pictures, in the list's order (the order they are sent).
  const tickedProductPictures = restyleOnly
    ? []
    : products.flatMap((p) =>
        p.pictures.filter((pic) => productTicks[pic.imageId]).map((pic) => ({ ...pic, product: p })),
      );
  // Which products the dialog lists: in a video, only the video's own product until the owner asks for more
  // (a video that is not about a product shows none, so a product never looks as if it were chosen).
  const shownProducts =
    videoId && !moreProducts ? products.filter((p) => videoProductId && p.id === videoProductId) : products;
  const hiddenProducts = products.length - shownProducts.length;
  const tickedProductIds = new Set(tickedProductPictures.map((x) => x.product.id));
  // A redrawn photo takes the place of the scene pictures (the two cannot be combined).
  const effectiveRefs = castPictures + (restyling ? 1 : sceneIds.length) + tickedProductPictures.length;
  const maxPictures = info?.maxPictures ?? 6;
  const tooManyPictures = effectiveRefs > maxPictures;
  // A picture needs a description in either language (the Thai is translated
  // when the pictures are made).
  // With a photo to redraw the description is only notes and may be empty.
  const promptTooShort = !restyling && Math.max(pair.th.trim().length, pair.en.trim().length) < 3;
  const needsPhoto = restyleOnly && !restyling;
  // A count in the description ("exactly three bottles"): image models often get
  // it wrong, so a few candidates give a chance of one with the right number.
  const countHint = pair.en.match(/\b(?:exactly\s+)?(?:two|three|four|five|six|seven|eight|nine|ten|[2-9]|10)\s+(?:[a-z-]+\s+){0,2}[a-z]+s\b/i)?.[0] ?? "";

  function toggleScene(imageId: string, on: boolean) {
    setSceneIds((cur) =>
      on ? [...cur, imageId].slice(0, MAX_SCENE_PICTURES) : cur.filter((id) => id !== imageId),
    );
  }

  // Making pictures spends fal.ai credits, so ask first, with the price. The
  // Thai is translated first (a fraction of a cent) so the confirmation can show
  // the English the image model will receive.
  async function confirmMake() {
    if (!chosenModel) return;
    let english = pair.en;
    if (pair.stale) {
      try {
        english = await pair.ensureEnglish();
      } catch (err) {
        message.error(err instanceof Error ? err.message : "The translation failed.");
        return;
      }
    }
    if (!restyling && english.trim() === "") return;
    // Thai inside quotation marks is text to draw in the picture; anywhere else it was not translated.
    if (hasThaiOutsideQuotes(english)) {
      message.error("The English box contains Thai. Press “แปลเป็นอังกฤษ” first.");
      return;
    }
    // The scene (kept once on the video) goes in front of this shot's own description.
    // (The photo already shows the place, so a redrawn photo gets no scene text.)
    const full = !restyling && scenePrefix?.trim() ? `${scenePrefix.trim()} ${english.trim()}` : english;
    const total = chosenModel.priceUsd * count;
    modal.confirm({
      title: `Make ${count} picture${count === 1 ? "" : "s"}?`,
      content: (
        <>
          <p style={{ margin: "0 0 8px" }}>
            {chosenModel.label}: {count} × {formatUsd(chosenModel.priceUsd)} ≈{" "}
            <strong>{formatUsd(total)}</strong>, charged to your fal.ai credits.
          </p>
          <p style={{ margin: "0 0 8px", fontSize: 13 }}>
            <strong>English sent to the AI:</strong> {full || "(no notes)"}
          </p>
          <p style={{ margin: 0 }}>
            {restyling
              ? "The photo will be redrawn in this profile's style, keeping its composition. "
              : sceneIds.length > 0
              ? sameCamera
                ? "The starting picture will be kept exactly, except for the pose. "
                : `The scene of ${sceneIds.length} other shot${sceneIds.length === 1 ? "" : "s"} will be kept. `
              : ""}
            {effectiveRefs > 0
              ? `${effectiveRefs} reference picture${effectiveRefs === 1 ? "" : "s"} in all will be sent along${tickedCast.length + tickedProductIds.size > 0 ? ` (${[...tickedCast.map((m) => m.name), ...products.filter((p) => tickedProductIds.has(p.id)).map((p) => p.name)].join(", ")})` : ""}. `
              : "No reference pictures will be sent. "}
            {keyframe ? "The pictures below will be replaced." : ""}
          </p>
        </>
      ),
      okText: `Make pictures (≈ ${formatUsd(total)})`,
      cancelText: "Cancel",
      onOk: () => make(full),
    });
  }

  async function make(english: string) {
    setBusy(true);
    try {
      // A new request replaces the old one; drop the old pictures (the ones no
      // clip uses) so they do not pile up.
      // (With a context the server drops the earlier request of that place itself.)
      if (keyframe && !context) void deleteKeyframe(keyframe.id).catch(() => {});
      setRestored(false);
      onChange("");
      setKeyframe(
        await createKeyframe({
          profileId,
          prompt: english.trim(),
          model,
          count,
          castIds: tickedCast.map((m) => m.id),
          productPictureIds: tickedProductPictures.map((x) => x.imageId),
          sceneImageIds: restyling ? [] : sceneIds,
          sameCamera: !restyling && sameCamera && sceneIds.length > 0,
          sourceImageId: restyling ? sourceId : undefined,
          context,
          aspect,
        }),
      );
    } catch (err) {
      const field =
        err instanceof ApiError && err.fieldErrors
          ? Object.values(err.fieldErrors)[0]
          : undefined;
      message.error(
        field ?? (err instanceof Error ? err.message : "Could not start."),
      );
      setKeyframe(null);
    } finally {
      setBusy(false);
    }
  }

  return (
    <div style={{ marginTop: 8 }}>
      {canRestyle ? (
        <div style={{ marginBottom: 12, padding: 12, border: "1px dashed var(--ant-color-border, #d9d9d9)", borderRadius: 8 }}>
          <Typography.Text strong>
            {restyleOnly ? "รูปจริงต้นแบบ · Source photo" : "แปลงจากรูปจริง · Redraw a real photo (optional)"}
          </Typography.Text>
          <Typography.Paragraph type="secondary" style={{ fontSize: 12, margin: "4px 0 8px" }}>
            ใส่รูปถ่ายจริง AI จะวาดใหม่เป็นสไตล์ของช่องนี้ ({videoStyleName(style)}) โดยคงองค์ประกอบ ท่าทาง และสิ่งที่อยู่ในภาพ
            ช่องคำอธิบายด้านล่างใช้บอกสิ่งที่อยากเปลี่ยน (เว้นว่างได้) · ใช้เฉพาะรูปที่คุณมีสิทธิ์ใช้
            {restyleOnly ? "" : " · รูปต้นแบบแทนที่ “รูปฉากเดียวกัน” ด้านล่าง"}
          </Typography.Paragraph>
          {sourceId ? (
            <div style={{ display: "flex", gap: 12, alignItems: "center" }}>
              {/* Served by the API with the session cookie, so next/image cannot optimize it. */}
              {/* eslint-disable-next-line @next/next/no-img-element */}
              <img
                src={imageSrc(sourceId)}
                alt="Source photo"
                style={{ width: 64, height: 64, objectFit: "cover", borderRadius: 8 }}
              />
              <Button type="text" size="small" onClick={() => setSourceId("")}>
                เอารูปต้นแบบออก
              </Button>
            </div>
          ) : (
            <Upload
              accept="image/png,image/jpeg"
              maxCount={1}
              showUploadList={false}
              beforeUpload={(file) => {
                void pickSource(file);
                return false;
              }}
            >
              <Button loading={uploadingSource}>เลือกรูปจริง…</Button>
            </Upload>
          )}
        </div>
      ) : restyleOnly && style !== "" ? (
        <Alert
          type="warning"
          showIcon
          style={{ marginBottom: 12 }}
          title="ช่องแบบ realistic ใช้รูปถ่ายจริงได้เลย ไม่ต้องแปลงเป็นสไตล์"
        />
      ) : null}
      <PromptPairField
        pair={pair}
        kind={sameCamera ? "endPicture" : "picture"}
        title={restyling ? "สิ่งที่อยากเปลี่ยน · Notes (optional)" : sameCamera ? "ภาพจบ · End picture" : "ภาพ · Picture"}
        hint={
          restyling
            ? "เว้นว่างได้ หรือบอกสิ่งที่อยากให้ต่างจากรูปจริง เช่น ให้ตัวละครเป็นหมีสีน้ำตาล ฉากหลังเรียบสีอ่อน"
            : sameCamera
            ? "เฉพาะสิ่งที่เปลี่ยน (ท่าหรือตำแหน่ง) กล้อง ห้อง และแสงเหมือนภาพเริ่มต้นทุกอย่าง"
            : "ใครอยู่ในภาพ อยู่ที่ไหน แสงและบรรยากาศ พิมพ์เป็นภาษาไทยได้ ระบบแปลเป็นอังกฤษให้ตอนกดสร้างภาพ"
        }
        placeholder={
          sameCamera
            ? "เช่น เปลี่ยนเฉพาะท่าของแมว: ก้มตัวต่ำ หางตั้ง ถุงยุบอยู่บนพรมตรงหน้าจมูก"
            : "เช่น แมวนั่งตัวตรงกลางพรมในห้องนั่งเล่นที่แดดส่อง มองกล้อง ถุงพลาสติกสีขาวลอยลงมา"
        }
        minRows={4}
        maxRows={12}
      />

      <Select
        value={model || undefined}
        onChange={setModel}
        loading={!info}
        style={{ width: "100%", marginTop: 12 }}
        options={(info?.models ?? []).map((m) => ({
          value: m.key,
          label: `${m.label} — ${formatUsd(m.priceUsd)} per picture`,
        }))}
      />
      <div style={{ display: "flex", gap: 8, alignItems: "center", marginTop: 8 }}>
        <Typography.Text type="secondary">How many pictures</Typography.Text>
        <Segmented<number>
          value={count}
          onChange={setCount}
          options={Array.from({ length: info?.maxImages ?? 4 }, (_, i) => ({
            value: i + 1,
            label: `${i + 1}`,
          }))}
        />
      </div>
      {countHint && count < 3 && (
        <Typography.Text type="warning" style={{ display: "block", fontSize: 12, marginTop: 4 }}>
          prompt ระบุจำนวน (“{countHint}”) โมเดลภาพนับจำนวนวัตถุไม่แม่น แนะนำสร้าง 3–4 ภาพ
          แล้วเลือกภาพที่จำนวนถูก
        </Typography.Text>
      )}

      {!restyleOnly && !restyling && scenePictures.length > 0 && (
        <div style={{ marginTop: 12 }}>
          <Typography.Text>
            {sameCamera
              ? "Start from (the camera, room, light and everything but the pose stay exactly the same):"
              : "Keep the same scene as (the room, light and character stay, the camera angle or moment changes):"}
          </Typography.Text>
          <div style={{ display: "flex", flexWrap: "wrap", gap: 12, marginTop: 6 }}>
            {scenePictures.map((p) => {
              const on = sceneIds.includes(p.imageId);
              const full = !on && sceneIds.length >= MAX_SCENE_PICTURES;
              return (
                <Checkbox
                  key={p.imageId}
                  checked={on}
                  disabled={full}
                  onChange={(e) => toggleScene(p.imageId, e.target.checked)}
                >
                  {/* Served by the API with the session cookie, so next/image cannot optimize it. */}
                  {/* eslint-disable-next-line @next/next/no-img-element */}
                  <img
                    src={imageSrc(p.imageId)}
                    alt={p.label}
                    style={{ width: 48, height: 85, objectFit: "cover", borderRadius: 8, verticalAlign: "middle", marginRight: 6 }}
                  />
                  {p.label}
                </Checkbox>
              );
            })}
          </div>
          <Typography.Text type="secondary" style={{ fontSize: 12 }}>
            {sameCamera
              ? "Describe only the pose or action that differs."
              : `Up to ${MAX_SCENE_PICTURES}. Describe only what is different in this shot.`}
          </Typography.Text>
        </div>
      )}

      {restyleOnly ? null : cast.length > 0 ? (
        <div style={{ marginTop: 12 }}>
          <Typography.Text>ใครอยู่ในภาพนี้ · Who is in this picture:</Typography.Text>
          <div style={{ display: "flex", flexWrap: "wrap", gap: 12, marginTop: 6 }}>
            {cast.map((m) => {
              const on = isTicked(m);
              const noPictures = m.imageIds.length === 0;
              // Cannot tick someone whose pictures would pass the request's cap.
              const overCap = !on && effectiveRefs + m.imageIds.length > maxPictures;
              return (
                <Checkbox
                  key={m.id}
                  checked={on}
                  disabled={noPictures || overCap}
                  onChange={(e) => setTicks((t) => ({ ...t, [m.id]: e.target.checked }))}
                >
                  {m.imageIds[0] && (
                    // Served by the API with the session cookie, so next/image cannot optimize it.
                    // eslint-disable-next-line @next/next/no-img-element
                    <img
                      src={imageSrc(m.imageIds[0])}
                      alt={m.name}
                      style={{ width: 36, height: 48, objectFit: "cover", borderRadius: 6, verticalAlign: "middle", marginRight: 6 }}
                    />
                  )}
                  {m.name}{" "}
                  <Typography.Text type="secondary" style={{ fontSize: 12 }}>
                    {CAST_ROLES.find((r) => r.value === m.role)?.label.split(" · ")[0]} ·{" "}
                    {noPictures ? "ไม่มีรูป" : `${m.imageIds.length} รูป`}
                  </Typography.Text>
                </Checkbox>
              );
            })}
          </div>
          <Typography.Text type={tooManyPictures ? "danger" : "secondary"} style={{ fontSize: 12 }}>
            {`ส่งรูปอ้างอิง ${effectiveRefs} จากสูงสุด ${maxPictures} รูป (รวมรูปฉากด้านบน)`}
          </Typography.Text>
        </div>
      ) : (
        <Typography.Paragraph type="secondary" style={{ margin: "8px 0 0" }}>
          {videoId ? "This video has no cast yet" : "This profile has no library cast yet"}, so the picture is made from the description
          alone. Add the hero, a co-star or a prop {videoId ? "in the Cast box of this video" : "on the profile's Cast tab"} to keep
          them the same.
        </Typography.Paragraph>
      )}

      {!restyleOnly && shownProducts.length > 0 && (
        <div style={{ marginTop: 12 }}>
          <Typography.Text>สินค้าในภาพนี้ · Product in this picture:</Typography.Text>
          {shownProducts.map((p) => (
            <div key={p.id} style={{ marginTop: 6 }}>
              <Typography.Text type="secondary" style={{ fontSize: 13 }}>
                {p.name}
              </Typography.Text>
              <div style={{ display: "flex", flexWrap: "wrap", gap: 12, marginTop: 4 }}>
                {p.pictures.map((pic) => {
                  const on = !!productTicks[pic.imageId];
                  // Cannot tick what would pass the request's cap, or add a third product.
                  const overCap = !on && effectiveRefs + 1 > maxPictures;
                  const thirdProduct =
                    !on && !tickedProductIds.has(p.id) && tickedProductIds.size >= MAX_PICTURE_PRODUCTS;
                  return (
                    <Checkbox
                      key={pic.imageId}
                      checked={on}
                      disabled={overCap || thirdProduct}
                      onChange={(e) =>
                        setProductTicks((t) => ({ ...t, [pic.imageId]: e.target.checked }))
                      }
                    >
                      {/* Served by the API with the session cookie, so next/image cannot optimize it. */}
                      {/* eslint-disable-next-line @next/next/no-img-element */}
                      <img
                        src={imageSrc(pic.imageId)}
                        alt={pic.label || p.name}
                        style={{ width: 36, height: 48, objectFit: "contain", borderRadius: 6, verticalAlign: "middle", marginRight: 6 }}
                      />
                      {pic.label || "ไม่มีชื่อสภาพ"}
                    </Checkbox>
                  );
                })}
              </div>
            </div>
          ))}
          <Typography.Text type="secondary" style={{ fontSize: 12 }}>
            เลือกรูปที่ตรงกับสภาพที่ช็อตต้องการ (เช่น ฝาเปิด) โมเดลคัดลอกสภาพจากรูปด้วย
            และไม่ควรเลือกรูปสินค้าคนละสีพร้อมกัน
          </Typography.Text>
        </div>
      )}

      {!restyleOnly && hiddenProducts > 0 && (
        <Button type="link" size="small" style={{ padding: 0, marginTop: 8 }} onClick={() => setMoreProducts(true)}>
          ＋ ใส่สินค้าในภาพนี้ ({hiddenProducts} รายการในแคตตาล็อก)
        </Button>
      )}

      <div style={{ marginTop: 12, display: "flex", gap: 12, alignItems: "center" }}>
        <Button
          onClick={confirmMake}
          loading={busy || pair.busy || keyframe?.status === "pending"}
          disabled={!chosenModel || promptTooShort || tooManyPictures || needsPhoto}
        >
          {keyframe ? "Make new pictures" : "Make pictures"}
        </Button>
        {chosenModel && (
          <Typography.Text type="secondary">
            ≈ {formatUsd(chosenModel.priceUsd * count)} for {count} picture
            {count === 1 ? "" : "s"}
            {effectiveRefs > 0 ? `, using ${effectiveRefs} reference` : ""}
          </Typography.Text>
        )}
      </div>

      {keyframe?.status === "failed" && (
        <Alert
          type="error"
          showIcon
          style={{ marginTop: 12 }}
          title="The pictures could not be made"
          description={keyframe.error}
        />
      )}

      {keyframe?.status === "succeeded" && (
        <div style={{ marginTop: 12 }}>
          <Typography.Text>Pick the one to start the clip from:</Typography.Text>
          {restored && (
            <Typography.Text type="secondary" style={{ display: "block", fontSize: 12 }}>
              รูปที่สร้างไว้ครั้งก่อน (สร้างเมื่อ {new Date(keyframe.createdAt).toLocaleString("th-TH")}) ยังไม่เสียเงินซ้ำ ·
              กด Make new pictures เพื่อแทนที่ด้วยชุดใหม่
            </Typography.Text>
          )}
          <div style={{ display: "flex", flexWrap: "wrap", gap: 8, marginTop: 8 }}>
            {keyframe.imageIds.map((id) => {
              const selected = id === value;
              return (
                <div key={id} style={{ textAlign: "center" }}>
                  <button
                    type="button"
                    onClick={() => onChange(id)}
                    aria-pressed={selected}
                    aria-label={selected ? "Chosen picture" : "Choose this picture"}
                    style={{
                      padding: 0,
                      background: "none",
                      cursor: "pointer",
                      borderRadius: 14,
                      border: selected
                        ? "3px solid var(--ant-color-primary, #1677ff)"
                        : "3px solid transparent",
                    }}
                  >
                    {/* Served by the API with the session cookie, so next/image cannot optimize it. */}
                    {/* eslint-disable-next-line @next/next/no-img-element */}
                    <img
                      src={imageSrc(id)}
                      alt="Candidate starting picture"
                      style={{ width: 140, height: 249, objectFit: "cover", display: "block", borderRadius: 8 }}
                    />
                  </button>
                  {/* Picking is the picture's own click, so enlarging has its own button. */}
                  <div>
                    <ZoomLink src={imageSrc(id)} label="ขยายดู" downloadName={`candidate-${id.slice(0, 8)}`} />
                  </div>
                </div>
              );
            })}
          </div>
        </div>
      )}
    </div>
  );
}
