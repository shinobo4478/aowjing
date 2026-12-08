"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import { usePathname, useRouter, useSearchParams } from "next/navigation";
import { App, Button, Card, Col, Empty, Modal, Row, Spin, Tag, Tooltip, Typography } from "antd";
import PortraitCover from "@/components/PortraitCover";
import { codeFilmSrc, importCodeFilm, listCodeFilms } from "@/lib/api";
import { formatFilmLength, formatMB, pickFilmFiles, type FilmPick } from "@/lib/codeFilm";
import { formatFull, formatRelativeDay } from "@/lib/format";
import type { CodeFilmSummary } from "@/lib/types";
import { mobileModal } from "@/lib/ui";
import CodeFilmView from "./CodeFilmView";

/**
 * Code films: finished films made outside the app with the Lemo-Opuscar Claude Code plugin.
 * The list of a profile's films and "import a folder"; an open film (?film=<id>) is CodeFilmView.
 */
export default function CodeFilmsSection({ profileId }: { profileId: string }) {
  const router = useRouter();
  const pathname = usePathname();
  const search = useSearchParams();
  const openId = search.get("film");
  const { message } = App.useApp();
  const [films, setFilms] = useState<CodeFilmSummary[] | null>(null);
  const [pick, setPick] = useState<FilmPick<File> | null>(null);
  const [importing, setImporting] = useState(false);
  const inputRef = useRef<HTMLInputElement>(null);

  const load = useCallback(() => {
    listCodeFilms(profileId)
      .then(setFilms)
      .catch((err) => message.error(err instanceof Error ? err.message : "Failed to load films."));
  }, [profileId, message]);

  useEffect(() => {
    if (!openId) load();
  }, [openId, load]);

  function open(id: string) {
    router.push(`${pathname}?tab=films&film=${id}`);
  }

  function onFolderPicked(list: FileList | null) {
    const files = Array.from(list ?? []);
    if (inputRef.current) inputRef.current.value = "";
    if (files.length === 0) return;
    setPick(pickFilmFiles(files));
  }

  async function doImport() {
    if (!pick?.video) return;
    setImporting(true);
    try {
      const film = await importCodeFilm(profileId, pick.folder, {
        video: pick.video,
        poster: pick.poster,
        cover: pick.cover,
        srt: pick.srt,
        treatment: pick.treatment,
        facts: pick.facts,
        credits: pick.credits,
      });
      message.success(
        film.versions.length > 1
          ? `นำเข้าเป็นเวอร์ชัน ${film.versions[0].number} ของ "${film.title}" แล้ว`
          : `นำเข้า "${film.title}" แล้ว`,
      );
      setPick(null);
      open(film.id);
    } catch (err) {
      message.error(err instanceof Error ? err.message : "Import failed.");
    } finally {
      setImporting(false);
    }
  }

  if (openId) {
    return <CodeFilmView profileId={profileId} filmId={openId} onDeleted={() => router.replace(`${pathname}?tab=films`)} />;
  }

  const existing = pick ? films?.find((f) => f.folder === pick.folder) : undefined;

  return (
    <>
      <div style={{ display: "flex", flexWrap: "wrap", gap: 12, alignItems: "center", marginBottom: 20 }}>
        <Typography.Paragraph type="secondary" style={{ margin: 0, flex: "1 1 320px" }}>
          ฟิล์มที่ทำเสร็จแล้วนอกแอปด้วย Lemo-Opuscar (ภาพ เสียง และซับฝังมาในไฟล์) นำเข้าโฟลเดอร์ของฟิล์ม แล้วดูและโพสต์ขึ้น
          YouTube จากที่นี่ นำเข้าโฟลเดอร์เดิมซ้ำเมื่อ build ใหม่ = เวอร์ชันใหม่
        </Typography.Paragraph>
        <Button type="primary" onClick={() => inputRef.current?.click()}>
          📁 นำเข้าฟิล์มจากโฟลเดอร์
        </Button>
        <input
          // React does not know the folder-picker attribute: set it on the element.
          ref={(el) => {
            inputRef.current = el;
            el?.setAttribute("webkitdirectory", "");
          }}
          type="file" multiple hidden onChange={(e) => onFolderPicked(e.target.files)} />
      </div>

      {films === null ? (
        <div style={{ textAlign: "center", padding: 48 }}>
          <Spin />
        </div>
      ) : films.length === 0 ? (
        <Empty description="ยังไม่มีฟิล์ม: กด 'นำเข้าฟิล์มจากโฟลเดอร์' แล้วเลือกโฟลเดอร์ เช่น mars-water" />
      ) : (
        <Row gutter={[16, 16]}>
          {films.map((f) => (
            <Col key={f.id} xs={12} sm={8} md={6} xl={4}>
              <Card
                hoverable
                onClick={() => open(f.id)}
                cover={
                  <PortraitCover
                    id={profileId}
                    imageId=""
                    src={codeFilmSrc(f.coverUrl || f.posterUrl)}
                    meta={[`v${f.versionNumber}`, formatFilmLength(f.durationMs)]}
                    corner={
                      <Tooltip title={formatFull(f.updatedAt)}>
                        <span>{formatRelativeDay(f.updatedAt)}</span>
                      </Tooltip>
                    }
                  />
                }
                styles={{ body: { padding: 10 } }}
                style={{ height: "100%", overflow: "hidden" }}
              >
                <Typography.Text strong ellipsis={{ tooltip: f.title }} style={{ display: "block" }}>
                  {f.title}
                </Typography.Text>
                <div style={{ marginTop: 4, display: "flex", gap: 4, flexWrap: "wrap" }}>
                  <Tag style={{ marginInlineEnd: 0 }}>{f.folder}</Tag>
                  {f.status === "editing" && (
                    <Tag color="processing" style={{ marginInlineEnd: 0 }}>
                      Claude กำลังแก้
                    </Tag>
                  )}
                  {f.status === "building" && (
                    <Tag color="processing" style={{ marginInlineEnd: 0 }}>
                      กำลัง build
                    </Tag>
                  )}
                  {f.status === "failed" && (
                    <Tag color="error" style={{ marginInlineEnd: 0 }}>
                      build ไม่สำเร็จ
                    </Tag>
                  )}
                  {f.uploadCount > 0 && (
                    <Tag color="red" style={{ marginInlineEnd: 0 }}>
                      YouTube ×{f.uploadCount}
                    </Tag>
                  )}
                </div>
              </Card>
            </Col>
          ))}
        </Row>
      )}

      <Modal
        title="นำเข้าฟิล์ม"
        open={pick !== null}
        onCancel={() => !importing && setPick(null)}
        okText={existing ? `นำเข้าเป็นเวอร์ชันใหม่` : "นำเข้า"}
        okButtonProps={{ disabled: !pick?.video, loading: importing }}
        cancelButtonProps={{ disabled: importing }}
        onOk={doImport}
        {...mobileModal}
      >
        {pick && (
          <>
            <Typography.Paragraph>
              โฟลเดอร์ <Typography.Text code>{pick.folder}</Typography.Text>
              {existing && (
                <>
                  {" "}
                  มีอยู่แล้วเป็น “{existing.title}” (v{existing.versionNumber}): จะเพิ่มเป็นเวอร์ชันใหม่
                </>
              )}
            </Typography.Paragraph>
            <ul style={{ paddingInlineStart: 20, marginBottom: 12 }}>
              <FileLine label="ฟิล์ม (.mp4)" file={pick.video} required />
              <FileLine label="Poster" file={pick.poster} />
              <FileLine label="Cover" file={pick.cover} />
              <FileLine label="ซับไตเติล (.srt)" file={pick.srt} />
              <FileLine label="TREATMENT.md" file={pick.treatment} />
              <FileLine label="FACTS.md" file={pick.facts} />
              <FileLine label="CREDITS" file={pick.credits} />
            </ul>
            {pick.otherVideos.length > 0 && pick.video && (
              <Typography.Paragraph type="warning">
                มี .mp4 อื่นในโฟลเดอร์ด้วย ({pick.otherVideos.map((f) => f.name).join(", ")}): ใช้ {pick.video.name}
              </Typography.Paragraph>
            )}
            {!pick.video && (
              <Typography.Paragraph type="danger">
                ไม่พบไฟล์ .mp4 ที่ชั้นบนสุดของโฟลเดอร์ (ไฟล์ใน out/ คือภาพที่ยังไม่มีเสียง ไม่ใช้) ให้ build ฟิล์มให้เสร็จก่อน
              </Typography.Paragraph>
            )}
            <Typography.Paragraph type="secondary" style={{ fontSize: 13, marginBottom: 0 }}>
              ส่งเฉพาะไฟล์ข้างบน (ไม่ส่งไฟล์อื่นในโฟลเดอร์) ไฟล์ฟิล์มเก็บในแอปโดยไม่มีวันหมดอายุ ต้นฉบับในโฟลเดอร์ของคุณไม่ถูกแตะ
            </Typography.Paragraph>
          </>
        )}
      </Modal>
    </>
  );
}

function FileLine({ label, file, required }: { label: string; file?: File; required?: boolean }) {
  return (
    <li>
      {file ? "✓" : required ? "✗" : "–"} {label}
      {file ? (
        <Typography.Text type="secondary">
          {" "}
          · {file.name}
          {file.size > 1024 * 1024 ? ` · ${formatMB(file.size)}` : ""}
        </Typography.Text>
      ) : (
        <Typography.Text type={required ? "danger" : "secondary"}> · ไม่พบ</Typography.Text>
      )}
    </li>
  );
}
