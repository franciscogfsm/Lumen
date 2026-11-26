"use client";

import * as React from "react";

import Link from "next/link";

import {
  ActivityIcon,
  ArrowUpRightIcon,
  BugIcon,
  ClockIcon,
  NetworkIcon,
  ShieldCheckIcon,
  TargetIcon,
  ZapIcon,
} from "lucide-react";
import { Bar, BarChart, CartesianGrid, XAxis, YAxis } from "recharts";

import { StatusBadge } from "@/components/status-badge";
import { Card } from "@/components/ui/card";
import { type ChartConfig, ChartContainer, ChartTooltip, ChartTooltipContent } from "@/components/ui/chart";
import { Progress } from "@/components/ui/progress";
import { api } from "@/lib/api";
import type {
  Activity,
  Agent,
  ConvTokenSummary,
  Finding,
  FindingStats,
  InterceptPending,
  LLMProfile,
  MCPServer,
  Settings,
  SkillItem,
  Stats,
  Task,
  Tool,
  TrafficExchange,
  UsageStats,
} from "@/lib/types";
import { cn } from "@/lib/utils";
import { intlLocale, t } from "@/i18n";
import { setVisibleInterval } from "@/lib/polling";

// ── chart constants ───────────────────────────────────────────────────────────

const dailyTrendConfig = {
  input: { label: t("Input"), color: "hsl(217 91% 60%)" },
  output: { label: t("Output"), color: "hsl(263 70% 60%)" },
  cacheRead: { label: t("Cache read"), color: "hsl(160 60% 45%)" },
} satisfies ChartConfig;

// ── helpers ──────────────────────────────────────────────────────────────────

function fmtRel(ts?: string | number): string {
  if (!ts) return "—";
  const ms = Date.now() - (typeof ts === "number" ? ts * 1000 : Date.parse(ts as string));
  const s = Math.floor(ms / 1000);
  if (s < 60) return t("{n}s ago", { n: s });
  const m = Math.floor(s / 60);
  if (m < 60) return t("{n}m ago", { n: m });
  const h = Math.floor(m / 60);
  if (h < 24) return t("{n}h ago", { n: h });
  return t("{n}d ago", { n: Math.floor(h / 24) });
}

// One entry per day from (today - days) to today, so the chart's time axis has no gaps.
function fillDays(m: Map<string, { input: number; output: number; cacheRead: number }>, days: number) {
  const out: { date: string; input: number; output: number; cacheRead: number }[] = [];
  const d = new Date();
  d.setDate(d.getDate() - days + 1);
  for (let i = 0; i < days; i++, d.setDate(d.getDate() + 1)) {
    const key = d.toISOString().slice(0, 10);
    out.push({ date: key.slice(5), ...(m.get(key) ?? { input: 0, output: 0, cacheRead: 0 }) });
  }
  return out;
}

function fmtTokens(n: number): string {
  if (n >= 1_000_000) return (n / 1_000_000).toFixed(1) + "M";
  if (n >= 1000) return (n / 1000).toFixed(1) + "k";
  return String(n);
}

const ASSET_TYPE_LABELS: Record<string, string> = {
  root_domain: t("Root domain"),
  ip: "IP",
  subdomain: t("Subdomain"),
  app: t("App"),
  service: t("Service"),
  endpoint: t("Endpoint"),
};

const ASSET_COLORS: Record<string, string> = {
  root_domain: "bg-blue-500",
  ip: "bg-indigo-400",
  subdomain: "bg-violet-500",
  app: "bg-orange-400",
  service: "bg-cyan-500",
  endpoint: "bg-emerald-500",
};

function statusColor(code: number): string {
  if (code < 300) return "text-emerald-500";
  if (code < 400) return "text-blue-400";
  if (code < 500) return "text-amber-400";
  return "text-red-400";
}

function statusBg(code: number): string {
  if (code < 300) return "bg-emerald-500";
  if (code < 400) return "bg-blue-400";
  if (code < 500) return "bg-amber-400";
  return "bg-red-400";
}

// ── sub-components ────────────────────────────────────────────────────────────

function LiveDot({ className }: { className?: string }) {
  return <span className={cn("inline-block size-1.5 shrink-0 animate-pulse rounded-full bg-blue-400", className)} />;
}

// ── page ─────────────────────────────────────────────────────────────────────

export default function DashboardPage() {
  // data state
  const [tasks, setTasks] = React.useState<Task[]>([]);
  const [findings, setFindings] = React.useState<Finding[]>([]);
  const [findingStats, setFindingStats] = React.useState<FindingStats | null>(null);
  const [stats, setStats] = React.useState<Stats | null>(null);
  const [settings, setSettings] = React.useState<Settings | null>(null);
  const [pending, setPending] = React.useState<InterceptPending[]>([]);
  const [activity, setActivity] = React.useState<Activity[]>([]);
  const [convTokens, setConvTokens] = React.useState<ConvTokenSummary[]>([]);
  const [usageStats, setUsageStats] = React.useState<UsageStats | null>(null);
  const [assetCounts, setAssetCounts] = React.useState<Record<string, number>>({});
  const [traffic, setTraffic] = React.useState<TrafficExchange[]>([]);
  const [agents, setAgents] = React.useState<Agent[]>([]);
  const [mcpServers, setMcpServers] = React.useState<MCPServer[]>([]);
  const [skills, setSkills] = React.useState<SkillItem[]>([]);
  const [tools, setTools] = React.useState<Tool[]>([]);
  const [llmProfiles, setLLMProfiles] = React.useState<LLMProfile[]>([]);
  const [sources, setSources] = React.useState<Record<string, boolean>>({});
  const [tokenVersion, setTokenVersion] = React.useState<"old" | "new">("new");

  React.useEffect(() => {
    let alive = true;
    async function read<T>(key: string, request: () => Promise<T>, update: (value: T) => void) {
      try {
        const value = await request();
        if (!alive) return false;
        update(value);
        setSources((current) => current[key] ? current : { ...current, [key]: true });
        return true;
      } catch {
        if (alive) setSources((current) => current[key] === false ? current : { ...current, [key]: false });
        return false;
      }
    }
    const live = () => Promise.all([
      read("approvals", api.interceptPending, setPending),
      read("activity", () => api.activity(undefined, { limit: 20 }), (value) => setActivity(value.items)),
    ]);
    const overview = () => Promise.all([
      read("tasks", api.tasks, (value) => setTasks(value.tasks)),
      read("findingStats", api.findingStats, setFindingStats),
      read("findings", () => api.findingsPage({ page: 1, pageSize: 8, sort: "time" }), (value) => setFindings(value.items)),
      read("traffic", () => api.traffic(0, 50), (value) => setTraffic(value.exchanges ?? [])),
      read("assets", api.assetCounts, setAssetCounts),
    ]);
    const system = () => Promise.all([
      read("stats", api.stats, setStats),
      read("settings", api.settings, setSettings),
      read("agents", api.agents, setAgents),
      read("mcp", api.mcpServers, setMcpServers),
      read("skills", api.skills, setSkills),
      read("tools", api.tools, setTools),
      read("profiles", api.llmProfiles, setLLMProfiles),
      read("usage", () => api.usageStats(365), setUsageStats),
    ]);
    const initialLive = live();
    const initialOverview = overview();
    const initialSystem = system();
    const stopLive = setVisibleInterval(async () => { await initialLive; if (alive) await live(); }, 8000);
    const stopOverview = setVisibleInterval(async () => { await initialOverview; if (alive) await overview(); }, 25000);
    const stopSystem = setVisibleInterval(async () => { await initialSystem; if (alive) await system(); }, 60000);
    return () => {
      alive = false;
      stopLive();
      stopOverview();
      stopSystem();
    };
  }, []);

  React.useEffect(() => {
    if (tokenVersion !== "old") return;
    let alive = true;
    const load = async () => {
      try {
        const value = await api.conversationTokens();
        if (!alive) return;
        setConvTokens(value);
        setSources((current) => ({ ...current, legacyUsage: true }));
      } catch {
        if (alive) setSources((current) => ({ ...current, legacyUsage: false }));
      }
    };
    void load();
    const stop = setVisibleInterval(load, 60000);
    return () => { alive = false; stop(); };
  }, [tokenVersion]);

  // ── derived ───────────────────────────────────────────────────────────────

  const tasksByStatus = React.useMemo(() => {
    const m: Record<string, number> = {};
    for (const t of tasks) m[t.status] = (m[t.status] ?? 0) + 1;
    return m;
  }, [tasks]);

  const findingsBySev = findingStats;

  const sortedTasks = React.useMemo(
    () =>
      [...tasks]
        .sort((a, b) => (b.last_activity_unix ?? b.created_unix ?? 0) - (a.last_activity_unix ?? a.created_unix ?? 0))
        .slice(0, 5),
    [tasks],
  );

  const recentFindings = findings;

  const recentActivity = React.useMemo(
    () =>
      [...activity]
        .filter((a) => a.kind !== "usage")
        .sort((a, b) => b.seq - a.seq)
        .slice(0, 6),
    [activity],
  );

  const activityKinds = (["tool_use", "tool_result", "text", "thinking", "result"] as const)
    .map((kind) => ({ kind, count: activity.filter((a) => a.kind === kind).length }))
    .filter((k) => k.count > 0);

  const totalAssets = React.useMemo(() => Object.values(assetCounts).reduce((a, b) => a + b, 0), [assetCounts]);

  // asset type breakdown
  const assetByType = React.useMemo(() => {
    return Object.entries(assetCounts)
      .filter(([, n]) => n > 0)
      .sort(([, a], [, b]) => b - a)
      .slice(0, 8);
  }, [assetCounts]);

  const assetMax = assetByType[0]?.[1] ?? 1;

  // traffic status code breakdown
  const trafficByCodes = React.useMemo(() => {
    const m: Record<number, number> = {};
    for (const e of traffic) {
      const bucket = Math.floor(e.status / 100) * 100;
      m[bucket] = (m[bucket] ?? 0) + 1;
    }
    return Object.entries(m)
      .sort(([a], [b]) => Number(a) - Number(b))
      .map(([code, n]) => ({ code: Number(code), n }));
  }, [traffic]);

  const recentTraffic = [...traffic].sort((a, b) => Date.parse(b.ts) - Date.parse(a.ts)).slice(0, 5);

  // system
  const activeProfile = llmProfiles.find((p) => p.is_default);
  const enabledTools = tools.filter((t) => t.enabled);
  const pendingCount = pending.length;

  // ── token stats per LLM profile ──────────────────────────────────────────
  // tasks whose llm_profile_id is null/undefined used the active default profile
  const defaultProfileId = activeProfile ? Number(activeProfile.id) : null;

  // Data source toggle: old = activity (task.tokens + conversations), new = the llm_usage metering ledger.
  // selected profile tab: "all" = all; number = specific profile id
  const [tokenTab, setTokenTab] = React.useState<number | null | "all">("all");
  // day range for the daily bar chart
  const [tokenDays, setTokenDays] = React.useState<7 | 30 | 90 | 180 | 365>(30);

  // profile name → id, mapping llm_usage profile_name to the existing profile tabs.
  const profileIdByName = React.useMemo(() => {
    const m = new Map<string, number>();
    for (const p of llmProfiles) m.set(p.name, Number(p.id));
    return m;
  }, [llmProfiles]);

  type Bucket = { input: number; output: number; cacheRead: number; cacheWrite: number; taskCount: number };

  // Old: bucketed by profile (task.tokens from activity + conversation usage).
  const tokenByProfileOld = React.useMemo<Map<number | null, Bucket>>(() => {
    const m = new Map<number | null, Bucket>();
    const fold = (key: number | null, inp: number, out: number, cr: number, cw: number, addTask: boolean) => {
      const prev = m.get(key) ?? { input: 0, output: 0, cacheRead: 0, cacheWrite: 0, taskCount: 0 };
      m.set(key, {
        input: prev.input + inp,
        output: prev.output + out,
        cacheRead: prev.cacheRead + cr,
        cacheWrite: prev.cacheWrite + cw,
        taskCount: prev.taskCount + (addTask ? 1 : 0),
      });
    };
    for (const t of tasks) {
      fold(
        t.llm_profile_id ?? defaultProfileId,
        t.tokens?.input_tokens ?? 0,
        t.tokens?.output_tokens ?? 0,
        t.tokens?.cache_read_tokens ?? 0,
        t.tokens?.cache_write_tokens ?? 0,
        true,
      );
    }
    for (const c of convTokens) {
      fold(
        c.llm_profile_id ?? defaultProfileId,
        c.input_tokens,
        c.output_tokens,
        c.cache_read_tokens,
        c.cache_write_tokens,
        false,
      );
    }
    return m;
  }, [tasks, convTokens, defaultProfileId]);

  // New: bucketed by profile (from the llm_usage global aggregate, exact per call).
  const tokenByProfileNew = React.useMemo<Map<number | null, Bucket>>(() => {
    const m = new Map<number | null, Bucket>();
    for (const p of usageStats?.by_profile ?? []) {
      // No matching profile (renamed/deleted/empty name) → falls into the default bucket, still counted in "All".
      const key = profileIdByName.get(p.profile_name) ?? defaultProfileId;
      const prev = m.get(key) ?? { input: 0, output: 0, cacheRead: 0, cacheWrite: 0, taskCount: 0 };
      m.set(key, {
        input: prev.input + p.input_tokens,
        output: prev.output + p.output_tokens,
        cacheRead: prev.cacheRead + p.cache_read_tokens,
        cacheWrite: prev.cacheWrite + p.cache_write_tokens,
        taskCount: prev.taskCount + p.tasks,
      });
    }
    return m;
  }, [usageStats, profileIdByName, defaultProfileId]);

  const tokenByProfile = tokenVersion === "new" ? tokenByProfileNew : tokenByProfileOld;

  const displayedTokens = React.useMemo(() => {
    if (tokenTab === "all") {
      let input = 0,
        output = 0,
        cacheRead = 0,
        cacheWrite = 0,
        taskCount = 0;
      for (const v of tokenByProfile.values()) {
        input += v.input;
        output += v.output;
        cacheRead += v.cacheRead;
        cacheWrite += v.cacheWrite;
        taskCount += v.taskCount;
      }
      return { input, output, cacheRead, cacheWrite, taskCount };
    }
    const v = tokenByProfile.get(tokenTab as number | null);
    return v
      ? { input: v.input, output: v.output, cacheRead: v.cacheRead, cacheWrite: v.cacheWrite, taskCount: v.taskCount }
      : { input: 0, output: 0, cacheRead: 0, cacheWrite: 0, taskCount: 0 };
  }, [tokenTab, tokenByProfile]);

  // Old daily: buckets each task/conversation's total by its creation date (approximate, not real daily spend).
  const dailyTokenDataOld = React.useMemo(() => {
    const now = new Date();
    now.setDate(now.getDate() - tokenDays);
    const cutoff = now.toISOString().slice(0, 10);
    const m = new Map<string, { input: number; output: number; cacheRead: number }>();
    const fold = (date: string, inp: number, out: number, cr: number) => {
      if (date < cutoff) return;
      const prev = m.get(date) ?? { input: 0, output: 0, cacheRead: 0 };
      m.set(date, { input: prev.input + inp, output: prev.output + out, cacheRead: prev.cacheRead + cr });
    };
    for (const t of tasks) {
      if (tokenTab !== "all" && (t.llm_profile_id ?? defaultProfileId) !== tokenTab) continue;
      fold(
        t.created_at.slice(0, 10),
        t.tokens?.input_tokens ?? 0,
        t.tokens?.output_tokens ?? 0,
        t.tokens?.cache_read_tokens ?? 0,
      );
    }
    for (const c of convTokens) {
      if (tokenTab !== "all" && (c.llm_profile_id ?? defaultProfileId) !== tokenTab) continue;
      fold(c.created_at.slice(0, 10), c.input_tokens, c.output_tokens, c.cache_read_tokens);
    }
    return fillDays(m, tokenDays);
  }, [tasks, convTokens, tokenDays, tokenTab, defaultProfileId]);

  // New daily: real daily spend from llm_usage (ts is the actual call time).
  const dailyTokenDataNew = React.useMemo(() => {
    const now = new Date();
    now.setDate(now.getDate() - tokenDays);
    const cutoff = now.toISOString().slice(0, 10);
    const m = new Map<string, { input: number; output: number; cacheRead: number }>();
    for (const d of usageStats?.daily ?? []) {
      if (d.date < cutoff) continue;
      if (tokenTab !== "all" && (profileIdByName.get(d.profile_name) ?? defaultProfileId) !== tokenTab) continue;
      const prev = m.get(d.date) ?? { input: 0, output: 0, cacheRead: 0 };
      m.set(d.date, {
        input: prev.input + d.input_tokens,
        output: prev.output + d.output_tokens,
        cacheRead: prev.cacheRead + d.cache_read_tokens,
      });
    }
    return fillDays(m, tokenDays);
  }, [usageStats, tokenDays, tokenTab, profileIdByName, defaultProfileId]);

  const dailyTokenData = tokenVersion === "new" ? dailyTokenDataNew : dailyTokenDataOld;
  const rangeTotal = dailyTokenData.reduce((sum, d) => sum + d.input + d.output, 0);

  // Real billed spend from the provider (same source as the top-bar chip).
  const [spend, setSpend] = React.useState<Awaited<ReturnType<typeof api.llmSpend>> | null>(null);
  React.useEffect(() => {
    api
      .llmSpend()
      .then(setSpend)
      .catch(() => setSpend(null));
  }, []);

  // Per-model share of all-time tokens, for the "All" tab.
  const modelShare = [...tokenByProfile.entries()]
    .map(([id, v]) => ({
      name: llmProfiles.find((p) => Number(p.id) === id)?.name ?? t("Default"),
      total: v.input + v.output,
    }))
    .filter((m) => m.total > 0)
    .sort((a, b) => b.total - a.total);
  const hasUnavailableSources = Object.entries(sources).some(([key, ok]) => !ok && (key !== "legacyUsage" || tokenVersion === "old"));
  const usageReady = tokenVersion === "new" ? sources.usage : sources.legacyUsage && sources.tasks;
  const number = new Intl.NumberFormat(intlLocale);

  // activity kind label
  function kindLabel(a: Activity): string {
    if (a.kind === "tool_use") return a.tool ?? t("tool_use");
    if (a.kind === "tool_result") return t("tool_result");
    return t(a.kind);
  }

  function workerBg(w: string): string {
    if (w === "planner") return "bg-violet-500/10 text-violet-400 border-violet-500/20";
    if (w === "mainagent") return "bg-cyan-500/10 text-cyan-400 border-cyan-500/20";
    return "bg-blue-500/10 text-blue-400 border-blue-500/20";
  }

  // ── render ────────────────────────────────────────────────────────────────

  return (
    <div className="mx-auto flex w-full max-w-[100rem] flex-1 flex-col gap-5 pb-8">
      {hasUnavailableSources && (
        <p className="flex items-center gap-2 text-muted-foreground text-xs" role="status">
          <span className="size-1.5 rounded-full bg-amber-500" />
          {t("Some dashboard data is unavailable. Last loaded results are shown where available.")}
        </p>
      )}

      {/* ── Row 1: one stat bar ── */}
      <Card className="grid grid-cols-2 gap-0 py-0 sm:grid-cols-3 lg:grid-cols-5">
        <Stat
          icon={TargetIcon}
          label={t("Active tasks")}
          value={sources.tasks ? number.format(tasksByStatus.running ?? 0) : "—"}
          suffix={sources.tasks ? `/ ${number.format(tasks.length)}` : undefined}
        >
          {(tasksByStatus.running ?? 0) > 0 && (
            <span className="text-blue-500">{t("Exploring {count}", { count: tasksByStatus.running })}</span>
          )}
          {(tasksByStatus.paused ?? 0) > 0 && (
            <span className="text-amber-500">{t("Paused {count}", { count: tasksByStatus.paused })}</span>
          )}
          {(tasksByStatus.done ?? 0) > 0 && (
            <span className="text-emerald-500">{t("Completed {count}", { count: tasksByStatus.done })}</span>
          )}
          {sources.tasks && tasks.length === 0 && <span>{t("No tasks")}</span>}
        </Stat>

        <Stat
          icon={BugIcon}
          label={t("Findings")}
          value={sources.findingStats && findingStats ? number.format(findingStats.total) : "—"}
        >
          {sources.findingStats && findingsBySev && (
            <>
              <span className="text-rose-500">{t("Critical {count}", { count: findingsBySev.critical })}</span>
              <span className="text-red-400">{t("High {count}", { count: findingsBySev.high })}</span>
              <span className="text-amber-500">{t("Medium {count}", { count: findingsBySev.medium })}</span>
              <span>{t("Low {count}", { count: findingsBySev.low })}</span>
            </>
          )}
        </Stat>

        <Stat icon={NetworkIcon} label={t("Asset nodes")} value={sources.assets ? number.format(totalAssets) : "—"}>
          <span>{t("Shared across tasks")}</span>
        </Stat>

        <Stat icon={ActivityIcon} label={t("Recent requests")} value={sources.traffic ? number.format(traffic.length) : "—"}>
          {!sources.settings ? (
            "—"
          ) : settings?.traffic_capture ? (
            <>
              <LiveDot />
              <span>{t("Recording")}</span>
            </>
          ) : (
            <span>{t("Capture is off")}</span>
          )}
        </Stat>

        <Stat
          icon={ZapIcon}
          label={t("Token usage")}
          value={usageReady ? fmtTokens(displayedTokens.input + displayedTokens.output) : "—"}
        >
          {usageReady && (
            <span className="truncate">
              {t("In {input} (incl. cache {cache}) · Out {output}", {
                input: fmtTokens(displayedTokens.input),
                cache: fmtTokens(displayedTokens.cacheRead),
                output: fmtTokens(displayedTokens.output),
              })}
            </span>
          )}
        </Stat>
      </Card>

      {/* ── Row 2: Activity feed | Findings ── */}
      <div className="grid grid-cols-1 gap-4 lg:grid-cols-2">
        <Panel
          icon={ActivityIcon}
          title={t("Activity feed")}
          meta={t("{count} events", { count: activity.filter((a) => a.kind !== "usage").length })}
          href="/function/tasks"
          linkLabel={t("View tasks")}
        >
          {activityKinds.length > 0 && (
            <div className="mb-2 flex flex-wrap gap-1.5">
              {activityKinds.map(({ kind, count }) => (
                <span
                  key={kind}
                  className="inline-flex items-center gap-1.5 rounded-full bg-muted/60 px-2 py-0.5 text-[11px] text-muted-foreground"
                >
                  <span className={cn("size-1.5 rounded-full", KIND_DOT[kind] ?? "bg-slate-400")} />
                  {t(kind)}
                  <span className="font-medium text-foreground tabular-nums">{count}</span>
                </span>
              ))}
            </div>
          )}
          {recentActivity.length === 0 ? (
            <Empty>
              {sources.activity === false
                ? t("Failed to load results.")
                : sources.activity
                  ? t("No activity records")
                  : t("Loading…")}
            </Empty>
          ) : (
            <ol className="relative">
              {recentActivity.map((a, i) => (
                <li key={a.seq} className="relative flex gap-3 py-2.5">
                  {i < recentActivity.length - 1 && (
                    <span aria-hidden className="absolute top-5 bottom-0 left-[3.5px] w-px bg-border" />
                  )}
                  <span
                    className={cn(
                      "relative mt-1.5 size-2 shrink-0 rounded-full ring-4 ring-card",
                      KIND_DOT[a.kind] ?? "bg-slate-400",
                    )}
                  />
                  <div className="min-w-0 flex-1">
                    <div className="flex items-center gap-2 text-xs">
                      <span className="truncate font-medium">{kindLabel(a)}</span>
                      <span className={cn("shrink-0 rounded-md border px-1.5 font-mono text-[10px]", workerBg(a.worker))}>
                        {a.worker}
                      </span>
                    </div>
                    <p className="mt-0.5 truncate text-xs text-muted-foreground">{a.summary}</p>
                  </div>
                  <time className="shrink-0 pt-px text-[11px] tabular-nums text-muted-foreground">{fmtRel(a.ts)}</time>
                </li>
              ))}
            </ol>
          )}
        </Panel>

        <Panel icon={BugIcon} title={t("Findings")} href="/function/findings" linkLabel={t("All")}>
          {recentFindings.length === 0 ? (
            <Empty>
              {sources.findings === false ? t("Failed to load results.") : sources.findings ? t("No findings") : t("Loading…")}
            </Empty>
          ) : (
            <div className="-mx-2 flex flex-col">
              {recentFindings.map((f) => (
                <Link
                  key={f.finding_id ?? f.id}
                  href={
                    f.finding_id
                      ? `/function/findings/detail?id=${encodeURIComponent(f.finding_id)}`
                      : "/function/findings"
                  }
                  className="group flex items-start gap-3 rounded-lg px-2 py-2.5 transition-colors hover:bg-muted/60 focus-visible:outline-ring"
                >
                  <StatusBadge domain="severity" value={f.severity} className="mt-0.5 shrink-0 px-1.5 py-0 text-[11px]" />
                  <div className="min-w-0 flex-1">
                    <div className="truncate text-sm font-medium group-hover:underline">{f.name || f.vulnclass}</div>
                    <p className="mt-0.5 line-clamp-2 text-xs leading-snug text-muted-foreground">{f.summary}</p>
                    {f.task_description && (
                      <p className="mt-1 truncate text-[11px] text-muted-foreground/80">{f.task_description}</p>
                    )}
                  </div>
                  <time className="shrink-0 pt-0.5 text-[11px] tabular-nums text-muted-foreground">{fmtRel(f.ts)}</time>
                </Link>
              ))}
            </div>
          )}
        </Panel>
      </div>

      {/* ── Row 3: Tasks ── */}
      <Panel
        icon={ClockIcon}
        title={t("Tasks")}
        meta={t("{count} tasks", { count: tasks.length })}
        href="/function/tasks"
        linkLabel={t("All")}
        flush
      >
        <div className="overflow-x-auto">
          <table className="w-full min-w-[40rem] border-collapse text-xs">
            <thead>
              <tr className="border-y bg-muted/30">
                {["Task", "Status", "Engine", "Goal progress", "In flight", "Last activity"].map((h) => (
                  <th key={h} className="px-5 py-2 text-left text-[11px] font-medium text-muted-foreground">
                    {t(h)}
                  </th>
                ))}
              </tr>
            </thead>
            <tbody>
              {sortedTasks.length === 0 ? (
                <tr>
                  <td colSpan={6}>
                    <Empty>
                      {sources.tasks === false ? t("Failed to load results.") : sources.tasks ? t("No tasks") : t("Loading…")}
                    </Empty>
                  </td>
                </tr>
              ) : (
                sortedTasks.map((task) => {
                  const goalsPct = task.goals_total
                    ? Math.round(((task.goals_met ?? 0) / task.goals_total) * 100)
                    : null;
                  return (
                    <tr key={task.id} className="border-b transition-colors last:border-0 hover:bg-muted/40">
                      <td className="max-w-xs px-5 py-3">
                        <Link href={`/function/tasks/detail?id=${task.id}`} className="group flex flex-col">
                          <span className="truncate text-sm font-medium group-hover:underline">{task.description}</span>
                          <span className="mt-0.5 truncate font-mono text-[11px] text-muted-foreground">{task.id}</span>
                        </Link>
                      </td>
                      <td className="px-5 py-3">
                        <StatusBadge domain="task" value={task.status} dot className="px-1.5 py-0 text-[11px]" />
                      </td>
                      <td className="px-5 py-3">
                        <StatusBadge domain="engine" value={task.engine_mode ?? "idle"} className="px-1.5 py-0 text-[11px]" />
                      </td>
                      <td className="px-5 py-3">
                        {goalsPct !== null ? (
                          <div className="flex items-center gap-2.5">
                            <Progress value={goalsPct} className="h-1.5 w-20" />
                            <span className="tabular-nums text-muted-foreground">
                              {task.goals_met ?? 0}/{task.goals_total}
                            </span>
                          </div>
                        ) : (
                          <span className="text-muted-foreground">—</span>
                        )}
                      </td>
                      <td className="px-5 py-3 tabular-nums">
                        {(task.in_flight ?? 0) > 0 ? (
                          <span className="inline-flex items-center gap-1.5 font-medium">
                            <LiveDot />
                            {task.in_flight}
                          </span>
                        ) : (
                          <span className="text-muted-foreground">—</span>
                        )}
                      </td>
                      <td className="px-5 py-3 tabular-nums text-muted-foreground">
                        {fmtRel(task.last_activity_unix ?? task.created_unix)}
                      </td>
                    </tr>
                  );
                })
              )}
            </tbody>
          </table>
        </div>
      </Panel>

      {/* ── Row 4: LLM token usage ── */}
      <Panel
        icon={ZapIcon}
        title={t("LLM token usage")}
        actions={
          <div className="flex flex-wrap items-center gap-2">
            <Segmented
              value={tokenTab}
              onChange={setTokenTab}
              options={[
                { value: "all" as const, label: t("All") },
                ...llmProfiles.map((p) => {
                  const key = Number(p.id);
                  const hasData = tokenByProfile.has(key) || (p.is_default && tokenByProfile.has(defaultProfileId));
                  const resolvedKey = tokenByProfile.has(key) ? key : p.is_default ? defaultProfileId : key;
                  return {
                    value: resolvedKey,
                    dim: !hasData,
                    label: (
                      <>
                        {p.name}
                        {p.is_default && <span className="size-1.5 rounded-full bg-emerald-500" title={t("Default")} />}
                      </>
                    ),
                  };
                }),
              ]}
            />
            <Segmented
              value={tokenVersion}
              onChange={setTokenVersion}
              options={[
                {
                  value: "new" as const,
                  label: t("New"),
                  title: t(
                    "New: from the llm_usage metering ledger, exact per call and including aborted runs; only covers data since it was enabled",
                  ),
                },
                {
                  value: "old" as const,
                  label: t("Old"),
                  title: t(
                    "Old: from activity stats (includes historical tasks); aborted runs are not counted and it cannot break down by model",
                  ),
                },
              ]}
            />
          </div>
        }
      >
        {(() => {
          // input already includes cache: uncached input + cache hits + output = total.
          const total = displayedTokens.input + displayedTokens.output;
          const parts = [
            { key: "input", label: t("Input (uncached)"), value: displayedTokens.input - displayedTokens.cacheRead },
            { key: "cacheRead", label: t("Cache hits"), value: displayedTokens.cacheRead },
            { key: "output", label: t("Output"), value: displayedTokens.output },
          ] as const;
          const hitPct =
            displayedTokens.input > 0 ? Math.round((displayedTokens.cacheRead / displayedTokens.input) * 100) : 0;
          return (
            <div className="grid grid-cols-1 gap-6 lg:grid-cols-[260px_1fr]">
              <div className="flex flex-col gap-4">
                <div>
                  <div className="text-xs text-muted-foreground">{t("All time (input+output)")}</div>
                  <div className="mt-1 text-3xl font-semibold tabular-nums tracking-tight">
                    {usageReady ? fmtTokens(total) : "—"}
                  </div>
                  <div className="mt-0.5 text-xs text-muted-foreground">
                    {t("{count} tasks", { count: displayedTokens.taskCount })}
                  </div>
                </div>
                <div className="flex h-2 overflow-hidden rounded-full bg-muted">
                  {parts.map((p) => (
                    <div
                      key={p.key}
                      className="h-full transition-[width] duration-500"
                      style={{ width: `${total > 0 ? (p.value / total) * 100 : 0}%`, background: dailyTrendConfig[p.key].color }}
                    />
                  ))}
                </div>
                <dl className="flex flex-col gap-2 text-xs">
                  {parts.map((p) => (
                    <div key={p.key} className="flex items-center gap-2">
                      <span className="size-2 rounded-full" style={{ background: dailyTrendConfig[p.key].color }} />
                      <dt className="flex-1 text-muted-foreground">{p.label}</dt>
                      <dd className="font-medium tabular-nums">{fmtTokens(p.value)}</dd>
                    </div>
                  ))}
                  <div className="mt-1 flex items-center gap-2 border-t pt-2.5">
                    <dt className="flex-1 text-muted-foreground">{t("Cache hit rate")}</dt>
                    <dd className={cn("font-semibold tabular-nums", hitPct > 50 ? "text-emerald-500" : "text-amber-500")}>
                      {hitPct}%
                    </dd>
                  </div>
                  {spend?.supported && (
                    <div className="flex items-center gap-2" title={t("Billed by the provider, not estimated")}>
                      <dt className="flex-1 text-muted-foreground">{t("Billed today · month")}</dt>
                      <dd className="font-semibold tabular-nums">
                        ${(spend.today ?? 0).toFixed(2)} · ${(spend.month ?? 0).toFixed(2)}
                      </dd>
                    </div>
                  )}
                </dl>
                {tokenTab === "all" && modelShare.length > 1 && (
                  <div className="flex flex-col gap-2 border-t pt-3">
                    <div className="text-[11px] font-medium text-muted-foreground">{t("By model")}</div>
                    {modelShare.map((m) => (
                      <div key={m.name} className="text-xs">
                        <div className="mb-1 flex items-center justify-between gap-2">
                          <span className="truncate">{m.name}</span>
                          <span className="shrink-0 tabular-nums text-muted-foreground">
                            {fmtTokens(m.total)} · {total > 0 ? Math.round((m.total / total) * 100) : 0}%
                          </span>
                        </div>
                        <div className="h-1.5 overflow-hidden rounded-full bg-muted">
                          <div
                            className="h-full rounded-full bg-foreground/70 transition-[width] duration-500"
                            style={{ width: `${total > 0 ? (m.total / total) * 100 : 0}%` }}
                          />
                        </div>
                      </div>
                    ))}
                  </div>
                )}
              </div>

              <div className="flex min-h-0 flex-col gap-3">
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <div className="flex flex-wrap items-center gap-3 text-[11px] text-muted-foreground">
                    <span className="text-sm font-semibold text-foreground tabular-nums">
                      {fmtTokens(rangeTotal)}
                      <span className="ml-1 text-[11px] font-normal text-muted-foreground">
                        {t("in the last {days} days", { days: tokenDays })}
                      </span>
                    </span>
                    {(["input", "output", "cacheRead"] as const).map((k) => (
                      <span key={k} className="flex items-center gap-1.5">
                        <span className="size-2 rounded-full" style={{ background: dailyTrendConfig[k].color }} />
                        {dailyTrendConfig[k].label}
                      </span>
                    ))}
                  </div>
                  <Segmented
                    value={tokenDays}
                    onChange={setTokenDays}
                    options={(
                      [
                        { days: 7, label: t("7d") },
                        { days: 30, label: t("30d") },
                        { days: 90, label: t("3mo") },
                        { days: 180, label: t("6mo") },
                        { days: 365, label: t("1y") },
                      ] as const
                    ).map(({ days, label }) => ({ value: days, label }))}
                  />
                </div>
                {rangeTotal === 0 ? (
                  <div className="flex min-h-[200px] flex-1 flex-col items-center justify-center gap-1 rounded-xl border border-dashed text-center">
                    <ZapIcon className="size-4 text-muted-foreground/60" />
                    <span className="text-xs text-muted-foreground">
                      {t("No usage in the last {days} days", { days: tokenDays })}
                    </span>
                  </div>
                ) : (
                  <ChartContainer config={dailyTrendConfig} className="h-[220px] w-full">
                    <BarChart data={dailyTokenData} margin={{ top: 4, right: 4, bottom: 0, left: 0 }} maxBarSize={tokenDays > 30 ? 10 : 28}>
                      <CartesianGrid vertical={false} strokeDasharray="3 3" />
                      <XAxis
                        dataKey="date"
                        tickLine={false}
                        axisLine={false}
                        tick={{ fontSize: 11 }}
                        tickMargin={8}
                        interval="preserveStartEnd"
                      />
                      <YAxis
                        tickFormatter={(v) => fmtTokens(Number(v))}
                        tickLine={false}
                        axisLine={false}
                        tick={{ fontSize: 11 }}
                        width={44}
                      />
                      <ChartTooltip
                        cursor={{ fill: "var(--muted)", opacity: 0.5 }}
                        content={
                          <ChartTooltipContent
                            indicator="dot"
                            formatter={(value, name) => (
                              <div className="flex w-full items-center justify-between gap-4">
                                <span>
                                  {(dailyTrendConfig as Record<string, { label: string }>)[String(name)]?.label ??
                                    String(name)}
                                </span>
                                <span className="font-mono font-semibold tabular-nums">{fmtTokens(Number(value))}</span>
                              </div>
                            )}
                          />
                        }
                      />
                      <Bar dataKey="input" stackId="1" fill="var(--color-input)" />
                      <Bar dataKey="output" stackId="1" fill="var(--color-output)" />
                      <Bar dataKey="cacheRead" stackId="1" fill="var(--color-cacheRead)" radius={[4, 4, 0, 0]} />
                    </BarChart>
                  </ChartContainer>
                )}
              </div>
            </div>
          );
        })()}
      </Panel>

      {/* ── Row 5: Assets | Traffic | System ── */}
      <div className="grid grid-cols-1 gap-4 lg:grid-cols-3">
        <Panel icon={NetworkIcon} title={t("Asset distribution")} meta={t("{count} nodes in total", { count: totalAssets })}>
          {assetByType.length === 0 ? (
            <Empty>{t("No asset data")}</Empty>
          ) : (
            <div className="flex flex-col gap-3">
              {assetByType.map(([type, count]) => (
                <div key={type} className="grid grid-cols-[6.5rem_1fr_2rem] items-center gap-3 text-xs">
                  <span className="truncate text-muted-foreground">{ASSET_TYPE_LABELS[type] ?? type}</span>
                  <div className="h-2 overflow-hidden rounded-full bg-muted">
                    <div
                      className={cn("h-full rounded-full transition-[width] duration-500", ASSET_COLORS[type] ?? "bg-slate-400")}
                      style={{ width: `${(count / assetMax) * 100}%` }}
                    />
                  </div>
                  <span className="text-right font-medium tabular-nums">{count}</span>
                </div>
              ))}
            </div>
          )}
        </Panel>

        <Panel icon={ActivityIcon} title={t("Traffic status codes")} meta={t("{count} requests", { count: traffic.length })}>
          {trafficByCodes.length === 0 ? (
            <Empty>{t("No traffic data")}</Empty>
          ) : (
            <>
              <div className="flex h-2.5 gap-0.5 overflow-hidden rounded-full">
                {trafficByCodes.map(({ code, n }) => (
                  <div
                    key={code}
                    className={cn("h-full first:rounded-l-full last:rounded-r-full", statusBg(code))}
                    style={{ width: `${(n / traffic.length) * 100}%` }}
                  />
                ))}
              </div>
              <div className="mt-3 grid grid-cols-4 gap-2">
                {trafficByCodes.map(({ code, n }) => (
                  <div key={code} className="rounded-lg bg-muted/50 px-2.5 py-2">
                    <div className={cn("font-mono text-[11px] font-medium", statusColor(code))}>{`${code / 100}xx`}</div>
                    <div className="text-sm font-semibold tabular-nums">{n}</div>
                  </div>
                ))}
              </div>
              <div className="mt-4 border-t pt-3">
                <div className="mb-2 text-[11px] font-medium text-muted-foreground">{t("Recent requests")}</div>
                <div className="flex flex-col gap-2">
                  {recentTraffic.map((e) => (
                    <div key={e.id} className="flex items-center gap-2 text-xs">
                      <span
                        className={cn(
                          "w-11 shrink-0 rounded-md py-px text-center font-mono text-[10px] font-medium",
                          e.method === "GET"
                            ? "bg-emerald-500/10 text-emerald-600 dark:text-emerald-400"
                            : "bg-blue-500/10 text-blue-600 dark:text-blue-400",
                        )}
                      >
                        {e.method}
                      </span>
                      <span className="min-w-0 flex-1 truncate text-muted-foreground" title={e.url}>
                        {e.host}
                        {e.url.replace(/^https?:\/\/[^/]+/, "")}
                      </span>
                      <span className={cn("shrink-0 font-mono text-[11px] font-medium", statusColor(e.status))}>
                        {e.status}
                      </span>
                    </div>
                  ))}
                </div>
              </div>
            </>
          )}
        </Panel>

        <Panel icon={ShieldCheckIcon} title={t("System status")}>
          <dl className="divide-y text-xs">
            <div className="flex items-center justify-between py-2.5 first:pt-0">
              <dt className="text-muted-foreground">{t("LLM config")}</dt>
              <dd className="flex items-center gap-1.5 font-medium">
                {!sources.stats ? (
                  "—"
                ) : (
                  <>
                    <span className={cn("size-1.5 rounded-full", stats?.llm_configured ? "bg-emerald-500" : "bg-red-500")} />
                    {stats?.llm_configured ? t("Configured") : t("Not configured")}
                  </>
                )}
              </dd>
            </div>
            <div className="flex items-center justify-between py-2.5">
              <dt className="text-muted-foreground">{t("Traffic capture")}</dt>
              <dd className="flex items-center gap-1.5 font-medium">
                {!sources.settings ? (
                  "—"
                ) : (
                  <>
                    {settings?.traffic_capture ? <LiveDot /> : <span className="size-1.5 rounded-full bg-muted-foreground/40" />}
                    {settings?.traffic_capture ? t("On") : t("Off")}
                  </>
                )}
              </dd>
            </div>
            {activeProfile && (
              <div className="flex items-center justify-between gap-3 py-2.5">
                <dt className="shrink-0 text-muted-foreground">{t("Active model")}</dt>
                <dd className="truncate font-mono text-[11px]">{activeProfile.model}</dd>
              </div>
            )}
          </dl>

          {pendingCount > 0 && (
            <div className="mt-4">
              <div className="mb-2 flex items-center gap-1.5 text-[11px] font-medium text-amber-600 dark:text-amber-400">
                <span className="size-1.5 animate-pulse rounded-full bg-amber-500" />
                {t("Pending approvals ({count})", { count: pendingCount })}
              </div>
              <div className="flex flex-col gap-1.5">
                {pending.slice(0, 3).map((p) => (
                  <Link
                    key={p.id}
                    href="/system/intercept/approvals"
                    className="group flex items-center justify-between rounded-lg border border-amber-500/25 bg-amber-500/5 px-3 py-2 transition-colors hover:bg-amber-500/10"
                  >
                    <div className="min-w-0">
                      <div className="font-mono text-xs font-medium">{p.tool_name}</div>
                      <div className="truncate text-[11px] text-muted-foreground">{p.agent_name}</div>
                    </div>
                    <ArrowUpRightIcon className="size-3.5 shrink-0 text-amber-500 transition-transform group-hover:-translate-y-0.5 group-hover:translate-x-0.5" />
                  </Link>
                ))}
                {pendingCount > 3 && (
                  <Link
                    href="/system/intercept/approvals"
                    className="pt-1 text-center text-[11px] text-muted-foreground hover:text-foreground"
                  >
                    {t("{count} more…", { count: pendingCount - 3 })}
                  </Link>
                )}
              </div>
            </div>
          )}

          {sources.approvals && pendingCount === 0 && (
            <div className="mt-4 flex items-center gap-2 rounded-lg bg-emerald-500/5 px-3 py-2.5 text-xs text-muted-foreground">
              <ShieldCheckIcon className="size-4 shrink-0 text-emerald-500" />
              {t("No pending interception approvals")}
            </div>
          )}
        </Panel>
      </div>
    </div>
  );
}

// One segment of the dashboard stat bar: label, big value, one-line detail.
function Stat({
  icon: Icon,
  label,
  value,
  suffix,
  children,
}: {
  icon: React.ComponentType<{ className?: string }>;
  label: string;
  value: React.ReactNode;
  suffix?: string;
  children?: React.ReactNode;
}) {
  return (
    <div className="min-w-0 border-border/60 px-5 py-4 lg:border-l lg:first:border-l-0">
      <div className="flex items-center gap-1.5 text-[11px] text-muted-foreground">
        <Icon className="size-3.5" />
        {label}
      </div>
      <div className="mt-1.5 flex items-baseline gap-1.5">
        <span className="text-2xl font-semibold tabular-nums leading-none">{value}</span>
        {suffix && <span className="text-xs text-muted-foreground tabular-nums">{suffix}</span>}
      </div>
      <div className="mt-2 flex min-w-0 items-center gap-x-2.5 overflow-hidden whitespace-nowrap text-[11px] text-muted-foreground">
        {children}
      </div>
    </div>
  );
}

const KIND_DOT: Record<string, string> = {
  tool_use: "bg-blue-500",
  tool_result: "bg-emerald-500",
  text: "bg-slate-400",
  thinking: "bg-violet-500",
  result: "bg-amber-500",
};

// Dashboard panel: one header style (icon, title, meta, link/actions) for every section.
function Panel({
  icon: Icon,
  title,
  meta,
  href,
  linkLabel,
  actions,
  flush = false,
  children,
}: {
  icon: React.ElementType;
  title: string;
  meta?: React.ReactNode;
  href?: string;
  linkLabel?: string;
  actions?: React.ReactNode;
  flush?: boolean;
  children: React.ReactNode;
}) {
  return (
    <Card className="gap-0 overflow-hidden py-0">
      <div className="flex flex-wrap items-center justify-between gap-x-3 gap-y-2 px-5 pt-4 pb-3">
        <div className="flex min-w-0 items-center gap-2">
          <Icon className="size-4 shrink-0 text-muted-foreground" />
          <h2 className="truncate text-sm font-semibold">{title}</h2>
          {meta && <span className="shrink-0 text-xs text-muted-foreground tabular-nums">· {meta}</span>}
        </div>
        {actions}
        {href && (
          <Link
            href={href}
            className="group flex items-center gap-0.5 text-xs text-muted-foreground transition-colors hover:text-foreground"
          >
            {linkLabel}
            <ArrowUpRightIcon className="size-3.5 transition-transform group-hover:-translate-y-0.5 group-hover:translate-x-0.5" />
          </Link>
        )}
      </div>
      <div className={flush ? "" : "px-5 pb-5"}>{children}</div>
    </Card>
  );
}

function Empty({ children }: { children: React.ReactNode }) {
  return <div className="py-8 text-center text-xs text-muted-foreground">{children}</div>;
}

// Compact segmented control shared by the dashboard's toggles.
function Segmented<T extends string | number | null>({
  value,
  onChange,
  options,
}: {
  value: T;
  onChange: (v: T) => void;
  options: { value: T; label: React.ReactNode; title?: string; dim?: boolean }[];
}) {
  return (
    <div className="inline-flex rounded-lg bg-muted/70 p-0.5">
      {options.map((o) => (
        <button
          type="button"
          key={String(o.value)}
          title={o.title}
          onClick={() => onChange(o.value)}
          aria-pressed={value === o.value}
          className={cn(
            "flex items-center gap-1.5 rounded-md px-2.5 py-1 text-[11px] font-medium transition-all duration-200",
            value === o.value ? "bg-background text-foreground shadow-sm" : "text-muted-foreground hover:text-foreground",
            o.dim && value !== o.value && "opacity-50",
          )}
        >
          {o.label}
        </button>
      ))}
    </div>
  );
}
