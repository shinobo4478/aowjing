import type { ReactNode } from "react";
import { Button, Popover, Tag, Typography } from "antd";
import Stripe from "@/components/Stripe";
import { formatDate } from "@/lib/format";
import { tapeColor } from "@/lib/tape";
import { makesVideo, providerShort, videoModelLabel, videoStyleLabel, type Profile } from "@/lib/types";
import { pageTitle } from "@/lib/ui";

// Light tinted badges (a preset colour gives the fill; the theme's plain tag has none).
const badge = { margin: 0, fontSize: 13, paddingInline: 10 } as const;

function Field({
  label,
  children,
  wide,
  note,
}: {
  label: string;
  children: ReactNode;
  wide?: boolean;
  note?: boolean;
}) {
  return (
    <div className={wide ? "acmp-slate-field is-wide" : "acmp-slate-field"}>
      <div className="acmp-field-label">{label}</div>
      <div className={note ? "acmp-field-value is-note" : "acmp-field-value"}>
        {children}
      </div>
    </div>
  );
}

/**
 * The profile's header, laid out like a production slate: a clapper stripe in
 * the profile's own tape colour, the name as a title card, then ruled cells of
 * label/value fields. The ruling is real structure — these are fields.
 */
export default function ProfileSlate({
  profile,
  actions,
  compact,
}: {
  profile: Profile;
  actions: ReactNode;
  /** One slim bar of badges (the inner pages); the full slate is the profile's home. */
  compact?: boolean;
}) {
  if (compact) {
    const video = makesVideo(profile.provider);
    const details = (
      <div style={{ maxWidth: 360, display: "grid", gap: 8 }}>
        <div>
          <div className="acmp-field-label">Niche</div>
          <div>{profile.niche}</div>
        </div>
        <div>
          <div className="acmp-field-label">Updated</div>
          <div>{formatDate(profile.updatedAt)}</div>
        </div>
        {profile.description && (
          <div>
            <div className="acmp-field-label">Notes</div>
            <div style={{ whiteSpace: "pre-wrap", overflowWrap: "anywhere" }}>{profile.description}</div>
          </div>
        )}
      </div>
    );
    return (
      <div style={{ display: "flex", alignItems: "center", gap: 12, flexWrap: "wrap" }}>
        <span
          aria-hidden
          style={{ width: 6, alignSelf: "stretch", minHeight: 32, borderRadius: 3, background: tapeColor(profile.id) }}
        />
        <Typography.Title level={3} style={{ margin: 0, overflowWrap: "anywhere" }}>
          {profile.name}
        </Typography.Title>
        <div style={{ display: "flex", flexWrap: "wrap", gap: 4, flex: "1 1 200px" }}>
          <Tag color="blue" variant="filled" style={badge}>{providerShort(profile.provider)}</Tag>
          {video && <Tag color="purple" variant="filled" style={badge}>{videoStyleLabel(profile.videoStyle)}</Tag>}
          {video && (
            <Tag color="cyan" variant="filled" style={badge}>
              {videoModelLabel(profile.videoModel)} · {profile.videoAudio ? "sound on" : "silent"}
            </Tag>
          )}
        </div>
        <Popover content={details} title="รายละเอียดช่อง" trigger="click" placement="bottomRight">
          <Button size="small" shape="circle" aria-label="Profile details">
            ⓘ
          </Button>
        </Popover>
        <div>{actions}</div>
      </div>
    );
  }
  return (
    <div className="acmp-slate">
      <Stripe color={tapeColor(profile.id)} size={9} style={{ height: 16 }} />
      <div className="acmp-slate-head">
        <Typography.Title
          level={1}
          style={{
            ...pageTitle,
            fontSize: "clamp(30px, 5vw, 50px)",
            flex: "1 1 280px",
            minWidth: 0,
            overflowWrap: "anywhere",
          }}
        >
          {profile.name}
        </Typography.Title>
        <div>{actions}</div>
      </div>
      <div className="acmp-slate-fields">
        <Field label="Niche">{profile.niche}</Field>
        <Field label="Generator">{providerShort(profile.provider)}</Field>
        {makesVideo(profile.provider) && (
          <Field label="Video style">{videoStyleLabel(profile.videoStyle)}</Field>
        )}
        {makesVideo(profile.provider) && (
          <Field label="Default video model">
            {videoModelLabel(profile.videoModel)} · {profile.videoAudio ? "sound on" : "silent"}
          </Field>
        )}
        <Field label="Updated">{formatDate(profile.updatedAt)}</Field>
        {profile.description && (
          <Field label="Notes" wide note>
            {profile.description}
          </Field>
        )}
      </div>
    </div>
  );
}
