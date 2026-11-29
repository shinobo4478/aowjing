"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import { getKeyframeModels, getLatestKeyframe, getProfile, getVideo, getWorkflow, saveWorkflowState } from "@/lib/api";
import type { Keyframe, KeyframeModels, Profile, Shot, Video, VideoScene, Workflow, WorkflowState } from "@/lib/types";

/** Everything the steps of a workflow share. */
export interface WfCtx {
  workflow: Workflow;
  state: WorkflowState;
  profile: Profile;
  video: Video;
  shots: Shot[];
  /** The places of the video when it happens in more than one (shots name theirs). */
  scenes: VideoScene[];
  models: KeyframeModels;
  /** The picture model in use (a key) and what one picture costs. */
  model: string;
  pricePerPicture: number;
  /** Changes the state and saves it (in order, so a quick second change cannot be lost). */
  patch: (change: (s: WorkflowState) => WorkflowState) => void;
  /** Reloads the video and its shots (after a picture was assigned, a scene set, …). */
  reloadVideo: () => Promise<Shot[]>;
}

export interface WfData {
  ctx: WfCtx | null;
  error: string | null;
}

const normalize = (s: Partial<WorkflowState> | undefined): WorkflowState => ({ ...(s ?? {}), v: 1 });

/** Loads a workflow with its profile, video, shots and the picture models. */
export function useWorkflow(workflowId: string): WfData {
  const [workflow, setWorkflow] = useState<Workflow | null>(null);
  const [profile, setProfile] = useState<Profile | null>(null);
  const [video, setVideo] = useState<Video | null>(null);
  const [shots, setShots] = useState<Shot[]>([]);
  const [scenes, setScenes] = useState<VideoScene[]>([]);
  const [models, setModels] = useState<KeyframeModels | null>(null);
  const [error, setError] = useState<string | null>(null);

  // The latest state, updated at once by patch(), and a chain that saves one change after another.
  const stateRef = useRef<WorkflowState>(normalize(undefined));
  const [state, setState] = useState<WorkflowState>(normalize(undefined));
  const saving = useRef<Promise<unknown>>(Promise.resolve());

  const load = useCallback(async () => {
    try {
      const w = await getWorkflow(workflowId);
      stateRef.current = normalize(w.state);
      setState(stateRef.current);
      setWorkflow(w);
      const [p, m] = await Promise.all([getProfile(w.profileId), getKeyframeModels()]);
      setProfile(p);
      setModels(m);
      if (w.videoId) {
        const v = await getVideo(w.videoId);
        setVideo(v.video);
        setShots(v.shots);
        setScenes(v.scenes ?? []);
      } else {
        setError("The video of this workflow was deleted.");
      }
    } catch (err) {
      setError(err instanceof Error ? err.message : "Failed to load the workflow.");
    }
  }, [workflowId]);

  useEffect(() => {
    void load();
  }, [load]);

  const reloadVideo = useCallback(async () => {
    if (!workflow?.videoId) return [];
    const v = await getVideo(workflow.videoId);
    setVideo(v.video);
    setShots(v.shots);
    setScenes(v.scenes ?? []);
    return v.shots;
  }, [workflow?.videoId]);

  const patch = useCallback(
    (change: (s: WorkflowState) => WorkflowState) => {
      const next = change(stateRef.current);
      stateRef.current = next;
      setState(next);
      saving.current = saving.current
        .then(() => saveWorkflowState(workflowId, next))
        .catch(() => {
          /* the next change saves the whole state again */
        });
    },
    [workflowId],
  );

  if (error && !workflow) return { ctx: null, error };
  if (!workflow || !profile || !video || !models) return { ctx: null, error };

  const model = state.pictureModel && models.models.some((m) => m.key === state.pictureModel)
    ? state.pictureModel
    : (models.models[0]?.key ?? "");
  const pricePerPicture = models.models.find((m) => m.key === model)?.priceUsd ?? 0;

  return {
    ctx: { workflow, state, profile, video, shots, scenes, models, model, pricePerPicture, patch, reloadVideo },
    error,
  };
}

/**
 * The newest picture request kept for a place (a workflow's cast member or scene option),
 * polled every 3 seconds while it is still being made. `refresh` asks again at once (after
 * a new request was made).
 */
export function useKeyframeContext(profileId: string, context: string) {
  const [kf, setKf] = useState<Keyframe | null>(null);
  const [loaded, setLoaded] = useState(false);

  const refresh = useCallback(async () => {
    try {
      setKf(await getLatestKeyframe(profileId, context));
    } catch {
      /* keep what was shown */
    } finally {
      setLoaded(true);
    }
  }, [profileId, context]);

  useEffect(() => {
    void refresh();
  }, [refresh]);

  const pending = kf?.status === "pending";
  useEffect(() => {
    if (!pending) return;
    const iv = setInterval(() => void refresh(), 3000);
    return () => clearInterval(iv);
  }, [pending, refresh]);

  return { kf, loaded, refresh };
}
