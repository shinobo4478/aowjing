"use client";

import Link from "next/link";
import { Alert, Button, Card, Col, Empty, Progress, Row, Spin, Typography } from "antd";
import SpendChart from "@/components/SpendChart";
import { formatUsdCents } from "@/lib/format";
import type { Dashboard as DashboardData, FalCredits } from "@/lib/types";
import { pageLede, pageTitle } from "@/lib/ui";
import { useDashboard } from "./useDashboard";
import { ActiveJobs, ComingSoon, RowLink, Section, Stat, ago, profileLink } from "./dashboardParts";

export default function Dashboard() {
  const { data, error, credits } = useDashboard();

  return (
    <>
      <Typography.Title level={1} style={pageTitle}>
        Dashboard
      </Typography.Title>
      <Typography.Paragraph type="secondary" style={pageLede}>
        What you have spent, what needs a look, and how far your videos are along.
      </Typography.Paragraph>

      {error && <Alert type="error" showIcon title={error} style={{ marginTop: 24 }} />}
      {!data && !error && (
        <div style={{ padding: 48, textAlign: "center" }}>
          <Spin />
        </div>
      )}
      {data && <Body d={data} credits={credits} />}
    </>
  );
}

function Body({ d, credits }: { d: DashboardData; credits: FalCredits | null }) {
  const { spend, active, pipeline, published, products } = d;
  const needsAttention = active.pending.length + active.failed.length;
  const shotsLeft = Math.max(0, pipeline.shots - pipeline.shotsMade);

  return (
    <>
      {/* --- Needs attention first: it is the only part that asks for action. --- */}
      {needsAttention === 0 ? (
        <div style={{ marginTop: 24 }}>
          <ActiveJobs active={active} />
        </div>
      ) : (
        <Section title="Needs a look" hint="Clips being made now and the latest that failed.">
          <ActiveJobs active={active} />
        </Section>
      )}

      {/* --- Spend --- */}
      <Section
        title="Spend"
        hint="What fal has really charged, from its billing records."
      >
        <Row gutter={[16, 16]}>
          <Col xs={24} md={14}>
            <Card style={{ height: "100%" }}>
              <Typography.Text type="secondary">Credits left on fal.ai</Typography.Text>
              <div style={{ fontSize: 46, lineHeight: 1.15, margin: "6px 0 2px" }}>
                {credits?.balance != null ? formatUsdCents(credits.balance) : credits && !credits.configured ? "Not set" : "—"}
              </div>
              <Typography.Text type="secondary">
                {credits && !credits.configured ? "Add a billing key in Settings" : "Balance of your fal account"}
              </Typography.Text>
            </Card>
          </Col>
          <Col xs={24} md={10}>
            <Card style={{ height: "100%" }}>
              <Typography.Text type="secondary">Spent today</Typography.Text>
              <div style={{ fontSize: 46, lineHeight: 1.15, margin: "6px 0 2px" }}>
                {spend.todayBilled === 0 && spend.todayUnbilled > 0 ? "—" : formatUsdCents(spend.todayCost)}
              </div>
              <Typography.Text type="secondary">
                {spend.todayUnbilled > 0
                  ? `${spend.todayUnbilled} not billed yet`
                  : `${spend.todayBilled} ${spend.todayBilled === 1 ? "clip" : "clips"}`}
              </Typography.Text>
            </Card>
          </Col>
        </Row>

        <Row gutter={[16, 16]} style={{ marginTop: 16 }}>
          <Col xs={8}>
            <Stat
              title="This month"
              value={spend.monthBilled === 0 && spend.monthUnbilled > 0 ? "—" : formatUsdCents(spend.monthCost)}
              note={
                spend.monthUnbilled > 0
                  ? `${spend.monthUnbilled} not billed yet`
                  : `${spend.monthBilled} ${spend.monthBilled === 1 ? "clip" : "clips"}`
              }
            />
          </Col>
          <Col xs={8}>
            <Stat
              title="Average per clip"
              value={spend.avgPerClip != null ? formatUsdCents(spend.avgPerClip) : "—"}
              note="This month, billed"
            />
          </Col>
          <Col xs={8}>
            <Stat
              title="All time"
              value={spend.totalBilled === 0 && spend.totalUnbilled > 0 ? "—" : formatUsdCents(spend.totalCost)}
              note={
                spend.totalUnbilled > 0
                  ? `${spend.totalUnbilled} older clips have no bill`
                  : `${spend.totalBilled} clips`
              }
            />
          </Col>
        </Row>

        <Row gutter={[16, 16]} style={{ marginTop: 16 }}>
          <Col xs={24} md={14}>
            <Card size="small" title="Last 14 days">
              <SpendChart days={spend.days.slice(-14)} />
            </Card>
          </Col>
          <Col xs={24} md={10}>
            <Card size="small" title="By profile, this month">
              {spend.byProfile.length === 0 ? (
                <Typography.Text type="secondary">No billed clips this month.</Typography.Text>
              ) : (
                spend.byProfile.map((p) => (
                  <Link
                    key={p.profileId}
                    href={profileLink(p.profileId, "generations")}
                    style={{ display: "block", color: "inherit", marginBottom: 12 }}
                  >
                    <div style={{ display: "flex", justifyContent: "space-between", gap: 12 }}>
                      <span style={{ overflowWrap: "anywhere" }}>{p.name}</span>
                      <strong>{formatUsdCents(p.cost)}</strong>
                    </div>
                    <Progress
                      percent={spend.monthCost > 0 ? (p.cost / spend.monthCost) * 100 : 0}
                      showInfo={false}
                      size="small"
                      strokeColor="var(--acmp-tungsten)"
                    />
                  </Link>
                ))
              )}
            </Card>
          </Col>
        </Row>
      </Section>

      {/* --- Pipeline --- */}
      <Section title="Production" hint="How far the videos are along.">
        <Row gutter={[16, 16]}>
          <Col xs={12} md={6}>
            <Stat title="Videos" value={pipeline.videos} note={`${pipeline.shots} shots in all`} />
          </Col>
          <Col xs={12} md={6}>
            <Stat
              title="Shots made"
              value={`${pipeline.shotsMade} / ${pipeline.shots}`}
              note={shotsLeft > 0 ? `${shotsLeft} still to make` : "All shots made"}
            />
          </Col>
          <Col xs={12} md={6}>
            <Stat
              title="OK’d, not made yet"
              value={pipeline.approvedNotMade}
              note={pipeline.approvedNotMade > 0 ? "Ready to generate in bulk" : "Nothing waiting"}
            />
          </Col>
          <Col xs={12} md={6}>
            <Stat
              title="Not published"
              value={pipeline.unpublishedClips}
              note="Finished clips, retakes included"
            />
          </Col>
        </Row>
        {pipeline.shots > 0 && (
          <Progress
            percent={Math.round((pipeline.shotsMade / pipeline.shots) * 100)}
            strokeColor="var(--acmp-tungsten)"
            style={{ marginTop: 16 }}
          />
        )}
      </Section>

      {/* --- Published --- */}
      <Section title="Published" hint="Videos sent to YouTube from this app.">
        <Row gutter={[16, 16]}>
          <Col xs={8} md={6}>
            <Stat title="Last 7 days" value={published.last7Days} />
          </Col>
          <Col xs={8} md={6}>
            <Stat title="Last 30 days" value={published.last30Days} />
          </Col>
          <Col xs={8} md={6}>
            <Stat title="Total" value={published.total} />
          </Col>
        </Row>
        <Card size="small" title="Latest" style={{ marginTop: 16 }}>
          {published.recent.length === 0 ? (
            <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} description="Nothing published yet" />
          ) : (
            published.recent.map((u) => (
              <a
                key={u.id}
                href={u.url}
                target="_blank"
                rel="noreferrer"
                style={{
                  display: "block",
                  padding: "10px 0",
                  borderTop: "1px solid var(--acmp-rule-soft)",
                  color: "inherit",
                }}
              >
                <strong>{u.title}</strong> ↗
                <div>
                  <Typography.Text type="secondary" style={{ fontSize: 13 }}>
                    {u.profileName} · {u.channelName} · {u.privacy} · {ago(u.createdAt)}
                  </Typography.Text>
                </div>
              </a>
            ))
          )}
        </Card>
      </Section>

      {/* --- Products --- */}
      <Section title="Shopee products" hint="The catalog and where it is pinned.">
        <Row gutter={[16, 16]}>
          <Col xs={12} md={6}>
            <Stat title="In catalog" value={products.total} />
          </Col>
          <Col xs={12} md={6}>
            <Stat
              title="Pinned to a clip"
              value={`${products.pinned} / ${products.total}`}
              note={products.total - products.pinned > 0 ? `${products.total - products.pinned} not used yet` : undefined}
            />
          </Col>
        </Row>
        {products.unpinned.length > 0 && (
          <Card
            size="small"
            title="Not pinned to any clip"
            extra={
              <Link href="/products">
                <Button size="small">Open products</Button>
              </Link>
            }
            style={{ marginTop: 16 }}
          >
            {products.unpinned.map((p) => (
              <RowLink key={p.id} href="/products">
                {p.name}
              </RowLink>
            ))}
          </Card>
        )}
      </Section>

      {/* --- Not wired up yet: the places are reserved, the data is not there. --- */}
      <Section
        title="Results"
        hint="What the clips earn back. Needs connections that are not made yet."
      >
        <Row gutter={[16, 16]}>
          <Col xs={24} md={12}>
            <ComingSoon
              title="YouTube performance"
              needs="Views and likes per published video. Reading them needs a call to YouTube’s API for each upload; the channel connection you already made may be enough for views and likes, while watch time and revenue need a further permission."
            />
          </Col>
          <Col xs={24} md={12}>
            <ComingSoon
              title="Shopee commission"
              needs="Clicks, orders and commission per clip. Needs a Shopee Affiliate account and its Open API credentials (Phase 3 B)."
            />
          </Col>
        </Row>
      </Section>
    </>
  );
}
