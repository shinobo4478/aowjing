"use client";

import { use, useEffect, useState } from "react";
import { useRouter, usePathname, useSearchParams } from "next/navigation";
import Link from "next/link";
import {
  App,
  Breadcrumb,
  Button,
  Divider,
  Modal,
  Popconfirm,
  Result,
  Space,
  Spin,
  Typography,
} from "antd";
import { deleteProfile, getProfile, updateProfile } from "@/lib/api";
import type { Profile } from "@/lib/types";
import { mobileModal } from "@/lib/ui";
import { applyCover, coverErrorMessage } from "../CoverField";
import ProfileForm from "../ProfileForm";
import CodeFilmsSection from "./CodeFilmsSection";
import ChannelsSection from "./ChannelsSection";
import GenerationsSection from "./GenerationsSection";
import ProfileSlate from "./ProfileSlate";
import PromptTemplatesSection from "./PromptTemplatesSection";
import CastSection from "./CastSection";
import VideosSection from "./VideosSection";

type SectionKey = "videos" | "films" | "generations" | "templates" | "cast" | "channels";

// The profile's home is a set of huge buttons; each opens its own inner page (?tab=<key>).
const SECTIONS: { key: SectionKey; icon: string; title: string; sub: string; from: string; to: string }[] = [
  { key: "videos", icon: "🎬", title: "Videos", sub: "สร้างและแก้วิดีโอ ร่างด้วย AI Workflow", from: "#7c3aed", to: "#2563eb" },
  { key: "films", icon: "🎥", title: "Code films", sub: "ฟิล์มสำเร็จจาก Lemo-Opuscar: นำเข้า ดู และโพสต์", from: "#1e3a8a", to: "#db2777" },
  { key: "generations", icon: "🎞️", title: "Generations", sub: "คลิปที่สร้างแล้ว ราคา และสถานะ", from: "#0ea5e9", to: "#14b8a6" },
  { key: "templates", icon: "📝", title: "Prompt templates", sub: "แม่แบบพรอมต์สำหรับสร้างคลิป", from: "#f59e0b", to: "#ef4444" },
  { key: "cast", icon: "🎭", title: "Cast library", sub: "คลังตัวละครที่ใช้ซ้ำหลายเรื่อง", from: "#ec4899", to: "#8b5cf6" },
  { key: "channels", icon: "📡", title: "Channels", sub: "ช่องที่เชื่อมไว้สำหรับโพสต์", from: "#22c55e", to: "#0d9488" },
];

export default function ProfileDetailPage({
  params,
}: {
  params: Promise<{ id: string }>;
}) {
  const { id } = use(params);
  const router = useRouter();
  const pathname = usePathname();
  const search = useSearchParams();
  const { message } = App.useApp();
  const [profile, setProfile] = useState<Profile | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [editing, setEditing] = useState(false);
  const [genTick, setGenTick] = useState(0);
  const [deleting, setDeleting] = useState(false);

  useEffect(() => {
    getProfile(id)
      .then(setProfile)
      .catch((err) =>
        setError(err instanceof Error ? err.message : "Failed to load."),
      );
  }, [id]);

  // No ?tab= = the profile's home (the huge buttons).
  const tabParam = search.get("tab");
  const section = SECTIONS.find((x) => x.key === tabParam) ?? null;

  // Switches tab via the URL (the single source of truth for `activeTab`),
  // dropping any one-off query params like the OAuth callback's ?yt=/&reason=.
  function setTab(key: string) {
    router.push(`${pathname}?tab=${key}`);
  }

  async function handleDelete() {
    setDeleting(true);
    try {
      await deleteProfile(id);
      message.success("Profile deleted.");
      router.push("/profiles");
    } catch (err) {
      message.error(err instanceof Error ? err.message : "Failed to delete.");
      setDeleting(false);
    }
  }

  if (error) {
    return (
      <Result
        status="404"
        title="Profile not available"
        subTitle={error}
        extra={
          <Link href="/profiles">
            <Button type="primary">Back to profiles</Button>
          </Link>
        }
      />
    );
  }

  if (!profile) {
    return (
      <div style={{ textAlign: "center", paddingTop: 80 }}>
        <Spin />
      </div>
    );
  }

  // The one back button, above the breadcrumb: an open video goes back to the list of videos, an inner page to the
  // profile home, the home to the list of profiles.
  const openVideo = (section?.key === "videos" && !!search.get("video")) || (section?.key === "films" && !!search.get("film"));
  function back() {
    if (openVideo) router.replace(`${pathname}?tab=${section?.key}`);
    else router.push(section ? pathname : "/profiles");
  }

  return (
    <>
      <Button onClick={back} style={{ marginBottom: 12 }}>
        ← กลับ
      </Button>
      <Breadcrumb
        style={{ marginBottom: 20 }}
        items={[
          { title: <Link href="/profiles">Profiles</Link> },
          section
            ? { title: <Link href={pathname}>{profile.name}</Link> }
            : { title: profile.name },
          ...(section
            ? [{ title: openVideo ? <Link href={`${pathname}?tab=${section.key}`}>{section.title}</Link> : section.title }]
            : []),
        ]}
      />

      <ProfileSlate
        compact={section !== null}
        profile={profile}
        actions={
          <Space wrap>
            <Button onClick={() => setEditing(true)}>Edit</Button>
          </Space>
        }
      />

      {!section && (
        <div
          style={{
            marginTop: 32,
            display: "grid",
            gridTemplateColumns: "repeat(auto-fill, minmax(260px, 1fr))",
            gap: 20,
          }}
        >
          {SECTIONS.map((x) => (
            <Link
              key={x.key}
              href={`${pathname}?tab=${x.key}`}
              style={{
                display: "flex",
                flexDirection: "column",
                justifyContent: "space-between",
                minHeight: 190,
                padding: 24,
                borderRadius: 20,
                color: "#fff",
                background: `linear-gradient(135deg, ${x.from}, ${x.to})`,
                boxShadow: "0 8px 24px rgba(0,0,0,0.18)",
              }}
            >
              <span style={{ fontSize: 56, lineHeight: 1 }}>{x.icon}</span>
              <span>
                <Typography.Text strong style={{ display: "block", color: "#fff", fontSize: 22 }}>
                  {x.title}
                </Typography.Text>
                <Typography.Text style={{ color: "rgba(255,255,255,0.85)" }}>{x.sub}</Typography.Text>
              </span>
            </Link>
          ))}
        </div>
      )}

      <div style={{ marginTop: section ? 24 : 0 }}>
        {section?.key === "videos" && (
          <VideosSection
            profileId={id}
            provider={profile.provider}
            videoModel={profile.videoModel}
            defaultFormat={profile.defaultFormat}
            defaultCamera={profile.defaultCamera}
            videoAudio={profile.videoAudio}
            narratorVoice={profile.narratorVoice}
          />
        )}
        {section?.key === "films" && <CodeFilmsSection profileId={id} />}
        {section?.key === "generations" && <GenerationsSection profileId={id} refreshTick={genTick} />}
        {section?.key === "templates" && (
          <PromptTemplatesSection
            profileId={id}
            provider={profile.provider}
            videoModel={profile.videoModel}
            videoAudio={profile.videoAudio}
            onGenerated={() => {
              setGenTick((t) => t + 1);
              setTab("generations");
            }}
          />
        )}
        {section?.key === "cast" && <CastSection profileId={id} provider={profile.provider} />}
        {section?.key === "channels" && <ChannelsSection profileId={id} />}
      </div>

      <Modal
        title="Edit profile"
        open={editing}
        onCancel={() => setEditing(false)}
        footer={null}
        destroyOnHidden
        {...mobileModal}
      >
        <ProfileForm
          initial={{
            name: profile.name,
            niche: profile.niche,
            description: profile.description,
            provider: profile.provider,
            videoStyle: profile.videoStyle,
            videoModel: profile.videoModel,
            videoAudio: profile.videoAudio,
            lookNotes: profile.lookNotes,
            narratorVoice: profile.narratorVoice,
            defaultFormat: profile.defaultFormat,
            defaultCamera: profile.defaultCamera,
            storyTone: profile.storyTone,
            storyPacing: profile.storyPacing,
            pictureText: profile.pictureText,
          }}
          coverImageId={profile.coverImageId}
          submitLabel="Save changes"
          onSubmit={async (input, cover) => {
            const saved = await updateProfile(id, input);
            setProfile(saved);
            try {
              setProfile(await applyCover(id, saved, cover));
            } catch (err) {
              // The profile itself is saved; the dialog stays open to say the cover was not.
              throw new Error(`Profile saved, but the cover was not changed: ${coverErrorMessage(err)}`);
            }
            setEditing(false);
            message.success("Profile updated.");
          }}
        />
        <Divider style={{ margin: "24px 0 16px" }} />
        <Popconfirm
          title="Delete this profile?"
          description="Its channels, templates and generations are deleted too. This can't be undone."
          okText="Delete profile"
          okButtonProps={{ danger: true, loading: deleting }}
          onConfirm={handleDelete}
        >
          <Button danger block>
            Delete this profile
          </Button>
        </Popconfirm>
      </Modal>
    </>
  );
}
