"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import { Alert, App, Button, Card, Checkbox, Collapse, Empty, Input, List, Popconfirm, Space, Tag, Typography } from "antd";
import Link from "next/link";
import { createCodeFilmEdit, getCodeFilmEdit, listCodeFilmEdits, revertCodeFilmEdit } from "@/lib/api";
import { formatFull } from "@/lib/format";
import type { CodeFilm, CodeFilmEdit } from "@/lib/types";
import { logStyle } from "./CodeFilmBuild";

const MAX_REQUEST = 4000;

const STATUS: Record<CodeFilmEdit["status"], { color: string; label: string }> = {
  queued: { color: "default", label: "รอคิว" },
  editing: { color: "processing", label: "Claude กำลังแก้" },
  building: { color: "processing", label: "กำลัง build" },
  done: { color: "green", label: "เสร็จ" },
  failed: { color: "error", label: "ไม่สำเร็จ" },
};

function isActive(e: CodeFilmEdit) {
  return e.status === "queued" || e.status === "editing" || e.status === "building";
}

function money(v: number | null) {
  return v === null ? "–" : `$${v.toFixed(4)}`;
}

/**
 * "✨ สั่งแก้ฟิล์มด้วย Claude": the owner writes what to change, Claude Code (run by the worker, file tools
 * only) changes the film's folder, the app builds it, and the result is a new version. Every request is kept
 * in a history with Claude's reply, its cost, the files it changed and a log; any of them can be reverted.
 */
export default function EditsPanel({
  film,
  onChanged,
  onSelectVersion,
}: {
  film: CodeFilm;
  onChanged: () => void;
  onSelectVersion?: (versionId: string) => void;
}) {
  const { message, modal } = App.useApp();
  const [edits, setEdits] = useState<CodeFilmEdit[]>([]);
  const [loaded, setLoaded] = useState(false);
  const [text, setText] = useState("");
  const [cont, setCont] = useState<boolean | null>(null); // null = the default
  const [sending, setSending] = useState(false);
  const [logs, setLogs] = useState<Record<string, string>>({});
  const [open, setOpen] = useState<string[]>([]);
  const seen = useRef<Record<string, string>>({});
  const openRef = useRef<string[]>([]);
  useEffect(() => {
    openRef.current = open;
  }, [open]);

  const active = edits.some(isActive);
  const busy = active || film.status === "editing" || film.status === "building";
  const newest = edits[0];
  // The conversation continues by default after an edit that ran and has not been reverted since.
  const canContinue = !!newest && newest.kind === "edit" && newest.sessionId !== "";
  const continueTicked = canContinue && (cont ?? true);

  const refresh = useCallback(async () => {
    try {
      const list = await listCodeFilmEdits(film.id);
      let changed = false;
      for (const e of list) {
        if (seen.current[e.id] !== undefined && seen.current[e.id] !== e.status) changed = true;
        seen.current[e.id] = e.status;
      }
      setEdits(list);
      setLoaded(true);
      // The logs of the rows being read (live while they run).
      const ids = openRef.current;
      if (ids.length > 0) {
        const got = await Promise.all(ids.map((id) => getCodeFilmEdit(film.id, id).catch(() => null)));
        setLogs((cur) => {
          const next = { ...cur };
          for (const g of got) if (g) next[g.id] = g.log ?? "";
          return next;
        });
      }
      if (changed) onChanged();
    } catch {
      /* the next poll tries again */
    }
  }, [film.id, onChanged]);

  useEffect(() => {
    let alive = true;
    listCodeFilmEdits(film.id)
      .then((list) => {
        if (!alive) return;
        for (const e of list) seen.current[e.id] = e.status;
        setEdits(list);
        setLoaded(true);
      })
      .catch(() => {});
    return () => {
      alive = false;
    };
  }, [film.id]);

  // Poll while a request is being worked on.
  useEffect(() => {
    if (!active) return;
    const t = setInterval(() => void refresh(), 2000);
    return () => clearInterval(t);
  }, [active, refresh]);

  async function send() {
    const request = text.trim();
    if (!request) return;
    setSending(true);
    try {
      await createCodeFilmEdit(film.id, request, continueTicked ? newest?.id : undefined);
      setText("");
      setCont(null);
      message.success("ส่งให้ Claude แล้ว");
      await refresh();
      onChanged();
    } catch (err) {
      message.error(err instanceof Error ? err.message : "ส่งคำสั่งไม่ได้");
    } finally {
      setSending(false);
    }
  }

  function confirmSend() {
    const budget = film.editBudgetUsd;
    const login = film.editAuth === "login";
    modal.confirm({
      title: "ส่งคำสั่งให้ Claude แก้ฟิล์ม?",
      content: (
        <div>
          Claude จะแก้ไฟล์ในโฟลเดอร์ {film.sourceDir} แล้วแอป build ให้ (build ไม่เสียเงิน){" "}
          {login
            ? `งานนี้ใช้โควตาของแพ็กเกจ Claude ที่ล็อกอินในเครื่องนี้ ไม่เสียเงินเพิ่ม (จำกัดมูลค่าประมาณ $${budget.toFixed(2)} ต่อคำสั่ง)`
            : `งานนี้เสียเงินจริงจาก Anthropic API key ของคุณ สูงสุด $${budget.toFixed(2)} ต่อคำสั่ง`}{" "}
          ถ้าแก้ไม่สำเร็จไฟล์จะถูกคืนเป็นเดิม และย้อนกลับทีหลังได้
        </div>
      ),
      okText: "ส่ง",
      cancelText: "ยกเลิก",
      onOk: send,
    });
  }

  async function revert(e: CodeFilmEdit) {
    try {
      await revertCodeFilmEdit(film.id, e.id);
      message.success("กำลังย้อนกลับ");
      await refresh();
      onChanged();
    } catch (err) {
      message.error(err instanceof Error ? err.message : "ย้อนกลับไม่ได้");
    }
  }

  return (
    <Card size="small" style={{ marginTop: 16 }} title="✨ สั่งแก้ฟิล์มด้วย Claude">
      {!film.editReady && (
        <Alert
          type="warning"
          showIcon
          style={{ marginBottom: 12 }}
          title={film.editProblem || "ยังสั่งแก้ไม่ได้"}
          description={
            <Link href="/settings">ไปที่ Settings → Code films</Link>
          }
        />
      )}
      <Input.TextArea
        value={text}
        onChange={(e) => setText(e.target.value)}
        maxLength={MAX_REQUEST}
        showCount
        autoSize={{ minRows: 3, maxRows: 10 }}
        disabled={!film.editReady || busy}
        placeholder={"บอกว่าอยากให้แก้อะไร เช่น\n• ทำ hook ให้สั้นลง\n• เปลี่ยนสีเส้นนำสายตาเป็นสีส้ม\n• เปลี่ยนประโยคที่ 3 ของบทพากย์ให้กระชับขึ้น"}
      />
      <Space wrap align="center" style={{ marginTop: 12 }}>
        <Button type="primary" disabled={!film.editReady || busy || !text.trim()} loading={sending} onClick={confirmSend}>
          {film.editAuth === "login" ? "ส่งให้ Claude แก้ (ใช้โควตา Claude Pro)" : `ส่งให้ Claude แก้ (สูงสุด $${film.editBudgetUsd.toFixed(2)})`}
        </Button>
        {canContinue && (
          <Checkbox checked={continueTicked} disabled={busy} onChange={(e) => setCont(e.target.checked)}>
            คุยต่อจากคำสั่ง #{newest.number}
          </Checkbox>
        )}
        {busy && <Typography.Text type="secondary">กำลังทำงานอยู่ รอให้เสร็จก่อนค่อยสั่งใหม่</Typography.Text>}
      </Space>

      <div style={{ marginTop: 16 }}>
        {loaded && edits.length === 0 ? (
          <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} description="ยังไม่เคยสั่งแก้" />
        ) : (
          <List
            size="small"
            dataSource={edits}
            renderItem={(e) => (
              <List.Item style={{ display: "block" }}>
                <Space size={6} wrap>
                  <Typography.Text strong>#{e.number}</Typography.Text>
                  <Tag style={{ marginInlineEnd: 0 }}>{e.kind === "revert" ? `ย้อนกลับ #${e.revertsNumber}` : "แก้"}</Tag>
                  <Tag color={STATUS[e.status].color} style={{ marginInlineEnd: 0 }}>
                    {STATUS[e.status].label}
                  </Tag>
                  <Typography.Text type="secondary" style={{ fontSize: 12 }}>
                    {formatFull(e.createdAt)}
                    {e.parentNumber > 0 ? ` · ต่อจาก #${e.parentNumber}` : ""}
                  </Typography.Text>
                  {e.versionNumber > 0 && (
                    <Button
                      size="small"
                      type="link"
                      style={{ padding: 0 }}
                      onClick={() => onSelectVersion?.(e.versionId)}
                      disabled={!onSelectVersion}
                    >
                      → v{e.versionNumber}
                    </Button>
                  )}
                  {e.hasSnapshot && e.kind === "edit" && (e.status === "done" || e.status === "failed") && (
                    <Popconfirm
                      title={`ย้อนกลับเป็นก่อนคำสั่ง #${e.number}?`}
                      description={
                        <div style={{ maxWidth: 320 }}>
                          ไฟล์ในโฟลเดอร์จะกลับเป็นเหมือนก่อนคำสั่ง #{e.number} (คำสั่งหลังจากนั้นถูกยกเลิกไปด้วย) แล้ว build ใหม่
                          ไม่เสียเงิน ได้เป็นเวอร์ชันใหม่ (เวอร์ชันเดิมยังอยู่)
                        </div>
                      }
                      okText="ย้อนกลับ"
                      cancelText="ยกเลิก"
                      disabled={busy}
                      onConfirm={() => revert(e)}
                    >
                      <Button size="small" disabled={busy}>
                        ↩ Revert
                      </Button>
                    </Popconfirm>
                  )}
                </Space>
                {e.request && (
                  <Typography.Paragraph style={{ margin: "6px 0 0", whiteSpace: "pre-wrap" }}>{e.request}</Typography.Paragraph>
                )}
                {e.reply && (
                  <Typography.Paragraph
                    style={{ margin: "6px 0 0", whiteSpace: "pre-wrap", padding: "6px 10px", borderRadius: 8, background: "rgba(127,127,127,0.10)" }}
                  >
                    {e.reply}
                  </Typography.Paragraph>
                )}
                {e.error && <Alert type="error" showIcon style={{ marginTop: 6 }} title={e.error} />}
                <div style={{ marginTop: 4, fontSize: 12 }}>
                  <Typography.Text type="secondary">
                    {e.kind !== "edit"
                      ? ""
                      : e.auth === "login"
                        ? `มูลค่าประมาณ ${money(e.costUsd)} (โควตา Claude) · ${e.turns} รอบ · ${e.model}`
                        : `ค่าใช้จ่าย ${money(e.costUsd)} / $${e.budgetUsd.toFixed(2)} · ${e.turns} รอบ · ${e.model}`}
                    {e.voice ? " · อัดเสียงพากย์ใหม่" : ""}
                  </Typography.Text>
                  {e.changedFiles && (
                    <Typography.Text type="secondary" style={{ display: "block", whiteSpace: "pre-wrap" }}>
                      ไฟล์ที่เปลี่ยน: {e.changedFiles.split("\n").join(", ")}
                    </Typography.Text>
                  )}
                </div>
                <Collapse
                  size="small"
                  ghost
                  activeKey={open.filter((id) => id === e.id)}
                  onChange={(keys) => {
                    const on = (Array.isArray(keys) ? keys : [keys]).length > 0;
                    setOpen((cur) => (on ? [...cur, e.id] : cur.filter((id) => id !== e.id)));
                    if (on) {
                      getCodeFilmEdit(film.id, e.id)
                        .then((g) => setLogs((cur) => ({ ...cur, [e.id]: g.log ?? "" })))
                        .catch(() => {});
                    }
                  }}
                  items={[
                    {
                      key: e.id,
                      label: "ดู log",
                      children: <pre style={logStyle}>{logs[e.id] || "(ยังไม่มี log)"}</pre>,
                    },
                  ]}
                />
              </List.Item>
            )}
          />
        )}
      </div>
    </Card>
  );
}
