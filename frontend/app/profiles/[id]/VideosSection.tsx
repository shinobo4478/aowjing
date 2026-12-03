"use client";

import { useEffect, useState } from "react";
import { usePathname, useRouter, useSearchParams } from "next/navigation";
import { Alert, App, Button, Card, Col, Empty, Flex, Form, Input, Modal, Popconfirm, Row, Segmented, Space, Table, Tooltip, Typography } from "antd";
import type { TableColumnsType } from "antd";
import PortraitCover from "@/components/PortraitCover";
import Stripe from "@/components/Stripe";
import AspectField from "@/components/AspectField";
import CameraField from "@/components/CameraField";
import VideoModelField from "@/components/VideoModelField";
import { ApiError, createVideo, getStudioPricing, getVideo, imageSrc, listVideos, listWorkflows } from "@/lib/api";
import { formatDateTime, formatFull, formatRelativeDay } from "@/lib/format";
import { tapeColor } from "@/lib/tape";
import { makesVideo, type ProviderKey, type Shot, type StudioPricing, type Video, type Workflow } from "@/lib/types";
import { mobileModal } from "@/lib/ui";
import DraftModal from "./DraftModal";
import { PlayAllModal } from "./PlayAll";
import VideoEditor from "./VideoEditor";

// The layout is remembered in this browser (like the Profiles page); Cards by default.
const VIEW_KEY = "acmp.videos.view";
const SIZE_KEY = "acmp.videos.size";
type View = "list" | "cards";
type Size = "default" | "small";

/**
 * A profile's videos: each an ordered list of shots with its own prompts,
 * lengths and starting pictures. The open video is kept in the URL
 * (?tab=videos&video=<id>) so a reload or a link returns to it.
 */
// The icons of the play and Workflow buttons (no icon package in the app).
const PlayGlyph = () => (
  <svg viewBox="0 0 16 16" aria-hidden="true">
    <path d="M5 3.2v9.6l7.8-4.8z" fill="currentColor" />
  </svg>
);
const FlowGlyph = () => (
  <svg viewBox="0 0 16 16" fill="none" stroke="currentColor" strokeWidth="1.6" strokeLinecap="round" aria-hidden="true">
    <circle cx="3.5" cy="3.5" r="1.9" />
    <circle cx="3.5" cy="12.5" r="1.9" />
    <circle cx="12.5" cy="8" r="1.9" />
    <path d="M5.4 3.5H7a2 2 0 0 1 2 2V8m-3.6 4.5H7a2 2 0 0 0 2-2V8h1.6" />
  </svg>
);

export default function VideosSection({
  profileId,
  provider,
  videoModel,
  videoAudio,
  narratorVoice,
  defaultFormat,
  defaultCamera,
}: {
  profileId: string;
  provider: ProviderKey;
  /** The kind of film the profile mostly makes: where the Draft and Workflow boxes start. */
  defaultFormat: string;
  /** The profile's camera default ("gentle" or "static"): where each new video starts. */
  defaultCamera: string;
  videoModel: string;
  videoAudio: boolean;
  /** The profile's narrator voice key ("" = none): who speaks the narration. */
  narratorVoice: string;
}) {
  const { message } = App.useApp();
  const [playing, setPlaying] = useState<{ videoId: string; shots: Shot[] } | null>(null);
  const [playLoading, setPlayLoading] = useState<string | null>(null);
  const router = useRouter();
  const pathname = usePathname();
  const search = useSearchParams();
  const openId = search.get("video");

  const [videos, setVideos] = useState<Video[]>([]);
  const [loading, setLoading] = useState(true);
  const [creating, setCreating] = useState(false);
  const [drafting, setDrafting] = useState(false);
  // The workflows of this profile, by the video they belong to.
  const [workflows, setWorkflows] = useState<Record<string, Workflow>>({});
  const [title, setTitle] = useState("");
  const [titleError, setTitleError] = useState<string | null>(null);
  // The new video's model and sound: they start at the profile's defaults each time the box opens.
  const [newModel, setNewModel] = useState(videoModel);
  const [newAudio, setNewAudio] = useState(videoAudio);
  // The frame shape of the new video (a model that cannot make it, Veo for 1:1, is not selectable).
  const [newAspect, setNewAspect] = useState("9:16");
  const [newCamera, setNewCamera] = useState(defaultCamera === "static" ? "static" : "gentle");
  const [pricing, setPricing] = useState<StudioPricing | null>(null);
  const [busy, setBusy] = useState(false);
  const [view, setViewState] = useState<View>("cards");
  // Size is its own choice, apart from the layout. Default = small.
  const [size, setSizeState] = useState<Size>("small");
  // Read the remembered layout after mount (the first render must match the server's).
  useEffect(() => {
    try {
      const v = window.localStorage.getItem(VIEW_KEY);
      if (v === "list" || v === "cards") setViewState(v);
      const z = window.localStorage.getItem(SIZE_KEY);
      if (z === "default") setSizeState("default");
    } catch {
      /* no storage: keep the default */
    }
  }, []);
  const setSize = (v: Size) => {
    setSizeState(v);
    try {
      window.localStorage.setItem(SIZE_KEY, v);
    } catch {
      /* the choice just is not remembered */
    }
  };
  const setView = (v: View) => {
    setViewState(v);
    try {
      window.localStorage.setItem(VIEW_KEY, v);
    } catch {
      /* the choice just is not remembered */
    }
  };

  // Reloads the list whenever it is shown again (it comes back from an open video).
  useEffect(() => {
    if (openId) return;
    let cancelled = false;
    listWorkflows(profileId)
      .then((list) => {
        if (!cancelled) setWorkflows(Object.fromEntries(list.filter((w) => w.videoId).map((w) => [w.videoId, w])));
      })
      .catch(() => {
        /* the Workflow buttons just stay hidden */
      });
    listVideos(profileId)
      .then((v) => {
        if (!cancelled) setVideos(v);
      })
      .catch((err) =>
        message.error(err instanceof Error ? err.message : "Failed to load videos."),
      )
      .finally(() => {
        if (!cancelled) setLoading(false);
      });
    return () => {
      cancelled = true;
    };
  }, [profileId, openId, message]);

  const open = (id: string) => router.replace(`${pathname}?tab=videos&video=${id}`);
  const backToList = () => router.replace(`${pathname}?tab=videos`);
  const openWorkflow = (id: string) => router.push(`/profiles/${profileId}/workflow/${id}`);

  async function create() {
    setBusy(true);
    setTitleError(null);
    try {
      const v = await createVideo(profileId, title, newModel, newAudio, newAspect, newCamera);
      setCreating(false);
      setTitle("");
      open(v.id);
    } catch (err) {
      const field =
        err instanceof ApiError && err.fieldErrors ? err.fieldErrors.title : undefined;
      if (field) setTitleError(field);
      else message.error(err instanceof Error ? err.message : "Failed to create the video.");
    } finally {
      setBusy(false);
    }
  }

  if (openId) {
    return (
      <VideoEditor
        key={openId}
        videoId={openId}
        profileId={profileId}
        narratorVoice={narratorVoice}
        onBack={backToList}
      />
    );
  }

  // "▶ เล่นวิดีโอ" on a card: load the video's shots, then open the same player as inside the video.
  async function play(videoId: string) {
    setPlayLoading(videoId);
    try {
      const r = await getVideo(videoId);
      if (!r.shots.some((s) => s.take?.output)) {
        message.info("ยังไม่มีคลิปที่สร้างเสร็จให้เล่น");
        return;
      }
      setPlaying({ videoId, shots: r.shots });
    } catch (err) {
      message.error(err instanceof Error ? err.message : "Failed to load the video.");
    } finally {
      setPlayLoading(null);
    }
  }

  const columns: TableColumnsType<Video> = [
    {
      // The starting picture of shot 1, or (none yet) a piece of the profile's stripe.
      title: "",
      key: "thumb",
      width: 72,
      render: (_, row) => (
        <button
          type="button"
          aria-label={`Open ${row.title}`}
          onClick={() => open(row.id)}
          style={{ padding: 0, border: 0, background: "none", cursor: "pointer", display: "block" }}
        >
          <div style={{ width: 48, height: 64, borderRadius: 8, overflow: "hidden" }}>
            {row.thumbImageId ? (
              // The API serves it with the session cookie and it is a picture of unknown size, so next/image cannot optimize it.
              // eslint-disable-next-line @next/next/no-img-element
              <img
                src={imageSrc(row.thumbImageId)}
                alt=""
                style={{ width: "100%", height: "100%", objectFit: "cover", objectPosition: "50% 25%", display: "block" }}
              />
            ) : (
              <Stripe color={tapeColor(profileId)} size={8} style={{ width: "100%", height: "100%" }} />
            )}
          </div>
        </button>
      ),
    },
    {
      title: "Title",
      dataIndex: "title",
      render: (v: string, row) => (
        <Button type="link" style={{ padding: 0, height: "auto" }} onClick={() => open(row.id)}>
          {v}
        </Button>
      ),
    },
    { title: "Shots", dataIndex: "shotCount", width: 90, responsive: ["md"] },
    {
      title: "Length",
      responsive: ["md"],
      dataIndex: "totalSeconds",
      width: 100,
      render: (v: number) => `${v} s`,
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
      width: 260,
      render: (_, row) => (
        <Space onClick={(e) => e.stopPropagation()}>
          <Button
            className="acmp-card-btn acmp-play-btn"
            icon={<PlayGlyph />}
            loading={playLoading === row.id}
            disabled={row.shotCount === 0}
            onClick={() => void play(row.id)}
          >
            เล่นวิดีโอ
          </Button>
          {workflows[row.id] && (
            <Button className="acmp-card-btn acmp-flow-btn" icon={<FlowGlyph />} onClick={() => openWorkflow(workflows[row.id].id)}>
              Workflow
            </Button>
          )}
        </Space>
      ),
    },
  ];

  return (
    <section>
      {!makesVideo(provider) && (
        <Alert
          type="info"
          showIcon
          style={{ marginBottom: 16, maxWidth: 640 }}
          title="Videos are made with fal.ai. Switch this profile's generator to fal.ai video to create one."
        />
      )}

      <Flex justify="space-between" align="center" gap={8} wrap>
        <Flex gap={12} wrap>
          <Segmented<View>
            aria-label="Layout"
            value={view}
            onChange={setView}
            options={[
              { value: "list", label: "List" },
              { value: "cards", label: "Cards" },
            ]}
          />
          <Segmented<Size>
            aria-label="Size"
            value={size}
            onChange={setSize}
            options={[
              { value: "default", label: "Default" },
              { value: "small", label: "Small" },
            ]}
          />
        </Flex>
        <Flex gap={8}>
        <Button
          type="primary"
          disabled={!makesVideo(provider)}
          onClick={() => setDrafting(true)}
          style={makesVideo(provider) ? { background: "linear-gradient(135deg, #7c3aed 0%, #2563eb 100%)", border: "none", color: "#fff" } : undefined}
        >
          ✨ Draft with AI
        </Button>
        <Button
          disabled={!makesVideo(provider)}
          onClick={() => {
            setNewModel(videoModel);
            setNewAudio(videoAudio);
            if (!pricing) getStudioPricing().then(setPricing).catch(() => {});
            setCreating(true);
          }}
        >
          New video
        </Button>
        </Flex>
      </Flex>

      {view === "list" || (!loading && videos.length === 0) ? (
        <Table<Video>
          rowKey="id"
          columns={columns}
          size={size === "small" ? "small" : "middle"}
          dataSource={videos}
          loading={loading}
          pagination={false}
          style={{ marginTop: 12 }}
          scroll={{ x: "max-content" }}
          onRow={(row) => ({ onClick: () => open(row.id), style: { cursor: "pointer" } })}
          locale={{
            emptyText: (
              <Empty
                image={Empty.PRESENTED_IMAGE_SIMPLE}
                description="No videos yet. A video is a list of shots, each with its own prompt, length and starting picture."
              />
            ),
          }}
        />
      ) : (
        <Row gutter={[16, 16]} style={{ marginTop: 12 }}>
          {videos.map((v) => (
            <Col key={v.id} {...(size === "small" ? { xs: 12, sm: 8, md: 6, lg: 4, xl: 4 } : { xs: 24, sm: 12, lg: 8, xl: 6 })}>
              <Card
                hoverable
                onClick={() => open(v.id)}
                cover={
                  <PortraitCover
                    id={profileId}
                    imageId={v.thumbImageId}
                    meta={[`${v.shotCount} shot${v.shotCount === 1 ? "" : "s"}`, `${v.totalSeconds} s`]}
                    bigBand={size !== "small"}
                    // The day it was made, shortest form (Today, Yesterday, else "3 Dec"); the full date and time in a tooltip.
                    corner={
                      <Tooltip title={formatFull(v.createdAt)}>
                        <span>{formatRelativeDay(v.createdAt)}</span>
                      </Tooltip>
                    }
                  />
                }
                styles={{ body: { padding: size === "small" ? 10 : 16 } }}
                style={{ height: "100%", overflow: "hidden" }}
              >
                {/* One line; a longer title ends in … and shows whole in a tooltip. */}
                <Typography.Text
                  strong
                  ellipsis={{ tooltip: v.title }}
                  style={{ fontSize: size === "small" ? 14 : 17, display: "block" }}
                >
                  {v.title}
                </Typography.Text>
                <Space
                  wrap
                  size={size === "small" ? 4 : 8}
                  style={{ marginTop: size === "small" ? 8 : 12 }}
                  onClick={(e) => e.stopPropagation()}
                >
                  <Tooltip title={size === "small" ? "เล่นวิดีโอ" : undefined}>
                    <Button
                      className={`acmp-card-btn acmp-play-btn${size === "small" ? " is-icon" : ""}`}
                      aria-label="เล่นวิดีโอ"
                      icon={<PlayGlyph />}
                      loading={playLoading === v.id}
                      disabled={v.shotCount === 0}
                      onClick={() => void play(v.id)}
                    >
                      {size === "small" ? null : "เล่นวิดีโอ"}
                    </Button>
                  </Tooltip>
                  {workflows[v.id] && (
                    <Tooltip title={size === "small" ? "Workflow" : undefined}>
                      <Button
                        className={`acmp-card-btn acmp-flow-btn${size === "small" ? " is-icon" : ""}`}
                        aria-label="Workflow"
                        icon={<FlowGlyph />}
                        onClick={() => openWorkflow(workflows[v.id].id)}
                      >
                        {size === "small" ? null : "Workflow"}
                      </Button>
                    </Tooltip>
                  )}
                </Space>
              </Card>
            </Col>
          ))}
        </Row>
      )}

      {playing && (
        <PlayAllModal videoId={playing.videoId} shots={playing.shots} open onClose={() => setPlaying(null)} />
      )}

      <DraftModal
        open={drafting}
        profileId={profileId}
        defaultFormat={defaultFormat}
        defaultCamera={defaultCamera}
        videoModel={videoModel}
        videoAudio={videoAudio}
        onClose={() => setDrafting(false)}
        onDrafted={(v) => {
          setDrafting(false);
          open(v.id);
        }}
        onWorkflow={(w) => {
          setDrafting(false);
          openWorkflow(w.id);
        }}
      />

      <Modal
        title="New video"
        open={creating}
        onCancel={() => setCreating(false)}
        footer={null}
        destroyOnHidden
        {...mobileModal}
      >
        <Form layout="vertical" onFinish={() => void create()}>
          <Form.Item
            label="Title"
            validateStatus={titleError ? "error" : undefined}
            help={titleError ?? undefined}
          >
            <Input
              value={title}
              onChange={(e) => setTitle(e.target.value)}
              maxLength={120}
              placeholder="The cat and the plastic bag"
              autoFocus
            />
          </Form.Item>
          <Form.Item label="โมเดลวิดีโอ · Video model" extra="เริ่มจากค่าเริ่มต้นของ Profile เปลี่ยนทีหลังได้ในหน้าวิดีโอ">
            <VideoModelField
              model={newModel}
              audio={newAudio}
              pricing={pricing}
              aspect={newAspect}
              onChange={(m, a) => {
                setNewModel(m);
                setNewAudio(a);
              }}
            />
          </Form.Item>
          <Form.Item label="ขนาดภาพ · Frame shape" extra="เลือกครั้งเดียวตอนสร้าง ใช้กับทุกรูปและทุกคลิปของวิดีโอนี้">
            <AspectField value={newAspect} onChange={setNewAspect} pricing={pricing} model={newModel} />
          </Form.Item>
          <Form.Item label="กล้อง · Camera" extra="มีผลกับสิ่งที่ AI เขียนเป็นประโยคกล้องของแต่ละช็อต (Draft, แก้ช็อต, ตรวจ)">
            <CameraField value={newCamera} onChange={setNewCamera} />
          </Form.Item>
          <Button type="primary" htmlType="submit" loading={busy} disabled={title.trim() === ""}>
            Create
          </Button>
        </Form>
      </Modal>
    </section>
  );
}
