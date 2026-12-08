"use client";

import { useCallback, useEffect, useState } from "react";
import {
  Alert,
  App,
  Button,
  Descriptions,
  Empty,
  Popconfirm,
  Result,
  Select,
  Space,
  Spin,
  Table,
  Tabs,
  Tag,
  Typography,
} from "antd";
import { ZoomableImage } from "@/components/ZoomableImage";
import { codeFilmSrc, deleteCodeFilm, getCodeFilm, openCodeFilmFolder, renameCodeFilm } from "@/lib/api";
import { formatFilmLength, formatMB } from "@/lib/codeFilm";
import { formatFull } from "@/lib/format";
import type { CodeFilm, CodeFilmUpload, CodeFilmVersion } from "@/lib/types";
import BuildPanel, { FilmStatusTag, formatLufs, logStyle, readcheckLines } from "./CodeFilmBuild";
import EditsPanel from "./CodeFilmEdits";
import PostFilmModal from "./PostFilmModal";

const pre = {
  fontFamily: "inherit",
  whiteSpace: "pre-wrap",
  wordBreak: "break-word",
  fontSize: 13,
  lineHeight: 1.6,
  margin: 0,
  maxHeight: 520,
  overflow: "auto",
} as const;

/** One code film: play it, read its treatment, facts, credits and subtitles, see its versions and posts, post it. */
export default function CodeFilmView({
  profileId,
  filmId,
  onDeleted,
}: {
  profileId: string;
  filmId: string;
  onDeleted: () => void;
}) {
  const { message } = App.useApp();
  const [film, setFilm] = useState<CodeFilm | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [versionId, setVersionId] = useState<string>("");
  const [posting, setPosting] = useState(false);
  const [deleting, setDeleting] = useState(false);

  const load = useCallback(() => {
    getCodeFilm(filmId)
      .then((f) => {
        setFilm(f);
        // Keep the version being looked at; a new film starts on the newest.
        setVersionId((cur) => (f.versions.some((v) => v.id === cur) ? cur : (f.versions[0]?.id ?? "")));
      })
      .catch((err) => setError(err instanceof Error ? err.message : "Failed to load the film."));
  }, [filmId]);

  useEffect(load, [load]);

  if (error) return <Result status="404" title="Film not available" subTitle={error} />;
  if (!film) {
    return (
      <div style={{ textAlign: "center", padding: 48 }}>
        <Spin />
      </div>
    );
  }
  const v = film.versions.find((x) => x.id === versionId) ?? film.versions[0];
  if (!v) return <Empty description="This film has no version." />;
  const vertical = v.height > v.width;

  async function rename(title: string) {
    const t = title.trim();
    if (!film || !t || t === film.title) return;
    try {
      setFilm(await renameCodeFilm(film.id, t));
    } catch (err) {
      message.error(err instanceof Error ? err.message : "Rename failed.");
    }
  }

  async function remove() {
    if (!film) return;
    setDeleting(true);
    try {
      await deleteCodeFilm(film.id);
      message.success("ลบฟิล์มออกจากแอปแล้ว (โฟลเดอร์ต้นฉบับและวิดีโอบน YouTube ยังอยู่)");
      onDeleted();
    } catch (err) {
      message.error(err instanceof Error ? err.message : "Delete failed.");
      setDeleting(false);
    }
  }

  async function openFolder() {
    if (!film) return;
    try {
      await openCodeFilmFolder(film.id);
    } catch (err) {
      message.error(err instanceof Error ? err.message : "Could not open the folder.");
    }
  }

  const sources = v.sources ?? [];

  return (
    <>
      <div style={{ display: "flex", flexWrap: "wrap", gap: 12, alignItems: "center", marginBottom: 16 }}>
        <Typography.Title level={3} editable={{ onChange: rename, maxLength: 200 }} style={{ margin: 0, flex: "1 1 280px" }}>
          {film.title}
        </Typography.Title>
        {film.versions.length > 1 && (
          <Select
            value={v.id}
            onChange={setVersionId}
            style={{ minWidth: 200 }}
            options={film.versions.map((x) => ({
              value: x.id,
              label: `v${x.number} · ${formatFull(x.createdAt)}${x.number === film.versions[0].number ? " (ล่าสุด)" : ""}`,
            }))}
          />
        )}
      </div>

      <div style={{ display: "flex", flexWrap: "wrap", gap: 24, alignItems: "flex-start" }}>
        <div style={{ flex: vertical ? "0 1 380px" : "1 1 560px", maxWidth: "100%" }}>
          {v.fileMissing ? (
            <Result
              status="warning"
              title="ไฟล์ฟิล์มหายจากดิสก์"
              subTitle="นำเข้าโฟลเดอร์ของฟิล์มอีกครั้งเพื่อสร้างเวอร์ชันใหม่"
            />
          ) : (
            <video
              key={v.id}
              src={codeFilmSrc(v.videoUrl)}
              poster={codeFilmSrc(v.posterUrl) || undefined}
              controls
              playsInline
              preload="metadata"
              style={{
                width: "100%",
                maxHeight: "75vh",
                aspectRatio: v.width && v.height ? `${v.width} / ${v.height}` : undefined,
                background: "#000",
                borderRadius: 12,
                display: "block",
              }}
            />
          )}
        </div>

        <div style={{ flex: "1 1 320px", minWidth: 0 }}>
          <Space wrap style={{ marginBottom: 16 }}>
            <Button type="primary" disabled={v.fileMissing} onClick={() => setPosting(true)}>
              โพสต์…
            </Button>
            {!v.fileMissing && (
              <Button href={`${codeFilmSrc(v.videoUrl)}?download=1`}>⬇ ไฟล์ฟิล์ม (.mp4)</Button>
            )}
            {v.srtUrl && <Button href={codeFilmSrc(v.srtUrl)}>⬇ ซับไตเติล (.srt)</Button>}
          </Space>

          <Descriptions
            size="small"
            column={1}
            bordered
            items={[
              { key: "len", label: "ความยาว", children: formatFilmLength(v.durationMs) },
              { key: "size", label: "ขนาดภาพ", children: v.width ? `${v.width}×${v.height}${vertical ? " (แนวตั้ง)" : ""}` : "ไม่ทราบ" },
              { key: "file", label: "ไฟล์", children: `${v.videoName} · ${formatMB(v.sizeBytes)}` },
              {
                key: "ver",
                label: "เวอร์ชัน",
                children: `v${v.number} · ${sourceLabel(v.source)} ${formatFull(v.createdAt)}`,
              },
              {
                key: "folder",
                label: "โฟลเดอร์",
                children: (
                  <Space size={8} wrap>
                    <span style={{ wordBreak: "break-all" }}>{film.sourceDir || film.folder}</span>
                    {film.sourceDirExists && (
                      <Button size="small" onClick={openFolder}>
                        📂 เปิดโฟลเดอร์
                      </Button>
                    )}
                  </Space>
                ),
              },
              ...(v.posterUrl
                ? [
                    {
                      key: "poster",
                      label: "Poster",
                      children: (
                        <ZoomableImage
                          src={codeFilmSrc(v.posterUrl)}
                          alt={`poster ${film.title}`}
                          width={vertical ? 72 : 128}
                          height={vertical ? 128 : 72}
                          downloadName={`${film.folder}-poster`}
                        />
                      ),
                    },
                  ]
                : []),
              ...(v.coverUrl
                ? [
                    {
                      key: "cover",
                      label: "Cover",
                      children: (
                        <ZoomableImage
                          src={codeFilmSrc(v.coverUrl)}
                          alt={`cover ${film.title}`}
                          width={72}
                          height={128}
                          downloadName={`${film.folder}-cover`}
                        />
                      ),
                    },
                  ]
                : []),
              {
                key: "status",
                label: "สถานะ",
                children: <FilmStatusTag status={film.status} />,
              },
            ]}
          />
          {v.source !== "import" && (
            <Alert
              style={{ marginTop: 12 }}
              type={readcheckLines(v).length > 0 || v.folderChanges ? "warning" : "success"}
              showIcon
              title={`v${v.number}: ความดัง ${formatLufs(v.loudnessLufs)} · readcheck ${
                readcheckLines(v).length > 0 ? `มีปัญหา ${readcheckLines(v).length} จุด` : "ผ่าน"
              }`}
              description={
                v.folderChanges
                  ? `ไฟล์ในโฟลเดอร์ถูกแก้ระหว่าง build ฟิล์มนี้อาจไม่ตรงกับโฟลเดอร์ตอนนี้: ${v.folderChanges.split("\n").join(", ")}`
                  : undefined
              }
            />
          )}
          {/* A new key after each reload starts the panel again from the film's own build. */}
          <BuildPanel
            key={`${film.build.status}-${film.build.startedAt}-${film.build.finishedAt}`}
            film={film}
            onFinished={load}
          />
          {film.sourceDirExists && <EditsPanel film={film} onChanged={load} onSelectVersion={setVersionId} />}
          {v.logline && (
            <Typography.Paragraph style={{ marginTop: 16 }}>
              <Typography.Text type="secondary">Logline · </Typography.Text>
              {v.logline}
            </Typography.Paragraph>
          )}
        </div>
      </div>

      <Tabs
        style={{ marginTop: 24 }}
        items={[
          {
            key: "posts",
            label: `โพสต์ (${film.uploads.length})`,
            children: <Uploads uploads={film.uploads} />,
          },
          {
            key: "facts",
            label: "แหล่งข้อมูล · FACTS",
            children: v.facts ? (
              <>
                {sources.length > 0 && (
                  <ol style={{ paddingInlineStart: 20 }}>
                    {sources.map((s) => (
                      <li key={s} style={{ wordBreak: "break-all" }}>
                        <a href={s} target="_blank" rel="noreferrer">
                          {s}
                        </a>
                      </li>
                    ))}
                  </ol>
                )}
                <pre style={pre}>{v.facts}</pre>
              </>
            ) : (
              <Empty description="ไม่มี FACTS.md" />
            ),
          },
          {
            key: "credits",
            label: "เครดิต · CREDITS",
            children: v.credits ? <pre style={pre}>{v.credits}</pre> : <Empty description="ไม่มี CREDITS" />,
          },
          {
            key: "srt",
            label: "ซับไตเติล",
            children: v.srt ? <pre style={pre}>{v.srt}</pre> : <Empty description="ไม่มีไฟล์ .srt" />,
          },
          {
            key: "treatment",
            label: "TREATMENT",
            children: v.treatment ? <pre style={pre}>{v.treatment}</pre> : <Empty description="ไม่มี TREATMENT.md" />,
          },
          {
            key: "versions",
            label: `เวอร์ชัน (${film.versions.length})`,
            children: (
              <Table
                size="small"
                rowKey="id"
                pagination={false}
                dataSource={film.versions}
                onRow={(x) => ({ onClick: () => setVersionId(x.id), style: { cursor: "pointer" } })}
                rowClassName={(x) => (x.id === v.id ? "ant-table-row-selected" : "")}
                expandable={{
                  rowExpandable: (x) => x.source !== "import",
                  expandedRowRender: (x) => <VersionBuild v={x} />,
                }}
                columns={[
                  { title: "#", dataIndex: "number", render: (n: number) => `v${n}` },
                  { title: "เมื่อ", dataIndex: "createdAt", render: (s: string) => formatFull(s) },
                  { title: "ที่มา", dataIndex: "source", render: (s: string) => sourceLabel(s) },
                  { title: "ยาว", dataIndex: "durationMs", render: (ms: number) => formatFilmLength(ms) },
                  { title: "ไฟล์", dataIndex: "sizeBytes", render: (b: number) => formatMB(b) },
                  {
                    title: "ความดัง",
                    dataIndex: "loudnessLufs",
                    render: (l: number | null) => formatLufs(l),
                  },
                  {
                    title: "readcheck",
                    key: "readcheck",
                    render: (_: unknown, x: CodeFilmVersion) =>
                      x.source === "import" ? (
                      "–"
                    ) : readcheckLines(x).length > 0 ? (
                      <Tag color="warning">{readcheckLines(x).length} จุด</Tag>
                    ) : (
                      <Tag color="green">ผ่าน</Tag>
                    ),
                  },
                ]}
              />
            ),
          },
        ]}
      />

      <div style={{ marginTop: 32 }}>
        <Popconfirm
          title="ลบฟิล์มนี้ออกจากแอป?"
          description="ลบทุกเวอร์ชันและไฟล์ที่เก็บในแอป ประวัติการโพสต์ด้วย (วิดีโอบน YouTube และโฟลเดอร์ต้นฉบับไม่ถูกลบ)"
          okText="ลบฟิล์ม"
          okButtonProps={{ danger: true, loading: deleting }}
          onConfirm={remove}
        >
          <Button danger>ลบฟิล์ม</Button>
        </Popconfirm>
      </div>

      <PostFilmModal
        open={posting}
        profileId={profileId}
        film={film}
        version={v}
        onClose={() => setPosting(false)}
        onPosted={load}
      />
    </>
  );
}

function sourceLabel(s: string) {
  if (s === "edit") return "แก้ด้วย Claude";
  if (s === "revert") return "ย้อนกลับ";
  return s === "import" ? "นำเข้า" : s === "build" ? "Build จากแอป" : s;
}

/** What a build recorded on its version: readcheck problems, files changed meanwhile, the log. */
function VersionBuild({ v }: { v: CodeFilmVersion }) {
  const rc = readcheckLines(v);
  return (
    <div style={{ display: "grid", gap: 8 }}>
      <Typography.Text>ความดังของ master: {formatLufs(v.loudnessLufs)}</Typography.Text>
      <div>
        <Typography.Text strong>readcheck</Typography.Text>{" "}
        {rc.length === 0 ? (
          <Typography.Text type="secondary">ผ่าน (ตัวหนังสือบนจออยู่นานพอให้อ่าน)</Typography.Text>
        ) : (
          <pre style={{ ...logStyle, maxHeight: 200, marginTop: 4 }}>{rc.join("\n")}</pre>
        )}
      </div>
      {v.folderChanges && (
        <Alert type="warning" showIcon title="ไฟล์ในโฟลเดอร์ถูกแก้ระหว่าง build" description={<pre style={{ margin: 0 }}>{v.folderChanges}</pre>} />
      )}
      {v.buildLog && (
        <div>
          <Typography.Text strong>Log</Typography.Text>
          <pre style={{ ...logStyle, marginTop: 4 }}>{v.buildLog}</pre>
        </div>
      )}
    </div>
  );
}

function Uploads({ uploads }: { uploads: CodeFilmUpload[] }) {
  if (uploads.length === 0) return <Empty description="ยังไม่ได้โพสต์" />;
  return (
    <Table
      size="small"
      rowKey="id"
      pagination={false}
      dataSource={uploads}
      scroll={{ x: true }}
      columns={[
        { title: "เมื่อ", dataIndex: "createdAt", render: (s: string) => formatFull(s) },
        { title: "ช่อง", dataIndex: "channelName" },
        { title: "เวอร์ชัน", dataIndex: "versionNumber", render: (n: number) => `v${n}` },
        {
          title: "ชื่อ",
          dataIndex: "title",
          render: (t: string, u: CodeFilmUpload) => (
            <a href={u.url} target="_blank" rel="noreferrer">
              {t}
            </a>
          ),
        },
        { title: "การมองเห็น", dataIndex: "privacy" },
        {
          title: "เนื้อหาสังเคราะห์",
          dataIndex: "synthetic",
          render: (s: boolean | null) => (s === null ? "–" : s ? "ประกาศ" : "ไม่ประกาศ"),
        },
      ]}
    />
  );
}
