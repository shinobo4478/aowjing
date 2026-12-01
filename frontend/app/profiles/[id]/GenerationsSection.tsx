"use client";

import StoredNote from "./StoredNote";
import { useCallback, useEffect, useRef, useState } from "react";
import { App, Button, Empty, Popconfirm, Space, Table, Typography } from "antd";
import type { TableColumnsType } from "antd";
import {
  clipSrc,
  deleteGeneration,
  fetchFalCosts,
  imageSrc,
  listGenerations,
  listPlacements,
  listProducts,
  listYouTubeAccounts,
  listYouTubeUploads,
} from "@/lib/api";
import Tally from "@/components/Tally";
import { formatDateTime, formatUsd } from "@/lib/format";
import type {
  Generation,
  Placement,
  Product,
  YouTubeAccount,
  YouTubeUpload,
} from "@/lib/types";
import { refreshCredits } from "../../CreditsBadge";
import ClipProducts from "./ClipProducts";
import PublishYouTubeModal from "./PublishYouTubeModal";
import StudioChecklist from "./StudioChecklist";

// How often to re-check a pending clip, and how many checks before giving up
// (240 × 5 s = 20 minutes).
const POLL_EVERY_MS = 5000;
const POLL_MAX_TRIES = 240;

export default function GenerationsSection({
  profileId,
  refreshTick,
}: {
  profileId: string;
  refreshTick: number;
}) {
  const { message } = App.useApp();
  const [generations, setGenerations] = useState<Generation[]>([]);
  const [loading, setLoading] = useState(true);

  const [ytAccounts, setYtAccounts] = useState<YouTubeAccount[]>([]);
  const [uploads, setUploads] = useState<YouTubeUpload[]>([]);
  const [publishing, setPublishing] = useState<Generation | null>(null);

  // The product catalog and what is pinned to each clip under this profile.
  const [catalog, setCatalog] = useState<Product[]>([]);
  const [placements, setPlacements] = useState<Placement[]>([]);

  const loadYouTube = useCallback(() => {
    listYouTubeAccounts(profileId)
      .then(({ accounts }) => setYtAccounts(accounts))
      .catch(() => {
        /* non-fatal */
      });
    listYouTubeUploads(profileId)
      .then(setUploads)
      .catch(() => {
        /* non-fatal */
      });
  }, [profileId]);

  const loadProducts = useCallback(() => {
    listProducts()
      .then(setCatalog)
      .catch(() => {
        /* non-fatal */
      });
    listPlacements(profileId)
      .then(setPlacements)
      .catch(() => {
        /* non-fatal */
      });
  }, [profileId]);

  // fal's real bill for each finished fal clip. The server remembers every bill
  // it finds, so asking again only costs a call when something is still unknown
  // (fal's billing can trail a clip by a few minutes). A clip with no bill
  // after this stays "—": older clips never had their request id saved.
  const [costNote, setCostNote] = useState<string | null>(null);
  const syncCosts = useCallback(
    async (list: Generation[]) => {
      const missing = list
        .filter((g) => g.provider === "fal" && g.status !== "pending" && g.costUsd == null)
        .map((g) => g.id)
        .slice(0, 200);
      if (missing.length === 0) return;
      try {
        const r = await fetchFalCosts(missing);
        setCostNote(
          !r.configured
            ? "Add a fal.ai billing key in Settings to see what each clip really cost."
            : (r.error ?? null),
        );
        const found = r.costs;
        if (Object.keys(found).length > 0) {
          setGenerations((gs) =>
            gs.map((g) => (g.id in found ? { ...g, costUsd: found[g.id] } : g)),
          );
        }
      } catch {
        /* non-fatal: the column just stays empty */
      }
    },
    [],
  );

  // Re-runs on mount and whenever refreshTick changes (a new generation).
  // `loading` starts true for the first paint; later refetches swap the rows in
  // without a spinner flash, so no synchronous setState here.
  useEffect(() => {
    let cancelled = false;
    listGenerations(profileId)
      .then((g) => {
        if (cancelled) return;
        setGenerations(g);
        void syncCosts(g);
      })
      .catch((err) => {
        if (!cancelled)
          message.error(
            err instanceof Error ? err.message : "Failed to load generations.",
          );
      })
      .finally(() => {
        if (!cancelled) setLoading(false);
      });
    loadYouTube();
    loadProducts();
    return () => {
      cancelled = true;
    };
  }, [profileId, refreshTick, message, loadYouTube, loadProducts, syncCosts]);

  // While a generation is pending, poll for the worker to finish it. A text
  // prompt is done in a second, but a real fal video takes several minutes
  // (the first real Kling clip took ~8), so keep going for 20 minutes.
  const hasPending = generations.some((g) => g.status === "pending");
  const generationsRef = useRef(generations);
  useEffect(() => {
    generationsRef.current = generations;
  }, [generations]);

  // When the last pending clip finishes, fal has charged for it: refresh the
  // balance in the menu bar.
  const hadPending = useRef(false);
  useEffect(() => {
    if (hadPending.current && !hasPending) {
      refreshCredits();
      // The bill usually appears in fal a little after the clip; ask now and
      // once more a minute later.
      void syncCosts(generationsRef.current);
      const t = setTimeout(() => void syncCosts(generationsRef.current), 60_000);
      return () => clearTimeout(t);
    }
    hadPending.current = hasPending;
  }, [hasPending, syncCosts]);

  useEffect(() => {
    if (!hasPending) return;
    let tries = 0;
    const iv = setInterval(() => {
      tries += 1;
      listGenerations(profileId)
        .then((fresh) => {
          setGenerations(fresh);
          if (tries >= POLL_MAX_TRIES) clearInterval(iv);
        })
        .catch(() => clearInterval(iv));
    }, POLL_EVERY_MS);
    return () => clearInterval(iv);
  }, [hasPending, profileId]);

  async function copyOutput(text: string) {
    try {
      await navigator.clipboard.writeText(text);
      message.success("Copied.");
    } catch {
      message.error("Couldn't copy — your browser blocked clipboard access.");
    }
  }

  async function handleDelete(id: string) {
    try {
      await deleteGeneration(id);
      message.success("Generation deleted.");
      setGenerations((gs) => gs.filter((g) => g.id !== id));
    } catch (err) {
      message.error(err instanceof Error ? err.message : "Failed to delete.");
    }
  }

  const pinnedFor = (genId: string) =>
    placements
      .filter((p) => p.generationId === genId)
      .sort((a, b) => a.position - b.position);

  function replacePins(genId: string, next: Placement[]) {
    setPlacements((all) => [...all.filter((p) => p.generationId !== genId), ...next]);
  }

  const uploadsFor = (genId: string) =>
    uploads.filter((u) => u.generationId === genId);

  const billed = generations.filter((g) => g.costUsd != null);
  const knownCount = billed.length;
  const totalCost = billed.reduce((n, g) => n + (g.costUsd ?? 0), 0);

  const columns: TableColumnsType<Generation> = [
    {
      title: "Template",
      dataIndex: "templateName",
      render: (v: string, row) =>
        v || (
          <Typography.Text type="secondary">
            {row.shotId ? "Video shot" : "—"}
          </Typography.Text>
        ),
    },
    {
      title: "Provider",
      responsive: ["md"],
      dataIndex: "provider",
      width: 120,
      render: (v: string, row) => (row.model ? `${v} / ${row.model}` : v),
    },
    {
      title: "Status",
      dataIndex: "status",
      width: 130,
      render: (v: Generation["status"]) => (
        <Tally status={v} />
      ),
    },
    {
      title: "Cost",
      dataIndex: "costUsd",
      width: 90,
      align: "right",
      render: (v: number | null) =>
        v == null ? <Typography.Text type="secondary">—</Typography.Text> : formatUsd(v),
    },
    {
      title: "Created",
      responsive: ["md"],
      dataIndex: "createdAt",
      width: 180,
      render: (v: string) => formatDateTime(v),
    },
    {
      title: "",
      key: "actions",
      width: 90,
      render: (_, row) => (
        <Popconfirm
          title="Delete this generation?"
          placement="topRight"
          okText="Delete"
          okButtonProps={{ danger: true }}
          onConfirm={() => handleDelete(row.id)}
        >
          <Button size="small" danger>
            Delete
          </Button>
        </Popconfirm>
      ),
    },
  ];

  return (
    <section>
      <Typography.Paragraph type="secondary" style={{ marginTop: 0 }}>
        History of running a prompt template through the AI provider.
        {knownCount > 0 && (
          <>
            {" "}
            Billed by fal so far: <strong>{formatUsd(totalCost)}</strong> over{" "}
            {knownCount} {knownCount === 1 ? "clip" : "clips"}.
          </>
        )}
      </Typography.Paragraph>
      {costNote && (
        <Typography.Paragraph type="secondary" style={{ marginTop: -8 }}>
          {costNote}
        </Typography.Paragraph>
      )}

      <Table<Generation>
        rowKey="id"
        columns={columns}
        dataSource={generations}
        loading={loading}
        pagination={false}
        scroll={{ x: "max-content" }}
        expandable={{
          expandedRowRender: (row) => (
            <div style={{ display: "grid", gap: 12 }}>
              <div>
                <Typography.Text type="secondary">Prompt sent</Typography.Text>
                <pre style={preStyle}>{row.inputPrompt}</pre>
              </div>
              {row.imageUrl && (
                <div>
                  <Typography.Text type="secondary">Starting image</Typography.Text>
                  <div style={{ wordBreak: "break-all" }}>
                    <a href={row.imageUrl} target="_blank" rel="noreferrer">
                      {row.imageUrl} ↗
                    </a>
                  </div>
                </div>
              )}
              {row.imageId && (
                <div>
                  <Typography.Text type="secondary">
                    Starting image (uploaded)
                  </Typography.Text>
                  <a
                    href={imageSrc(row.imageId)}
                    target="_blank"
                    rel="noreferrer"
                    style={{ display: "block", marginTop: 4 }}
                  >
                    {/* A plain <img>: it is a small, cookie-protected API
                        response, so next/image's optimizer has nothing to do. */}
                    {/* eslint-disable-next-line @next/next/no-img-element */}
                    <img
                      src={imageSrc(row.imageId)}
                      alt="Starting image"
                      style={{ maxWidth: 160, maxHeight: 160, borderRadius: 10 }}
                    />
                  </a>
                </div>
              )}
              <div>
                <Space align="center">
                  <Typography.Text type="secondary">
                    {row.status === "failed" ? "Error" : "Output"}
                  </Typography.Text>
                  {row.status === "succeeded" && row.outputKind === "text" && (
                    <Button
                      size="small"
                      type="text"
                      onClick={() => copyOutput(row.output)}
                    >
                      Copy
                    </Button>
                  )}
                </Space>
                {row.status === "succeeded" && row.outputKind === "video" ? (
                  <div style={{ marginTop: 4 }}>
                    <video
                      src={clipSrc(row)}
                      controls
                      style={{ maxWidth: "100%", maxHeight: 320, display: "block" }}
                    />
                    <a href={clipSrc(row)} target="_blank" rel="noreferrer">
                      Open video ↗
                    </a>
                    <StoredNote
                      key={row.id}
                      generationId={row.id}
                      storedUntil={row.storedUntil}
                      storedExpired={row.storedExpired}
                    />
                  </div>
                ) : (
                  <pre style={preStyle}>
                    {row.status === "pending"
                      ? "Waiting for the worker…"
                      : row.status === "failed"
                        ? row.error
                        : row.output}
                  </pre>
                )}
              </div>

              {row.status === "succeeded" && row.outputKind === "video" && (
                <div style={{ display: "grid", gap: 6 }}>
                  <Typography.Text type="secondary">
                    Products on this clip
                  </Typography.Text>
                  <ClipProducts
                    generationId={row.id}
                    catalog={catalog}
                    pinned={pinnedFor(row.id)}
                    onChange={(next) => replacePins(row.id, next)}
                  />
                </div>
              )}

              {row.status === "succeeded" && row.outputKind === "video" && (
                <div style={{ display: "grid", gap: 6 }}>
                  <Typography.Text type="secondary">YouTube</Typography.Text>
                  {uploadsFor(row.id).map((u) => (
                    <a
                      key={u.id}
                      href={u.url}
                      target="_blank"
                      rel="noreferrer"
                    >
                      ▶ {u.title} — {u.privacy} ↗
                    </a>
                  ))}
                  {uploadsFor(row.id).length > 0 &&
                    pinnedFor(row.id).length > 0 && (
                      <StudioChecklist
                        uploads={uploadsFor(row.id)}
                        pinned={pinnedFor(row.id)}
                        onCopy={copyOutput}
                      />
                    )}
                  <div>
                    <Button
                      size="small"
                      disabled={ytAccounts.length === 0}
                      onClick={() => setPublishing(row)}
                    >
                      Publish to YouTube
                    </Button>
                    {ytAccounts.length === 0 && (
                      <Typography.Text
                        type="secondary"
                        style={{ fontSize: 12, marginLeft: 8 }}
                      >
                        Connect a channel to YouTube first.
                      </Typography.Text>
                    )}
                  </div>
                </div>
              )}
            </div>
          ),
        }}
        locale={{
          emptyText: (
            <Empty
              image={Empty.PRESENTED_IMAGE_SIMPLE}
              description="Nothing generated yet. Run a prompt template and the result will appear here."
            />
          ),
        }}
      />

      <PublishYouTubeModal
        open={!!publishing}
        onClose={() => setPublishing(null)}
        onPublished={loadYouTube}
        generationId={publishing?.id ?? null}
        accounts={ytAccounts}
        defaultTitle={publishing?.templateName ?? ""}
      />
    </section>
  );
}

const preStyle: React.CSSProperties = {
  margin: "4px 0 0",
  whiteSpace: "pre-wrap",
  wordBreak: "break-word",
  fontFamily: "inherit",
};
