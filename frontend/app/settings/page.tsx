"use client";

import { useEffect, useState } from "react";
import { Alert, App, Button, Divider, Form, Grid, Input, Radio, Select, Spin, Tabs, Typography } from "antd";
import { getClaudeAuth, getClipStoreInfo, getSettings, updateSettings } from "@/lib/api";
import type { ClaudeAuthStatus, ClipStoreInfo, Settings } from "@/lib/types";
import { pageLede, pageTitle } from "@/lib/ui";
import VoiceSamples from "./VoiceSamples";

/** A section's title and a line saying what it holds. */
function SectionHead({ title, children }: { title: string; children?: React.ReactNode }) {
  return (
    <div style={{ marginBottom: 20 }}>
      <Typography.Title level={4} style={{ marginTop: 0, marginBottom: 4 }}>
        {title}
      </Typography.Title>
      {children && (
        <Typography.Paragraph type="secondary" style={{ margin: 0 }}>
          {children}
        </Typography.Paragraph>
      )}
    </div>
  );
}

/** The Claude login of the computer that runs the api: signed in or not, and how to sign in. */
function ClaudeLoginStatus() {
  const [status, setStatus] = useState<ClaudeAuthStatus | null>(null);
  const [error, setError] = useState("");
  const [checking, setChecking] = useState(false);

  async function check() {
    setChecking(true);
    setError("");
    try {
      setStatus(await getClaudeAuth());
    } catch (err) {
      setStatus(null);
      setError(err instanceof Error ? err.message : "ตรวจไม่ได้");
    } finally {
      setChecking(false);
    }
  }

  useEffect(() => {
    void check();
  }, []);

  const detail = status
    ? [status.authMethod, status.email, status.subscriptionType].filter(Boolean).join(" · ")
    : "";
  return (
    <div style={{ marginBottom: 16 }}>
      {error ? (
        <Alert type="error" showIcon title={error} />
      ) : status?.loggedIn ? (
        <Alert type="success" showIcon title={`✓ ล็อกอินแล้ว${detail ? ` (${detail})` : ""}`} />
      ) : status ? (
        <Alert type="warning" showIcon title={`✗ ${status.problem || "ยังไม่ได้ล็อกอิน"}`} />
      ) : null}
      <Button style={{ marginTop: 8 }} loading={checking} onClick={() => void check()}>
        ตรวจอีกครั้ง
      </Button>
      <Typography.Paragraph type="secondary" style={{ margin: "8px 0 0" }}>
        วิธีล็อกอิน: เปิด PowerShell บนเครื่องที่รันแอป แล้วรัน <Typography.Text code>claude auth login</Typography.Text>{" "}
        เลือกบัญชี Claude Pro ในเบราว์เซอร์ ใช้โควตาเดียวกับที่คุณใช้ Claude ปกติ ไม่เสียเงินเพิ่ม ไม่นับในวงเงินต่อวัน
      </Typography.Paragraph>
    </div>
  );
}

export default function SettingsPage() {
  const { message } = App.useApp();
  const [form] = Form.useForm<Settings>();
  const claudeAuth = Form.useWatch("codeFilmClaudeAuth", form) === "login" ? "login" : "apikey";
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const [tab, setTab] = useState("keys");
  const [clipInfo, setClipInfo] = useState<ClipStoreInfo | null>(null);
  // Vertical tabs need width: on a narrow screen they go along the top instead.
  const screens = Grid.useBreakpoint();
  const wide = screens.md ?? true;

  useEffect(() => {
    getSettings()
      .then((s) => form.setFieldsValue(s))
      .catch((err) =>
        message.error(
          err instanceof Error ? err.message : "Failed to load settings.",
        ),
      )
      .finally(() => setLoading(false));
    getClipStoreInfo().then(setClipInfo).catch(() => {});
  }, [form, message]);

  async function onFinish(values: Settings) {
    setSaving(true);
    try {
      // The limit's "today" starts at this browser's midnight.
      const dailyCapTz = Intl.DateTimeFormat().resolvedOptions().timeZone ?? "";
      const saved = await updateSettings({ ...values, dailyCapTz });
      form.setFieldsValue(saved);
      getClipStoreInfo().then(setClipInfo).catch(() => {});
      message.success("Settings saved.");
    } catch (err) {
      message.error(err instanceof Error ? err.message : "Failed to save.");
    } finally {
      setSaving(false);
    }
  }

  const saveButton = (
    <Form.Item style={{ marginBottom: 0 }}>
      <Button type="primary" htmlType="submit" loading={saving}>
        Save changes
      </Button>
    </Form.Item>
  );

  // One form holds every field of the first three sections, so Save always saves
  // what was typed in any of them (the panes are all rendered, `forceRender`, so
  // a section that was never opened still keeps its loaded values). The voice
  // section is not part of the form: it has its own buttons.
  const items = [
    {
      key: "keys",
      label: "API Key",
      forceRender: true,
      children: (
        <div style={{ maxWidth: 520 }}>
          <SectionHead title="fal.ai">
            Makes the pictures, the Kling, Veo and Seedance clips, the voices and the AI writing. Keys are stored once and shared by every profile.
          </SectionHead>
          <Form.Item
            label="fal.ai API key"
            name="falApiKey"
            extra="Needed to generate video with Kling 3.0. Create one in your fal.ai dashboard under API keys. Without it, profiles can only generate text."
          >
            <Input.Password autoComplete="off" placeholder="fal-…" />
          </Form.Item>

          <Form.Item
            label="fal.ai billing key (optional)"
            name="falBillingKey"
            extra="Only used to show your remaining credit in the menu bar. Create a separate key with the BILLING preset in your fal.ai dashboard; the key above does not need billing access. Leave empty to hide the balance."
          >
            <Input.Password autoComplete="off" placeholder="fal-…" />
          </Form.Item>
          <Divider style={{ margin: "28px 0" }} />
          <SectionHead title="Google (Gemini)">
            Makes the Gemini Omni clips (people who speak, cuts inside one clip). Billed by Google on its own, prepaid, apart from fal.ai.
          </SectionHead>
          <Form.Item
            label="Google (Gemini) API key"
            name="geminiApiKey"
            extra="Create a key in Google AI Studio and enter it here; it is stored on this server. Leave empty if you do not use Omni."
          >
            <Input.Password autoComplete="off" placeholder="AIza…" />
          </Form.Item>
          <Form.Item
            label="Google balance (optional)"
            name="geminiBalanceUsd"
            rules={[
              {
                validator: (_, v: string | undefined) =>
                  !v?.trim() || Number(v) > 0
                    ? Promise.resolve()
                    : Promise.reject(new Error("Enter an amount above 0, or leave it empty.")),
              },
            ]}
            extra="Google has no way to read the prepaid balance, so type what AI Studio shows now. The menu bar then shows this minus what the app records spending on Gemini clips after you saved it (an estimate; update it when you top up or check)."
          >
            <Input prefix="$" inputMode="decimal" autoComplete="off" placeholder="e.g. 20" />
          </Form.Item>
          {saveButton}
        </div>
      ),
    },
    {
      key: "models",
      label: "AI models",
      forceRender: true,
      children: (
        <div style={{ maxWidth: 520 }}>
          <SectionHead title="Script and translation models">
            Both run through fal with the API key and are billed per token.
          </SectionHead>
          <Form.Item
            label="Script model (optional)"
            name="scriptModel"
            extra={'The AI model that drafts shot lists, as an OpenRouter-style id, e.g. "anthropic/claude-sonnet-5" or "google/gemini-2.5-flash". It runs through fal with the key above and is billed per token. Leave empty for the built-in default.'}
          >
            <Input autoComplete="off" placeholder="anthropic/claude-sonnet-5" />
          </Form.Item>

          <Form.Item
            label="Translation model (optional)"
            name="translateModel"
            extra={'The AI model that translates your Thai prompts into the English the picture and video models receive, and back into Thai so you can read them. It runs through fal with the key above and is billed per token (a fraction of a cent per prompt). A smaller, cheaper model is usually enough, e.g. "google/gemini-2.5-flash". Leave empty to use the script model above.'}
          >
            <Input autoComplete="off" placeholder="google/gemini-2.5-flash" />
          </Form.Item>
          {saveButton}
        </div>
      ),
    },
    {
      key: "spending",
      label: "Spending",
      forceRender: true,
      children: (
        <div style={{ maxWidth: 520 }}>
          <SectionHead title="Daily spending limit" />
          <Form.Item
            label="Daily spending limit (optional)"
            name="dailyCapUsd"
            rules={[
              {
                validator: (_, v: string | undefined) =>
                  !v?.trim() || Number(v) > 0
                    ? Promise.resolve()
                    : Promise.reject(new Error("Enter an amount above 0, or leave it empty.")),
              },
            ]}
            extra="Stops clips and pictures from being started once today's fal.ai and Gemini spend (real bills, plus the estimated price of anything still rendering or not billed yet) would pass this amount. The day starts at midnight in this browser's time zone. Leave empty for no limit."
          >
            <Input prefix="$" inputMode="decimal" autoComplete="off" placeholder="e.g. 10" />
          </Form.Item>
          {saveButton}
        </div>
      ),
    },
    {
      key: "storage",
      label: "Storage",
      forceRender: true,
      children: (
        <div style={{ maxWidth: 520 }}>
          <SectionHead title="Saved clips">
            The server keeps a copy of every finished clip (fal's own links die after about a week) and deletes it when its time is up. The prompt, cost and history stay.
          </SectionHead>
          <Form.Item
            label="Folder for clips"
            name="clipStoreDir"
            extra={
              clipInfo
                ? `In use now: . Leave empty for the default (). This is a folder on the computer that runs the server and the worker (a full path such as D:\Clips). Clips saved earlier stay where they are until they expire.`
                : "A full path on the computer that runs the server and the worker. Leave empty for the default."
            }
          >
            <Input autoComplete="off" placeholder={clipInfo?.defaultDir ?? "D:\Clips"} />
          </Form.Item>
          <Form.Item
            label="Days to keep a clip"
            name="clipRetentionDays"
            rules={[
              {
                validator: (_, v: string | undefined) =>
                  !v?.trim() || (Number.isInteger(Number(v)) && Number(v) >= 1 && Number(v) <= 365)
                    ? Promise.resolve()
                    : Promise.reject(new Error("Enter a whole number from 1 to 365, or leave it empty for 30.")),
              },
            ]}
            extra="Applies to clips made from now on; a clip can be renewed from its card. Empty = 30."
          >
            <Input inputMode="numeric" autoComplete="off" placeholder="30" />
          </Form.Item>
          {saveButton}
        </div>
      ),
    },
    {
      key: "codefilms",
      label: "Code films",
      forceRender: true,
      children: (
        <div style={{ maxWidth: 520 }}>
          <SectionHead title="Code films">
            ฟิล์มที่ทำเสร็จนอกแอปด้วย Lemo-Opuscar นำเข้าได้จากหน้า Profile → Code films
          </SectionHead>
          <Form.Item
            label="โฟลเดอร์รากของฟิล์ม · Film root folder"
            name="codeFilmRoot"
            extra="โฟลเดอร์บนเครื่องของคุณที่เก็บโฟลเดอร์ฟิล์มไว้ เช่น H:\Workspace\opuscar-project (เบราว์เซอร์ไม่บอก path เต็มตอนเลือกโฟลเดอร์ จึงจดไว้ที่นี่ ใช้แสดงที่หน้าฟิล์ม และปุ่ม Build ใหม่ใช้รัน build.sh ในโฟลเดอร์นั้น)"
          >
            <Input autoComplete="off" placeholder="H:\Workspace\opuscar-project" />
          </Form.Item>
          <Form.Item
            label="Shell ที่ใช้รัน build.sh · Shell"
            name="codeFilmShell"
            extra="เว้นว่าง = ใช้ sh ใน PATH ถ้าไม่มีจะหา Git Bash (Program Files/Git/bin/sh.exe) เอง ใส่ path เต็มเมื่ออยากใช้ตัวอื่น (bash ของ WSL ใช้ไม่ได้)"
          >
            <Input autoComplete="off" placeholder="อัตโนมัติ (Git Bash)" />
          </Form.Item>
          <Form.Item
            label="ประกาศเนื้อหาสังเคราะห์ตอนโพสต์ · Altered or synthetic content"
            name="youtubeSynthetic"
            extra="ค่าเริ่มต้นของช่องติ๊กในหน้าต่างโพสต์ฟิล์มขึ้น YouTube (ส่งเป็น containsSyntheticMedia) เปลี่ยนได้ทุกครั้งที่โพสต์"
          >
            <Select
              options={[
                { value: "", label: "ติ๊กไว้ (ประกาศ)" },
                { value: "off", label: "ไม่ติ๊ก" },
              ]}
            />
          </Form.Item>
          <SectionHead title="สั่งแก้ฟิล์มด้วย Claude">
            หน้าฟิล์มมีช่องสั่งแก้ ให้ Claude Code เปิดไฟล์ในโฟลเดอร์ฟิล์มแล้วแก้ จากนั้นแอป build ให้ เลือกด้านล่างว่าจะจ่ายด้วย API key หรือใช้ล็อกอิน Claude Pro ของเครื่องนี้
          </SectionHead>
          <Form.Item
            label="Claude ที่ใช้แก้ฟิล์ม"
            name="codeFilmClaudeAuth"
            getValueProps={(v) => ({ value: v === "login" ? "login" : "apikey" })}
          >
            <Radio.Group
              options={[
                { value: "apikey", label: "Anthropic API key (จ่ายตามใช้)" },
                { value: "login", label: "ล็อกอิน Claude ของเครื่องนี้ (Pro/Max)" },
              ]}
            />
          </Form.Item>
          {claudeAuth === "login" && <ClaudeLoginStatus />}
          <Form.Item
            hidden={claudeAuth === "login"}
            label="Anthropic API key"
            name="anthropicApiKey"
            extra="ใส่ที่นี่ที่เดียว ไม่ต้องบอกใครในแชต Claude จะถูกเรียกด้วย key นี้เท่านั้น (ไม่ใช้บัญชีที่ล็อกอินไว้ในเครื่อง) เว้นว่าง = ปิดการสั่งแก้"
          >
            <Input.Password autoComplete="off" placeholder="sk-ant-…" />
          </Form.Item>
          <Form.Item
            label="โปรแกรม claude · Path of claude"
            name="codeFilmClaude"
            extra="เว้นว่าง = ใช้ claude ที่อยู่ใน PATH ใส่ path เต็มของ claude.exe เมื่อหาไม่เจอ"
          >
            <Input autoComplete="off" placeholder="claude ใน PATH" />
          </Form.Item>
          <Form.Item
            label="โมเดล · Model"
            name="codeFilmEditModel"
            extra="ชื่อสั้นอย่าง sonnet หรือ opus หรือชื่อโมเดลเต็ม เว้นว่าง = sonnet"
          >
            <Input autoComplete="off" placeholder="sonnet" />
          </Form.Item>
          <Form.Item
            label="เพดานต่อหนึ่งคำสั่ง (USD) · Budget per request"
            name="codeFilmEditBudgetUsd"
            extra={
              claudeAuth === "login"
                ? "จำกัดว่าคำสั่งหนึ่งใช้โควตาได้มากแค่ไหน ค่านี้เป็นมูลค่าประมาณเป็นดอลลาร์ที่ Claude Code คำนวณ ไม่ใช่เงินที่จ่ายจริง ตั้งได้ 0.1–20 เว้นว่าง = 2 และไม่นับในเพดานรายวัน"
                : "Claude หยุดเองเมื่อใช้ถึงเท่านี้ และไฟล์จะถูกคืนเป็นเดิม ตั้งได้ 0.1–20 เว้นว่าง = 2 ยอดนี้นับรวมในเพดานรายวันของ Settings → Spending ด้วย"
            }
          >
            <Input autoComplete="off" inputMode="decimal" placeholder="2" />
          </Form.Item>
          {saveButton}
        </div>
      ),
    },
    {
      key: "voice",
      label: "Voice",
      forceRender: false,
      children: <VoiceSamples />,
    },
  ];

  return (
    <>
      <Typography.Title level={1} style={pageTitle}>
        Settings
      </Typography.Title>
      <Typography.Paragraph type="secondary" style={pageLede}>
        Credentials, models, the spending limit, and the Thai voice samples.
      </Typography.Paragraph>

      <div style={{ marginTop: 36 }}>
        <Spin spinning={loading}>
          <Form form={form} layout="vertical" onFinish={onFinish}>
            <Tabs
              tabPlacement={wide ? "start" : "top"}
              activeKey={tab}
              onChange={setTab}
              items={items}
              style={{ minHeight: 360 }}
            />
          </Form>
        </Spin>
      </div>
    </>
  );
}
