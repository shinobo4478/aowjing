"use client";

import { useCallback, useEffect, useState } from "react";
import Link from "next/link";
import { Button, Popover, Space, Tooltip, Typography } from "antd";
import { getFalCredits, getGeminiCredits } from "@/lib/api";
import { formatUsd } from "@/lib/format";
import type { FalCredits, GeminiCredits } from "@/lib/types";

/** Fired after something that spends fal credits finishes (pictures made, a
 *  clip done), so the balance in the menu bar catches up. */
export const CREDITS_REFRESH_EVENT = "credits:refresh";

export function refreshCredits() {
  if (typeof window !== "undefined") {
    window.dispatchEvent(new Event(CREDITS_REFRESH_EVENT));
  }
}

const POLL_MS = 2 * 60 * 1000;

/** fal's billing page, where credits are added (fal's docs and FAQ send people
 *  there to top up). Nothing deeper is known to exist: no top-up dialog has a
 *  documented link, and a signed-out visitor is asked to sign in by fal itself. */
const FAL_BILLING_URL = "https://fal.ai/dashboard/billing";
const FAL_HOME_URL = "https://fal.ai/dashboard";

/**
 * The fal.ai credit balance, for the menu bar. It needs its own optional key on
 * the BILLING preset (Settings); until that is saved it shows a quiet link to
 * set it up, and if fal refuses the key it says so in a tooltip instead of
 * breaking the page. Clicking the balance opens a small popover that links to
 * fal's billing page (to add credits) and to fal's dashboard.
 */
/** One quiet cell of the credit box: "name value", optionally a link (to Settings) with a tooltip. */
function Chip({ name, value, href, tip, warn, divider }: { name: string; value: string; href?: string; tip?: string; warn?: boolean; divider?: boolean }) {
  const body = (
    <span
      style={{
        fontSize: 13,
        whiteSpace: "nowrap",
        padding: divider ? "2px 8px 2px 10px" : "2px 8px",
        borderLeft: divider ? "1px solid var(--acmp-rule)" : undefined,
        color: warn ? "var(--ant-color-warning, #faad14)" : "inherit",
      }}
    >
      <span style={{ color: "var(--acmp-dim)", marginRight: 5 }}>{name}</span>
      {value}
    </span>
  );
  const linked = href ? (
    <Link href={href} style={{ color: "inherit" }}>
      {body}
    </Link>
  ) : (
    body
  );
  return tip ? <Tooltip title={tip}>{linked}</Tooltip> : linked;
}

function FalPart() {
  const [credits, setCredits] = useState<FalCredits | null>(null);
  const [open, setOpen] = useState(false);

  const load = useCallback((refresh: boolean) => {
    getFalCredits(refresh)
      .then(setCredits)
      .catch(() => {
        /* the badge is a convenience; stay as it was */
      });
  }, []);

  useEffect(() => {
    load(false);
    const iv = setInterval(() => load(false), POLL_MS);
    const onRefresh = () => load(true);
    window.addEventListener(CREDITS_REFRESH_EVENT, onRefresh);
    return () => {
      clearInterval(iv);
      window.removeEventListener(CREDITS_REFRESH_EVENT, onRefresh);
    };
  }, [load]);

  if (!credits) return <Chip name="fal" value="…" />;

  if (!credits.configured) {
    return <Chip name="fal" value="-" href="/settings" tip="ยังไม่ได้ใส่ fal.ai billing key ที่ Settings → API Key จึงยังไม่เห็นยอดเครดิต" />;
  }

  if (credits.balance === undefined) {
    return <Chip name="fal" value="-" warn href="/settings" tip={credits.error ?? "อ่านยอดจาก fal ไม่ได้"} />;
  }

  const balance =
    credits.currency === "USD" || !credits.currency
      ? formatUsd(credits.balance)
      : `${credits.balance} ${credits.currency}`;

  return (
    <Popover
      trigger="click"
      placement="bottomRight"
      open={open}
      onOpenChange={setOpen}
      title="เครดิต fal.ai"
      content={
        <div style={{ maxWidth: 260 }}>
          <Typography.Text style={{ display: "block", fontSize: 22, fontWeight: 600 }}>{balance}</Typography.Text>
          <Typography.Text type="secondary" style={{ display: "block", fontSize: 12 }}>
            ยอดคงเหลือ (อัปเดตหลังสร้างคลิปหรือภาพเสร็จ)
          </Typography.Text>
          <Space orientation="vertical" size={8} style={{ width: "100%", marginTop: 12 }}>
            <Button
              type="primary"
              block
              href={FAL_BILLING_URL}
              target="_blank"
              rel="noopener noreferrer"
              onClick={() => setOpen(false)}
            >
              เติมเครดิตที่ fal ↗
            </Button>
            <Button
              block
              href={FAL_HOME_URL}
              target="_blank"
              rel="noopener noreferrer"
              onClick={() => setOpen(false)}
            >
              เปิดเว็บ fal.ai ↗
            </Button>
            <Tooltip title="ถามยอดล่าสุดจาก fal ตอนนี้ (ปกติอัปเดตเองทุก 2 นาที)">
              <Button block type="text" onClick={() => load(true)}>
                รีเฟรชยอด
              </Button>
            </Tooltip>
          </Space>
          <Typography.Text type="secondary" style={{ display: "block", fontSize: 12, marginTop: 8 }}>
            ปุ่มแรกเปิดหน้า Billing ของ fal ถ้ายังไม่ได้ล็อกอิน fal จะให้ล็อกอินก่อน
          </Typography.Text>
        </div>
      }
    >
      <button
        type="button"
        aria-label={`fal.ai credit ${balance}. Open the credit menu.`}
        style={{
          font: "inherit",
          fontSize: 13,
          whiteSpace: "nowrap",
          background: "transparent",
          border: 0,
          padding: "2px 8px",
          borderRadius: 999,
          color: "inherit",
          cursor: "pointer",
        }}
      >
        <span style={{ color: "var(--acmp-dim)", marginRight: 5 }}>fal</span>
        {balance}
        {credits.stale ? <span title={credits.error ?? "ยอดเก่า"} style={{ color: "var(--ant-color-warning, #faad14)", marginLeft: 3 }}>⚠</span> : null}
      </button>
    </Popover>
  );
}

const GEMINI_URL = "https://aistudio.google.com/";

/** The Gemini credit: Google has no balance to read, so this is the balance the owner typed in Settings minus
 *  what the app recorded spending on Gemini clips since (an estimate, marked with ~). Without a typed balance it
 *  shows the recorded spend. Not shown at all until a Google key is saved. */
function GeminiPart() {
  const [g, setG] = useState<GeminiCredits | null>(null);
  const [open, setOpen] = useState(false);

  const load = useCallback(() => {
    getGeminiCredits()
      .then(setG)
      .catch(() => {
        /* a convenience; stay as it was */
      });
  }, []);

  useEffect(() => {
    load();
    const iv = setInterval(load, POLL_MS);
    window.addEventListener(CREDITS_REFRESH_EVENT, load);
    return () => {
      clearInterval(iv);
      window.removeEventListener(CREDITS_REFRESH_EVENT, load);
    };
  }, [load]);

  if (!g) return <Chip name="Gemini" value="…" divider />;
  if (!g.configured) {
    return <Chip name="Gemini" value="-" divider href="/settings" tip="ยังไม่ได้ใส่ Google (Gemini) API key ที่ Settings → API Key" />;
  }

  const label = g.hasBalance && g.balance !== undefined ? `~${formatUsd(g.balance)}` : `ใช้ ${formatUsd(g.spent)}`;

  return (
    <Popover
      trigger="click"
      placement="bottomRight"
      open={open}
      onOpenChange={setOpen}
      title="เครดิต Google (Gemini)"
      content={
        <div style={{ maxWidth: 280 }}>
          <Typography.Text style={{ display: "block", fontSize: 22, fontWeight: 600 }}>{label}</Typography.Text>
          {g.hasBalance && g.balance !== undefined && g.entered !== undefined ? (
            <Typography.Text type="secondary" style={{ display: "block", fontSize: 12 }}>
              ประมาณการ: ยอดที่คุณกรอก {formatUsd(g.entered)} (เมื่อ {new Date(g.enteredAt ?? "").toLocaleString("th-TH")}) − ที่แอปบันทึกว่าใช้ไป {formatUsd(g.spent)}
            </Typography.Text>
          ) : (
            <Typography.Text type="secondary" style={{ display: "block", fontSize: 12 }}>
              Google ไม่มีทางอ่านยอดคงเหลือให้ จึงแสดงเฉพาะที่แอปบันทึกว่าใช้กับคลิป Gemini ไป ({formatUsd(g.spent)}) กรอกยอดใน Settings เพื่อให้แสดงยอดคงเหลือโดยประมาณ
            </Typography.Text>
          )}
          <Space orientation="vertical" size={8} style={{ width: "100%", marginTop: 12 }}>
            <Button type="primary" block href={GEMINI_URL} target="_blank" rel="noopener noreferrer" onClick={() => setOpen(false)}>
              เปิด Google AI Studio ↗
            </Button>
            <Link href="/settings" onClick={() => setOpen(false)}>
              <Button block>ตั้งยอดที่ Settings → Google</Button>
            </Link>
          </Space>
          <Typography.Text type="secondary" style={{ display: "block", fontSize: 12, marginTop: 8 }}>
            ยอดจริงดูและเติมเงินที่ AI Studio (หน้า Billing) ยอดนี้เลื่อนเองเมื่อสร้างคลิป Gemini เสร็จ แต่ไม่รู้การใช้งานนอกแอป
          </Typography.Text>
        </div>
      }
    >
      <button
        type="button"
        aria-label={`Gemini credit ${label}. Open the credit menu.`}
        style={{ font: "inherit", fontSize: 13, whiteSpace: "nowrap", background: "transparent", border: 0, borderLeft: "1px solid var(--acmp-rule)", padding: "2px 8px 2px 10px", borderRadius: 0, color: "inherit", cursor: "pointer" }}
      >
        <span style={{ color: "var(--acmp-dim)", marginRight: 5 }}>Gemini</span>
        {label}
      </button>
    </Popover>
  );
}

/** The credits in the menu bar, in one framed box: fal.ai, and Gemini once a Google key is saved. */
export default function CreditsBadge() {
  return (
    <div
      style={{
        display: "inline-flex",
        alignItems: "center",
        gap: 2,
        verticalAlign: "middle",
        padding: "3px 4px",
        border: "1px solid var(--acmp-rule)",
        background: "var(--acmp-raised)",
        borderRadius: 999,
        lineHeight: 1.4,
      }}
    >
      <FalPart />
      <GeminiPart />
    </div>
  );
}
