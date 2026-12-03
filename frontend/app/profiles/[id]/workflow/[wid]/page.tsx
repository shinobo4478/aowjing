"use client";

import { use, useState } from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { App, Breadcrumb, Button, Popconfirm, Result, Space, Spin, Typography } from "antd";
import { deleteWorkflow } from "@/lib/api";
import { pageLede } from "@/lib/ui";
import { planPictures } from "@/lib/workflowPictures";
import CastStep from "./CastStep";
import ClipsStep from "./ClipsStep";
import FlowStep, { type StepStatus } from "./FlowStep";
import PicturesStep from "./PicturesStep";
import SceneStep from "./SceneStep";
import { useWorkflow } from "./useWorkflow";

/**
 * A workflow: the idea, its draft, then the steps up to the button that makes the clips. The
 * first unfinished step is the current one and has a light running round its frame; each paid
 * step asks for the price first. Semi-manual: nothing runs unless the owner pressed it, and
 * what is done here is saved on the server, so it can be left and come back to.
 */
export default function WorkflowPage({ params }: { params: Promise<{ id: string; wid: string }> }) {
  const { id, wid } = use(params);
  const router = useRouter();
  const { message } = App.useApp();
  const { ctx, error } = useWorkflow(wid);
  const [deleting, setDeleting] = useState(false);

  if (error && !ctx) {
    return (
      <Result
        status="404"
        title="Workflow not available"
        subTitle={error}
        extra={
          <Link href={`/profiles/${id}?tab=videos`}>
            <Button type="primary">Back to videos</Button>
          </Link>
        }
      />
    );
  }
  if (!ctx) {
    return (
      <div style={{ textAlign: "center", paddingTop: 80 }}>
        <Spin />
      </div>
    );
  }

  const { state, shots, video, profile } = ctx;
  const castDone = !!(state.cast?.done || state.cast?.skipped);
  const review = state.format === "review";
  const oneClip = review || state.format === "singletake";
  // A one-clip review or single take happens in the place the draft wrote: there is no scene step.
  const sceneDone = oneClip || !!(state.scene?.done || state.scene?.skipped);
  const picturesDone =
    shots.length > 0 &&
    planPictures(
      shots.map((s) => ({
        id: s.id,
        picturePrompt: s.picturePrompt,
        endPicturePrompt: s.endPicturePrompt,
        imageId: s.imageId,
        endImageId: s.endImageId,
        hasImageUrl: s.imageUrl !== "",
      })),
      {},
    ).done;
  const clipsDone = !!state.clips?.started;

  // The first step that is not done is the current one; those before it are done, after it wait.
  const flags = [castDone, sceneDone, picturesDone, clipsDone];
  const current = flags.findIndex((d) => !d);
  const statusOf = (i: number): StepStatus => (current === -1 || i < current ? "done" : i === current ? "current" : "todo");

  const totalSeconds = shots.reduce((n, s) => n + s.seconds, 0);

  async function remove() {
    setDeleting(true);
    try {
      await deleteWorkflow(wid);
      message.success("Workflow deleted. The video is still in the Videos tab.");
      router.push(`/profiles/${id}?tab=videos`);
    } catch (err) {
      message.error(err instanceof Error ? err.message : "Failed to delete.");
      setDeleting(false);
    }
  }

  return (
    <>
      {/* Back, above the breadcrumb like every page: to the profile's list of videos. */}
      <Button onClick={() => router.push(`/profiles/${id}?tab=videos`)} style={{ marginBottom: 12 }}>
        ← กลับ
      </Button>
      <Breadcrumb
        style={{ marginBottom: 20 }}
        items={[
          { title: <Link href="/profiles">Profiles</Link> },
          { title: <Link href={`/profiles/${id}`}>{profile.name}</Link> },
          { title: <Link href={`/profiles/${id}?tab=videos`}>Videos</Link> },
          { title: "Workflow" },
        ]}
      />

      <Typography.Title level={2} style={{ margin: 0 }}>
        {video.title}
      </Typography.Title>
      <Typography.Paragraph type="secondary" style={{ ...pageLede, margin: "8px 0 4px", maxWidth: "70ch" }}>
        {ctx.workflow.idea}
      </Typography.Paragraph>
      <Space wrap style={{ margin: "8px 0 24px" }}>
        <Link href={`/profiles/${id}?tab=videos&video=${video.id}`}>
          <Button>เปิดวิดีโอ</Button>
        </Link>
        <Popconfirm
          title="Delete this workflow?"
          description="The video, its shots and every picture made stay. Only the workflow's own progress is removed."
          okText="Delete workflow"
          okButtonProps={{ danger: true, loading: deleting }}
          onConfirm={() => void remove()}
        >
          <Button danger>Delete workflow</Button>
        </Popconfirm>
      </Space>

      <div style={{ display: "grid", gap: 16, maxWidth: 1000 }}>
        <FlowStep
          n={1}
          title="ไอเดียและร่าง · Idea & draft"
          subtitle={
            review
              ? `AI เขียนรีวิวแล้ว: คลิปเดียว ${totalSeconds} วินาที ${shots[0]?.beats.length ?? 0} จังหวะ พร้อมบทพูด`
              : `AI เขียนร่างแล้ว: ${shots.length} ช็อต รวม ${totalSeconds} วินาที`
          }
          status="done"
        >
          <Typography.Text type="secondary" style={{ fontSize: 13 }}>
            ฉากของร่าง: {video.sceneTh || video.scene || "—"}
          </Typography.Text>
        </FlowStep>
        <CastStep ctx={ctx} status={statusOf(0)} />
        {!oneClip && <SceneStep ctx={ctx} status={statusOf(1)} />}
        <PicturesStep ctx={ctx} status={statusOf(2)} />
        <ClipsStep ctx={ctx} status={statusOf(3)} />
      </div>
    </>
  );
}
