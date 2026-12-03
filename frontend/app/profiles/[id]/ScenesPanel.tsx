"use client";

import { useState } from "react";
import { App, Button, Card, Input, Popconfirm, Select, Space, Typography } from "antd";
import { assignShotScenes, createScene, deleteScene, imageSrc, updateScene } from "@/lib/api";
import { usePromptPair } from "@/lib/promptPair";
import { sceneLabel } from "@/lib/scenes";
import type { Shot, VideoScene } from "@/lib/types";
import PromptPairField from "./PromptPairField";
import { SoundField } from "./SceneBox";

/** The most places one video may have (the server refuses more). */
const MAX_SCENES = 8;

/**
 * The other places of a video that happens in more than one (a short film). The video's own
 * scene (the box above) stays the main place; each shot says which place it happens in.
 * A place is Thai for the owner and English for the picture model, like the main scene.
 */
export default function ScenesPanel({
  videoId,
  scenes,
  shots,
  makesSound,
  onScenes,
  onShots,
}: {
  videoId: string;
  scenes: VideoScene[];
  shots: Shot[];
  /** The video's model makes the sound of its clips (Gemini Omni): each place has its own sound too. */
  makesSound?: boolean;
  onScenes: (next: VideoScene[]) => void;
  onShots: (changed: Shot[]) => void;
}) {
  const { message } = App.useApp();
  const [adding, setAdding] = useState(false);

  async function add() {
    setAdding(true);
    try {
      const made = await createScene(videoId, { name: "", scene: "", sceneTh: "", imageId: "" });
      onScenes([...scenes, made]);
    } catch (err) {
      message.error(err instanceof Error ? err.message : "Failed to add the scene.");
    } finally {
      setAdding(false);
    }
  }

  return (
    <Card size="small" style={{ marginBottom: 16 }} title="หลายฉาก · More places">
      <Typography.Text type="secondary" style={{ fontSize: 12 }}>
        ถ้าเรื่องเกิดในมากกว่าหนึ่งที่ เพิ่มฉากได้ที่นี่ แล้วเลือกให้แต่ละช็อตว่าอยู่ฉากไหน (ไม่เลือก = ฉากหลักด้านบน)
        ตอนสร้างรูปของช็อต ระบบใช้ฉากของช็อตนั้น
      </Typography.Text>
      <Space orientation="vertical" size={12} style={{ width: "100%", marginTop: 8 }}>
        {scenes.map((s) => (
          <SceneRow
            key={s.id}
            videoId={videoId}
            scene={s}
            scenes={scenes}
            shots={shots}
            makesSound={makesSound}
            onSaved={(next) => onScenes(scenes.map((x) => (x.id === next.id ? next : x)))}
            onDeleted={(freed) => {
              onScenes(scenes.filter((x) => x.id !== s.id));
              onShots(freed);
            }}
          />
        ))}
        <Button disabled={adding || scenes.length >= MAX_SCENES} loading={adding} onClick={() => void add()}>
          {scenes.length >= MAX_SCENES ? `At most ${MAX_SCENES} scenes` : "เพิ่มฉาก · Add a scene"}
        </Button>
      </Space>
    </Card>
  );
}

function SceneRow({
  videoId,
  scene,
  scenes,
  shots,
  makesSound,
  onSaved,
  onDeleted,
}: {
  videoId: string;
  scene: VideoScene;
  scenes: VideoScene[];
  shots: Shot[];
  makesSound?: boolean;
  onSaved: (s: VideoScene) => void;
  onDeleted: (freedShots: Shot[]) => void;
}) {
  const { message } = App.useApp();
  const pair = usePromptPair("picture", scene.sceneTh, scene.scene);
  const sound = usePromptPair("sound", scene.soundTh, scene.sound);
  const [name, setName] = useState(scene.name);
  const [saving, setSaving] = useState(false);
  const dirty =
    pair.th.trim() !== scene.sceneTh ||
    pair.en.trim() !== scene.scene ||
    name.trim() !== scene.name ||
    (makesSound === true && (sound.th.trim() !== scene.soundTh || sound.en.trim() !== scene.sound));
  const inScene = shots.filter((s) => s.sceneId === scene.id);

  async function save() {
    setSaving(true);
    try {
      const english = await pair.ensureEnglish();
      const soundEn = makesSound ? await sound.ensureEnglish() : "";
      const next = await updateScene(videoId, scene.id, {
        name: name.trim(),
        scene: english.trim(),
        sceneTh: pair.th.trim(),
        imageId: scene.imageId,
        ...(makesSound ? { sound: soundEn.trim(), soundTh: sound.th.trim() } : {}),
      });
      onSaved(next);
      message.success("Scene saved.");
    } catch (err) {
      message.error(err instanceof Error ? err.message : "Failed to save the scene.");
    } finally {
      setSaving(false);
    }
  }

  async function remove() {
    try {
      await deleteScene(videoId, scene.id);
      // The server sends its shots back to the video's own scene.
      onDeleted(inScene.map((s) => ({ ...s, sceneId: "" })));
    } catch (err) {
      message.error(err instanceof Error ? err.message : "Failed to delete the scene.");
    }
  }

  return (
    <Card
      size="small"
      type="inner"
      title={
        <Space>
          {scene.imageId !== "" && (
            // eslint-disable-next-line @next/next/no-img-element
            <img src={imageSrc(scene.imageId)} alt="" width={27} height={48} style={{ objectFit: "cover", borderRadius: 4 }} />
          )}
          <span>{sceneLabel(scene, scenes)}</span>
          <Typography.Text type="secondary" style={{ fontSize: 12 }}>
            {inScene.length === 0 ? "ยังไม่มีช็อตในฉากนี้" : `ช็อต ${inScene.map((s) => s.position).join(", ")}`}
          </Typography.Text>
        </Space>
      }
      extra={
        <Popconfirm
          title="ลบฉากนี้?"
          description="ช็อตในฉากนี้จะกลับไปใช้ฉากหลัก"
          okText="ลบ"
          cancelText="ยกเลิก"
          onConfirm={() => void remove()}
        >
          <Button size="small" danger type="text">
            ลบ
          </Button>
        </Popconfirm>
      }
    >
      <Input
        value={name}
        maxLength={60}
        placeholder="ชื่อฉาก (ไม่บังคับ) เช่น สนามแบด"
        onChange={(e) => setName(e.target.value)}
        style={{ marginBottom: 8 }}
      />
      <PromptPairField
        pair={pair}
        kind="picture"
        title="ฉาก"
        hint="สถานที่เท่านั้น ไม่ใส่คน สัตว์ หรือมุมกล้อง"
        placeholder="เช่น สวนสาธารณะยามเช้า แดดอ่อน ม้านั่งสีเขียวใกล้น้ำพุ"
        minRows={2}
        maxRows={5}
      />
      {makesSound && <SoundField pair={sound} />}
      <Space style={{ marginTop: 8 }}>
        <Button
          disabled={!dirty || saving || pair.busy || sound.busy}
          loading={saving || pair.busy || sound.busy}
          onClick={() => void save()}
        >
          Save scene
        </Button>
        <Typography.Text type={dirty ? "warning" : "secondary"} style={{ fontSize: 12 }}>
          {dirty ? "มีการแก้ไขที่ยังไม่ได้บันทึก" : "บันทึกแล้ว"}
        </Typography.Text>
      </Space>
    </Card>
  );
}

/** A small "which place" list for one shot card; renders nothing when the video has no extra places. */
export function ShotScenePicker({
  videoId,
  shot,
  scenes,
  disabled,
  onChanged,
}: {
  videoId: string;
  shot: Shot;
  scenes: VideoScene[];
  disabled?: boolean;
  onChanged: (changed: Shot[]) => void;
}) {
  const { message } = App.useApp();
  if (scenes.length === 0) return null;
  async function change(sceneId: string) {
    try {
      onChanged(await assignShotScenes(videoId, [{ shotId: shot.id, sceneId }]));
    } catch (err) {
      message.error(err instanceof Error ? err.message : "Failed to set the scene.");
    }
  }
  return (
    <Space size={8} style={{ marginBottom: 4 }}>
      <Typography.Text type="secondary" style={{ fontSize: 12 }}>
        ฉากของช็อต {shot.position}
      </Typography.Text>
      <Select
        size="small"
        value={shot.sceneId}
        disabled={disabled}
        style={{ minWidth: 160 }}
        onChange={(v) => void change(v)}
        options={[
          { value: "", label: "ฉากหลัก" },
          ...scenes.map((s) => ({ value: s.id, label: sceneLabel(s, scenes) })),
        ]}
      />
    </Space>
  );
}
