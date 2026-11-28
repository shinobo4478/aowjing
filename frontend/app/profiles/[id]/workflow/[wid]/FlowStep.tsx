"use client";

import type { ReactNode } from "react";
import { Tag, Typography } from "antd";

export type StepStatus = "done" | "current" | "todo";

/**
 * One step of a workflow. The step being worked on ("current") has a light running round
 * its frame (see .acmp-flow-step in globals.css); finished steps are calm, later ones dim.
 */
export default function FlowStep({
  n,
  title,
  subtitle,
  status,
  extra,
  children,
}: {
  n: number;
  title: string;
  subtitle?: string;
  status: StepStatus;
  /** Shown at the right of the title (a price, a count, a button). */
  extra?: ReactNode;
  children?: ReactNode;
}) {
  return (
    <section className={`acmp-flow-step is-${status}`} aria-current={status === "current" ? "step" : undefined}>
      <div className="acmp-flow-inner">
        <div style={{ display: "flex", gap: 12, alignItems: "flex-start", flexWrap: "wrap" }}>
          <span
            aria-hidden
            style={{
              flex: "0 0 auto",
              width: 28,
              height: 28,
              borderRadius: "50%",
              display: "flex",
              alignItems: "center",
              justifyContent: "center",
              fontWeight: 700,
              fontSize: 14,
              background: status === "done" ? "var(--acmp-succeeded)" : "var(--acmp-tungsten)",
              color: "#000",
            }}
          >
            {status === "done" ? "✓" : n}
          </span>
          <div style={{ flex: "1 1 240px", minWidth: 0 }}>
            <Typography.Text strong style={{ fontSize: 17 }}>
              {title}
            </Typography.Text>
            {status === "current" && (
              <Tag color="gold" style={{ marginLeft: 8 }}>
                ขั้นตอนปัจจุบัน
              </Tag>
            )}
            {subtitle && (
              <Typography.Text type="secondary" style={{ display: "block", fontSize: 13 }}>
                {subtitle}
              </Typography.Text>
            )}
          </div>
          {extra && <div>{extra}</div>}
        </div>
        {children && <div style={{ marginTop: 16 }}>{children}</div>}
      </div>
    </section>
  );
}
