"use client";

import { useCallback, useEffect, useState } from "react";
import { Alert, App, Button, Card, Empty, Form, Input, Modal, Popconfirm, Select, Tag, Typography, Upload } from "antd";
import {
  addCastImage,
  attachCastImage,
  type CastInput,
  ApiError,
  createCastMember,
  createVideoCastMember,
  deleteCastMember,
  deleteVideoCastMember,
  imageSrc,
  importVideoCast,
  listCast,
  listVideoCast,
  MAX_REFERENCE_BYTES,
  removeCastImage,
  saveVideoCastToLibrary,
  updateCastMember,
  updateVideoCastMember,
} from "@/lib/api";
import { ZoomableImage } from "@/components/ZoomableImage";
import KeyframePicker from "./KeyframePicker";
import { CAST_ROLES, makesVideo, type CastList, type CastMember, type ProviderKey } from "@/lib/types";

/** Checks a picked file before uploading it; null = fine. The backend checks
 *  the same things, plus the pixel size. */
function pictureFileError(file: File): string | null {
  if (file.type !== "image/jpeg" && file.type !== "image/png") {
    return "Use a JPG or PNG image.";
  }
  if (file.size > MAX_REFERENCE_BYTES) {
    return `The picture is too large; a cast picture can be at most ${MAX_REFERENCE_BYTES / 1024 / 1024} MB.`;
  }
  return null;
}

/** The first validation message of an API error, else its own message. */
function errorText(err: unknown, fallback: string): string {
  if (err instanceof ApiError && err.fieldErrors) {
    const first = Object.values(err.fieldErrors)[0];
    if (first) return first;
  }
  return err instanceof Error ? err.message : fallback;
}

const sameMember = (a: CastMember, b: CastMember) =>
  a.role === b.role && a.name.trim().toLowerCase() === b.name.trim().toLowerCase();

const roleLabel = (role: string) => CAST_ROLES.find((r) => r.value === role)?.label ?? role;

/**
 * A cast: the characters, objects and places its pictures keep the same. With `videoId` it is the
 * cast of THAT video (who appears in this film; the library of the profile can be imported); without
 * it, the profile's LIBRARY (recurring subjects offered for import into a film, plus its look). Each has a role, a name (the prompt calls it by that name, so
 * the image model knows which picture is who), an optional note and 1-4 pictures
 * of itself. When a picture is made, the owner ticks who appears in it.
 */
export default function CastSection({
  profileId,
  provider,
  videoId,
  onLoaded,
}: {
  profileId: string;
  provider: ProviderKey;
  /** Set = the cast of this video. */
  videoId?: string;
  /** Called with the members each time the list is (re)loaded. */
  onLoaded?: (members: CastMember[]) => void;
}) {
  const { message } = App.useApp();
  const [list, setList] = useState<CastList | null>(null);
  const [loading, setLoading] = useState(true);
  // The member being edited; "new" = the form adds one; null = closed.
  const [editing, setEditing] = useState<CastMember | "new" | null>(null);
  const [saving, setSaving] = useState(false);
  const [uploadingFor, setUploadingFor] = useState<string | null>(null);
  // The member a picture is being redrawn for from a real photo, and the candidate picked so far.
  const [redrawFor, setRedrawFor] = useState<CastMember | null>(null);
  const [redrawPick, setRedrawPick] = useState("");
  const [redrawSaving, setRedrawSaving] = useState(false);
  const [form] = Form.useForm<CastInput>();
  // The profile's library, offered for import into a video's cast.
  const [library, setLibrary] = useState<CastMember[]>([]);
  const [importing, setImporting] = useState(false);
  const [savingLib, setSavingLib] = useState<string | null>(null);

  const load = useCallback(() => {
    (videoId ? listVideoCast(videoId) : listCast(profileId))
      .then((r) => {
        setList(r);
        onLoaded?.(r.cast);
      })
      .catch((err) => message.error(errorText(err, "Failed to load the cast.")))
      .finally(() => setLoading(false));
    if (videoId) {
      listCast(profileId)
        .then((r) => setLibrary(r.cast.filter((m) => m.role !== "style")))
        .catch(() => {
          /* non-fatal: the import list stays empty */
        });
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [profileId, videoId, message]);

  useEffect(() => {
    load();
  }, [load]);

  const members = list?.cast ?? [];
  const maxMembers = list?.maxMembers ?? 8;
  const maxPictures = list?.maxMemberPictures ?? 4;

  function openForm(target: CastMember | "new") {
    form.resetFields();
    form.setFieldsValue(
      target === "new"
        ? { role: members.some((m) => m.role === "hero") ? "costar" : "hero", name: "", note: "", callName: "" }
        : { role: target.role, name: target.name, note: target.note, callName: target.callName ?? "" },
    );
    setEditing(target);
  }

  async function submit(values: CastInput) {
    if (!editing) return;
    setSaving(true);
    try {
      if (editing === "new") {
        if (videoId) await createVideoCastMember(videoId, values);
        else await createCastMember(profileId, values);
      } else {
        if (videoId) await updateVideoCastMember(videoId, editing.id, values);
        else await updateCastMember(profileId, editing.id, values);
      }
      setEditing(null);
      load();
    } catch (err) {
      message.error(errorText(err, "Could not save."));
    } finally {
      setSaving(false);
    }
  }

  async function remove(m: CastMember) {
    try {
      if (videoId) await deleteVideoCastMember(videoId, m.id);
      else await deleteCastMember(profileId, m.id);
      load();
    } catch (err) {
      message.error(errorText(err, "Failed to remove."));
    }
  }

  async function upload(m: CastMember, file: File) {
    const problem = pictureFileError(file);
    if (problem) {
      message.error(problem);
      return;
    }
    setUploadingFor(m.id);
    try {
      await addCastImage(profileId, m.id, file);
      load();
    } catch (err) {
      message.error(errorText(err, "Upload failed."));
    } finally {
      setUploadingFor(null);
    }
  }

  // Puts the picked candidate on the member. It is attached BEFORE the dialog closes: closing throws the
  // request away together with every candidate nothing uses.
  async function attachRedrawn() {
    if (!redrawFor || !redrawPick) return;
    setRedrawSaving(true);
    try {
      await attachCastImage(profileId, redrawFor.id, redrawPick);
      setRedrawFor(null);
      load();
    } catch (err) {
      message.error(errorText(err, "Could not add the picture."));
    } finally {
      setRedrawSaving(false);
    }
  }

  async function removePicture(m: CastMember, imageId: string) {
    try {
      await removeCastImage(profileId, m.id, imageId);
      load();
    } catch (err) {
      message.error(errorText(err, "Failed to remove."));
    }
  }

  return (
    <div>
      <Typography.Paragraph type="secondary" style={{ maxWidth: 680 }}>
        {videoId
          ? "นักแสดงของเรื่องนี้เท่านั้น: ใครอยู่ในเรื่องนี้ (ตัวเอก ตัวประกอบ ของประกอบ) เรื่องอื่นของช่องเดียวกันมีทีมนักแสดงของตัวเอง ดึงจาก “คลัง” ของช่องมาใช้ซ้ำได้ (เป็นสำเนา ไม่กระทบคลัง) "
          : "คลังตัวละครของช่องนี้: ตัวละครที่อยากใช้ซ้ำหลายเรื่อง (มาสคอต ตัวเอกประจำช่อง) เก็บไว้ที่นี่ แล้วดึงเข้าแต่ละเรื่องตอนร่างหรือในหน้าเรื่อง ระบบไม่ได้ใส่ให้เองทุกเรื่อง ตัวละครของแต่ละเรื่องอยู่ในเรื่องนั้น "}
        ใส่รูปของแต่ละอย่าง 1–{maxPictures} รูป (หลายมุมได้) แล้วตอนสร้างภาพของช็อต ติ๊กเลือกว่าใครอยู่ในภาพ
        ระบบจะบอกโมเดลว่ารูปไหนคือใคร เพื่อให้หน้าตาเหมือนเดิม รูปสินค้าไม่ต้องใส่ที่นี่
        เพราะสินค้าเปลี่ยนทุกคลิป (ใช้ได้ถึง {maxMembers} รายการ, JPG หรือ PNG, ขั้นต่ำ 300×300 px,
        ไม่เกิน {MAX_REFERENCE_BYTES / 1024 / 1024} MB ต่อรูป)
      </Typography.Paragraph>

      {!makesVideo(provider) && (
        <Alert
          type="info"
          showIcon
          style={{ marginBottom: 16, maxWidth: 680 }}
          title="This profile uses the text generator, so the cast is not used yet. Switch its generator to fal.ai video to make pictures and clips."
        />
      )}

      {!loading && members.length === 0 ? (
        <Empty description="No cast yet" style={{ margin: "24px 0" }} />
      ) : (
        <div style={{ display: "flex", flexDirection: "column", gap: 16, margin: "16px 0", maxWidth: 680 }}>
          {members.map((m) => {
            const full = m.imageIds.length >= maxPictures;
            return (
              <Card
                key={m.id}
                size="small"
                title={
                  <span>
                    <Tag color={m.role === "hero" ? "gold" : undefined}>{roleLabel(m.role)}</Tag>
                    {m.name}
                    {m.callName && (
                      <Tag style={{ marginLeft: 8 }} variant="outlined">
                        {m.callName}
                      </Tag>
                    )}
                    {m.note && (
                      <Typography.Text type="secondary" style={{ marginLeft: 8, fontWeight: 400 }}>
                        {m.note}
                      </Typography.Text>
                    )}
                  </span>
                }
                extra={
                  <>
                    {videoId && m.role !== "style" && (
                      <Button
                        type="link"
                        size="small"
                        loading={savingLib === m.id}
                        disabled={library.some((l) => sameMember(l, m))}
                        onClick={async () => {
                          setSavingLib(m.id);
                          try {
                            await saveVideoCastToLibrary(videoId, m.id);
                            message.success(`เก็บ ${m.name} เข้าคลังของช่องแล้ว`);
                            load();
                          } catch (err) {
                            message.error(errorText(err, "Could not save to the library."));
                          } finally {
                            setSavingLib(null);
                          }
                        }}
                      >
                        {library.some((l) => sameMember(l, m)) ? "อยู่ในคลังแล้ว" : "เก็บเข้าคลัง"}
                      </Button>
                    )}
                    <Button type="link" size="small" onClick={() => openForm(m)}>
                      Edit
                    </Button>
                    <Popconfirm
                      title={`Remove ${m.name} and its pictures?`}
                      okText="Remove"
                      okButtonProps={{ danger: true }}
                      onConfirm={() => remove(m)}
                    >
                      <Button type="link" size="small" danger>
                        Remove
                      </Button>
                    </Popconfirm>
                  </>
                }
              >
                <div style={{ display: "flex", flexWrap: "wrap", gap: 12, alignItems: "flex-start" }}>
                  {m.imageIds.map((id, i) => (
                    <div key={id} style={{ width: 96 }}>
                      <ZoomableImage
                        src={imageSrc(id)}
                        alt={`${m.name}, picture ${i + 1}`}
                        width={96}
                        height={128}
                        style={{ borderRadius: 8 }}
                      />
                      <Popconfirm
                        title="Remove this picture?"
                        okText="Remove"
                        okButtonProps={{ danger: true }}
                        onConfirm={() => removePicture(m, id)}
                      >
                        <Button type="text" size="small" danger style={{ marginTop: 2 }}>
                          Remove
                        </Button>
                      </Popconfirm>
                    </div>
                  ))}
                  <Upload
                    accept="image/png,image/jpeg"
                    showUploadList={false}
                    disabled={full || uploadingFor !== null}
                    beforeUpload={(file) => {
                      void upload(m, file);
                      return false; // we upload ourselves, not antd
                    }}
                  >
                    <Button disabled={full} loading={uploadingFor === m.id}>
                      {full ? `All ${maxPictures} used` : m.imageIds.length === 0 ? "Add a picture…" : "Add another…"}
                    </Button>
                  </Upload>
                  {makesVideo(provider) && (
                    <Button
                      disabled={full}
                      onClick={() => {
                        setRedrawPick("");
                        setRedrawFor(m);
                      }}
                    >
                      สร้างจากรูปจริง…
                    </Button>
                  )}
                </div>
                {m.imageIds.length === 0 && (
                  <Typography.Text type="secondary" style={{ display: "block", marginTop: 8, fontSize: 13 }}>
                    ยังไม่มีรูป ต้องมีอย่างน้อย 1 รูปจึงจะเลือกใช้ตอนสร้างภาพได้
                  </Typography.Text>
                )}
              </Card>
            );
          })}
        </div>
      )}

      <Button type="primary" disabled={members.length >= maxMembers} onClick={() => openForm("new")}>
        {members.length >= maxMembers ? `All ${maxMembers} places used` : "Add to the cast…"}
      </Button>
      {videoId && (
        <Select
          style={{ marginLeft: 12, minWidth: 220 }}
          placeholder="ดึงจากคลังของช่อง…"
          value={null}
          loading={importing}
          disabled={members.length >= maxMembers || library.length === 0}
          notFoundContent="คลังว่าง"
          options={library.map((m) => {
            const inFilm = members.some((x) => sameMember(x, m));
            return { value: m.id, disabled: inFilm, label: `${m.name} (${roleLabel(m.role).split(" · ")[0]})${inFilm ? " · อยู่ในเรื่องแล้ว" : ""}` };
          })}
          onChange={async (castId: string) => {
            setImporting(true);
            try {
              setList(await importVideoCast(videoId, castId));
            } catch (err) {
              message.error(errorText(err, "Could not import."));
            } finally {
              setImporting(false);
            }
          }}
        />
      )}
      <Typography.Text type="secondary" style={{ marginLeft: 12 }}>
        {members.length} of {maxMembers}
      </Typography.Text>

      <Modal
        open={redrawFor !== null}
        title={redrawFor ? `สร้างรูปของ “${redrawFor.name}” จากรูปจริง` : ""}
        okText="ใช้รูปนี้"
        okButtonProps={{ disabled: !redrawPick }}
        confirmLoading={redrawSaving}
        onCancel={() => setRedrawFor(null)}
        onOk={() => void attachRedrawn()}
        destroyOnHidden
        width={620}
      >
        {redrawFor && <KeyframePicker profileId={profileId} restyleOnly value={redrawPick} onChange={setRedrawPick} />}
      </Modal>

      <Modal
        open={editing !== null}
        title={editing === "new" ? "Add to the cast" : "Edit"}
        okText="Save"
        confirmLoading={saving}
        onCancel={() => setEditing(null)}
        onOk={() => form.submit()}
        destroyOnHidden
        forceRender
      >
        <Form form={form} layout="vertical" onFinish={submit} requiredMark={false}>
          <Form.Item label="บทบาท · Role" name="role" rules={[{ required: true }]}>
            <Select
              options={CAST_ROLES.filter((r) => !videoId || r.value !== "style").map((r) => ({
                value: r.value,
                label: r.label,
              }))}
            />
          </Form.Item>
          <Form.Item
            label="ชื่อ · Name"
            name="name"
            extra="ชื่อที่ใช้เรียกในคำสั่งถึงโมเดล เช่น “พี่แบด”, “น้องมะลิ (แมว)”, “กระติกน้ำสีม่วง”"
            rules={[{ required: true, whitespace: true, message: "Give it a name." }]}
          >
            <Input maxLength={60} autoComplete="off" />
          </Form.Item>
          <Form.Item
            label="โน้ต · Note (optional)"
            name="note"
            extra="สภาพหรือรายละเอียดที่รูปแสดง เขียนเป็นภาษาอังกฤษ เช่น “red jersey”, “cap open” เพราะโน้ตถูกส่งให้โมเดลภาพตามที่พิมพ์ (ชื่อเป็นภาษาไทยได้)"
          >
            <Input maxLength={150} autoComplete="off" placeholder="e.g. cap open" />
          </Form.Item>
          <Form.Item
            label="คำเรียกในพรอมต์ · Call name (optional)"
            name="callName"
            extra="คำภาษาอังกฤษที่ AI ใช้เรียกตัวนี้ในพรอมต์ภาพและคลิป ตั้งให้ไม่ซ้ำกันเมื่อมีตัวละครที่คล้ายกัน เช่น “the older sister” กับ “the younger sister” ถ้าเว้นว่าง ระบบเรียกตามบทบาท (the lead character, another character) ซึ่งแยกสองคนที่เหมือนกันไม่ได้"
            rules={[{ pattern: /^[^\u0E00-\u0E7F"\\]*$/, message: "English only, no quotation marks." }]}
          >
            <Input maxLength={60} autoComplete="off" placeholder="e.g. the older sister" />
          </Form.Item>
        </Form>
      </Modal>
    </div>
  );
}
