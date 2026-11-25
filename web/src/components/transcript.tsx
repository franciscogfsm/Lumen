"use client";

import * as React from "react";
import {
  CheckIcon,
  ChevronDown,
  ChevronRight,
  CrosshairIcon,
  Flag,
  BrainIcon,
  MessageSquare,
  PaperclipIcon,
  ShieldAlertIcon,
  UserIcon,
  XIcon,
} from "lucide-react";
import { toast } from "sonner";
import { api } from "@/lib/api";
import { intlLocale, t } from "@/i18n";
import { Markdown } from "@/components/markdown";
import { AgentGlyph, TerminalGlyph, ToolkitGlyph } from "@/components/icons/glyphs";
import { CheckDraw, CrossDraw, SpinnerArc, ThinkingIndicator, useTypewriter } from "@/components/motion";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import { Collapsible, CollapsibleContent, CollapsibleTrigger } from "@/components/ui/collapsible";
import { ApprovalDetail } from "@/components/approval-records";
import { prettyJson, reportsBashExit127, unwrapUntrusted } from "@/lib/bash-exit-status";
import type { Activity, InterceptPending } from "@/lib/types";

// ---- per-agent lane color (planner + work#1/#2/#3 …) ---------------------------
const workerColors = [
  "bg-sky-600",
  "bg-violet-600",
  "bg-teal-600",
  "bg-pink-600",
  "bg-orange-600",
];
function workerColor(name: string): string {
  if (name === "planner") return "bg-amber-600"; // the intent generator, distinct
  if (name === "mainagent") return "bg-zinc-600"; // fixed: the chip text is always white
  const m = /#(\d+)/.exec(name);
  const i = m ? (parseInt(m[1], 10) - 1) % workerColors.length : 0;
  return workerColors[Math.max(0, i)];
}

const chip = (worker: string) =>
  "inline-flex h-4 shrink-0 items-center rounded px-1.5 text-[9px] font-medium leading-none text-white " +
  workerColor(worker);

// useInView latches true when the ref'd element first comes within `rootMargin` of
// the enclosing scroll viewport. Blocks that always show their full body (user
// bubbles, answers) use it to defer fetching that body until they're about to be
// seen — so opening a long thread doesn't fire a detail request for every off-
// screen step. Observes the ScrollArea viewport (falls back to eager load when
// IntersectionObserver is unavailable, e.g. SSR).
function useInView(rootMargin = "400px"): [React.RefObject<HTMLDivElement | null>, boolean] {
  const ref = React.useRef<HTMLDivElement | null>(null);
  const [inView, setInView] = React.useState(false);
  React.useEffect(() => {
    if (inView) return; // latch: once seen, stop observing
    const el = ref.current;
    if (!el) return;
    if (typeof IntersectionObserver === "undefined") {
      setInView(true);
      return;
    }
    const root = el.closest('[data-slot="scroll-area-viewport"]') as HTMLElement | null;
    const ob = new IntersectionObserver(
      (entries) => {
        if (entries.some((e) => e.isIntersecting)) setInView(true);
      },
      { root, rootMargin },
    );
    ob.observe(el);
    return () => ob.disconnect();
  }, [inView, rootMargin]);
  return [ref, inView];
}

// A tool group pairs a tool_use with its matching tool_result (by tool_use_id);
// a run of consecutive conversational steps (text/thinking/result) from the same
// agent is one "message".
type Group =
  | { type: "user"; key: number; step: Activity; intent?: boolean }
  | { type: "answer"; key: number; step: Activity }
  | { type: "round"; key: number; label: string }
  | { type: "tool"; key: number; worker: string; use?: Activity; result?: Activity }
  | { type: "msg"; key: number; worker: string; steps: Activity[] }
  | { type: "intercept"; key: number; step: Activity };

function groupSteps(steps: Activity[], chat: boolean): Group[] {
  const out: Group[] = [];
  const byToolId = new Map<string, Extract<Group, { type: "tool" }>>();
  for (const s of steps) {
    if (s.kind === "usage") continue; // live token-usage marker — not a rendered step
    if (s.kind === "round") {
      out.push({ type: "round", key: s.seq, label: s.summary || t("New round") }); // planner round boundary
      continue;
    }
    if (s.kind === "intercept_request") {
      out.push({ type: "intercept", key: s.seq, step: s });
      continue;
    }
    if (s.kind === "user" || s.kind === "intent") {
      // human turn OR the LLM-generated intent leading a worker session — both are
      // right-aligned bubbles; `intent` swaps the avatar to a non-human icon.
      out.push({ type: "user", key: s.seq, step: s, intent: s.kind === "intent" });
      continue;
    }
    // In a chat (main agent) the assistant's text/result IS the answer — render it
    // full (markdown), never collapsed. thinking still folds into a compact block.
    if (s.kind === "result" || (chat && s.kind === "text")) {
      out.push({ type: "answer", key: s.seq, step: s });
      continue;
    }
    if (s.kind === "tool_use") {
      const g: Extract<Group, { type: "tool" }> = { type: "tool", key: s.seq, worker: s.worker, use: s };
      if (s.tool_use_id) byToolId.set(s.tool_use_id, g);
      out.push(g);
      continue;
    }
    if (s.kind === "tool_result") {
      // bind to its tool_use by id (NOT adjacency — tools can run in parallel)
      const g = s.tool_use_id ? byToolId.get(s.tool_use_id) : undefined;
      if (g && !g.result) g.result = s;
      else out.push({ type: "tool", key: s.seq, worker: s.worker, result: s }); // orphan result
      continue;
    }
    const last = out[out.length - 1];
    if (last && last.type === "msg" && last.worker === s.worker) last.steps.push(s);
    else out.push({ type: "msg", key: s.seq, worker: s.worker, steps: [s] });
  }
  return out;
}

const kindLabel = (k: string) => (k === "thinking" ? t("Thinking") : k === "result" ? t("Summary") : t("Note"));

function ActivityTime({ ts }: { ts: string }) {
  const date = new Date(ts);
  if (!ts || Number.isNaN(date.getTime())) return null;
  return (
    <time
      dateTime={date.toISOString()}
      title={date.toLocaleString(intlLocale)}
      className="text-[10px] text-muted-foreground tabular-nums"
      suppressHydrationWarning
    >
      {date.toLocaleString(intlLocale, {
        month: "2-digit",
        day: "2-digit",
        hour: "2-digit",
        minute: "2-digit",
        hour12: false,
      })}
    </time>
  );
}

// toolInputText renders a tool_use input for display. For Bash it pulls the shell
// command out of the raw input JSON ({"command":…,"description":…}) so the UI shows
// the command itself instead of JSON; other tools fall back to the raw text.
function toolInputText(tool: string, raw: string): string {
  if (tool !== "Bash") return raw;
  // full input (expanded detail): parse and pull the command out.
  try {
    const o = JSON.parse(raw);
    if (o && typeof o.command === "string") return o.command;
  } catch {
    // collapsed-row summaries are truncated to ~200 chars by the backend, so the
    // JSON tail is cut off and JSON.parse fails — fall through and extract the
    // "command" field by hand, tolerating the missing closing quote.
  }
  const m = raw.match(/"command"\s*:\s*"((?:\\.|[^"\\])*)/);
  if (m) {
    try {
      // re-wrap the captured body and parse to unescape \n, \", \\, etc.
      return JSON.parse('"' + m[1] + '"');
    } catch {
      // truncated mid-escape — unescape the common sequences best-effort.
      return m[1].replace(/\\(["\\/nrt])/g, (_s, c) =>
        c === "n" ? "\n" : c === "r" ? "\r" : c === "t" ? "\t" : c,
      );
    }
  }
  return raw;
}

// InterceptCard renders an inline intercept_request approval card. The pending_id
// is extracted from the summary (format: "tool X requests approval (#N)") so buttons are
// available immediately without waiting for the detail load.
function InterceptCard({
  step,
  getDetail,
}: {
  step: Activity;
  getDetail: (seq: number) => Promise<string>;
}) {
  // extract pending_id from summary: "tool Bash requests approval (#42)"
  const pendingId = React.useMemo(() => {
    const m = /\(#(\d+)\)/.exec(step.summary);
    return m ? parseInt(m[1], 10) : null;
  }, [step.summary]);

  const toolName = React.useMemo(() => {
    const m = /tool\s+(\S+)\s+requests/.exec(step.summary);
    return m ? m[1] : step.summary;
  }, [step.summary]);

  const [detail, setDetail] = React.useState<Record<string, unknown> | null>(null);
  const [decided, setDecided] = React.useState<"allowed" | "denied" | "timeout" | null>(null);
  const [deciding, setDeciding] = React.useState(false);
  const [expanded, setExpanded] = React.useState(false);
  const [pending, setPending] = React.useState<InterceptPending | null>(null);
  const [statusError, setStatusError] = React.useState("");
  const [retry, setRetry] = React.useState(0);

  // Load persisted detail JSON + check the real current status from the backend
  // so that a page refresh shows the already-decided state instead of re-offering buttons.
  React.useEffect(() => {
    let live = true;
    getDetail(step.seq)
      .then((raw) => {
        if (!live || !raw) return;
        try { setDetail(JSON.parse(raw)); } catch { /* ignore */ }
      })
      .catch(() => {/* ignore */});
    return () => { live = false; };
  }, [step.seq, getDetail]);

  // biome-ignore lint/correctness/useExhaustiveDependencies: Retry explicitly reloads the same approval after a failed request.
  React.useEffect(() => {
    if (!pendingId) return;
    let live = true;
    api.interceptGetOne(pendingId)
      .then((p) => {
        if (!live) return;
        setPending(p);
        setStatusError("");
        if (p.status !== "pending") setDecided(p.status as "allowed" | "denied" | "timeout");
      })
      .catch((error) => { if (live) setStatusError((error as Error).message || t("Failed to load approval details")); });
    return () => { live = false; };
  }, [pendingId, retry]);

  async function decide(decision: "allowed" | "denied") {
    if (step.inherited || !pendingId || deciding) return;
    setDeciding(true);
    try {
      await api.interceptDecide(pendingId, decision);
      setDecided(decision);
      toast.success(decision === "allowed" ? t("Execution allowed") : t("Execution denied"));
    } catch (e) {
      toast.error((e as Error).message);
    } finally {
      setDeciding(false);
    }
  }

  const inputStr = detail?.input
    ? JSON.stringify(detail.input).slice(0, 200)
    : null;

  const row = pending ? { ...pending, status: decided || pending.status, conv_title: "", conv_agent_key: "", rule_name: "" } : null;

  return (
    <div className="my-2 rounded-lg border border-amber-400/50 bg-amber-50/40 dark:bg-amber-950/15 p-3 text-xs">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div className="flex items-start gap-2 min-w-0">
          <ShieldAlertIcon className="mt-0.5 h-3.5 w-3.5 shrink-0 text-amber-500" />
          <div className="min-w-0 space-y-0.5">
            <div className="flex items-center gap-1.5 font-medium">
              <span className="text-amber-700 dark:text-amber-400">{t("Approval request")}</span>
              <code className="rounded bg-amber-100 dark:bg-amber-900/50 px-1 font-mono text-amber-800 dark:text-amber-300">
                {toolName}
              </code>
              {pendingId && (
                <span className="text-muted-foreground">#{pendingId}</span>
              )}
            </div>
            {inputStr && (
              <p className="font-mono text-muted-foreground truncate">{inputStr}</p>
            )}
          </div>
        </div>

        {step.inherited ? (
          <Badge variant="outline">{t("History · Read-only")}</Badge>
        ) : decided ? (
          <span className={
            "shrink-0 rounded px-2 py-0.5 text-[11px] font-medium " +
            (decided === "allowed"
              ? "bg-emerald-100 text-emerald-700 dark:bg-emerald-900/40 dark:text-emerald-400"
              : decided === "timeout"
                ? "bg-zinc-100 text-zinc-600 dark:bg-zinc-800 dark:text-zinc-400"
                : "bg-red-100 text-red-700 dark:bg-red-900/40 dark:text-red-400")
          }>
            {decided === "allowed" ? t("Allowed") : decided === "timeout" ? t("Timed out") : t("Denied")}
          </span>
        ) : (
          <div className="flex shrink-0 gap-1.5">
            <Button
              size="sm"
              className="h-6 px-2 text-xs"
              disabled={deciding || !pendingId}
              onClick={() => decide("allowed")}
            >
              <CheckIcon className="h-3 w-3" />
              {t("Allow")}
            </Button>
            <Button
              size="sm"
              variant="destructive"
              className="h-6 px-2 text-xs"
              disabled={deciding || !pendingId}
              onClick={() => decide("denied")}
            >
              <XIcon className="h-3 w-3" />
              {t("Deny")}
            </Button>
          </div>
        )}
      </div>
      {pendingId ? (
        <Collapsible open={expanded} onOpenChange={setExpanded} className="mt-2 min-w-0">
          <CollapsibleTrigger asChild>
            <Button variant="ghost" size="sm" aria-label={expanded ? t("Collapse approval details") : t("Expand approval details")}
            >
              {expanded ? <ChevronDown data-icon="inline-start" /> : <ChevronRight data-icon="inline-start" />}
              {expanded ? t("Collapse approval details") : t("Expand approval details")}
            </Button>
          </CollapsibleTrigger>
          <CollapsibleContent>
            {expanded && row ? (
              <ApprovalDetail
                row={row}
                busy={deciding}
                decide={(_id, decision) => decide(decision)}
                revision={retry}
                readOnly={Boolean(step.inherited)}
                defaultExpanded
                onResolved={setDecided}
              />
            ) : statusError ? (
              <div className="flex flex-wrap items-center gap-2 p-3" role="alert">
                <span>{statusError}</span>
                <Button variant="outline" size="sm" onClick={() => setRetry((value) => value + 1)}>
                  {t("Retry details")}
                </Button>
              </div>
            ) : <p className="p-3 text-muted-foreground">{t("Loading approval details…")}</p>}
          </CollapsibleContent>
        </Collapsible>
      ) : null}
    </div>
  );
}

// ToolBlock renders ONE tool call: the command and its result bound into a single
// row (collapsed shows the command + a status/result preview; expand shows the
// full input AND output together). Lazy-loads both details on expand.
function ToolBlock({
  group,
  getDetail,
  showWorker,
  focused = false,
}: {
  group: Extract<Group, { type: "tool" }>;
  getDetail: (seq: number) => Promise<string>;
  showWorker?: boolean;
  focused?: boolean;
}) {
  const [open, setOpen] = React.useState(focused);
  // hover/focus starts the fetch so the detail is usually ready before the click
  const [primed, setPrimed] = React.useState(false);
  const targetRef = React.useRef<HTMLElement>(null);
  const [detail, setDetail] = React.useState<{
    sections: { label: string; text: string; error: boolean }[];
    bashExit127: boolean;
  } | null>(null);
  // what we last loaded, keyed by the underlying step seqs. When the tool result
  // arrives after we expanded mid-run (command only), this key changes and the
  // effect below re-fetches — so the output shows up instead of being cached out.
  const loadedKey = React.useRef<string | null>(null);
  const { use, result } = group;
  const rawToolName = use?.tool || result?.tool || "";
  const toolName = rawToolName || "Tool";
  const ToolIcon = toolName.toLowerCase() === "bash" ? TerminalGlyph : ToolkitGlyph;
  const running = !result;
  const ok = !!result && !result.is_error;
  const statusTone = running || ok ? "text-muted-foreground" : "text-red-600 dark:text-red-400";
  const rawCmd =
    use && use.summary.startsWith(toolName) ? use.summary.slice(toolName.length).trimStart() : (use?.summary ?? "");
  const cmd = toolInputText(toolName, rawCmd);
  // status only — the full result lives behind the expand ([Output]), not previewed inline
  const statusText = running ? (
    <span className="lumen-shimmer">{t("Running…")}</span>
  ) : ok ? (
    <>
      <CheckDraw />
      <span className="sr-only">✓</span>
    </>
  ) : (
    <span className="inline-flex items-center gap-1">
      <CrossDraw />
      {t("Failed")}
    </span>
  );

  // key over the seqs we'd load; changes when the result (or command) arrives.
  const detailKey = `${use?.seq ?? ""}:${result?.seq ?? ""}`;
  React.useEffect(() => {
    if (!(open || primed) || loadedKey.current === detailKey) return;
    let live = true;
    const segs: { label: string; seq: number; command: boolean }[] = [];
    if (use) segs.push({ label: t("Command"), seq: use.seq, command: true });
    if (result) segs.push({ label: t("Output"), seq: result.seq, command: false });
    void Promise.all(
      segs.map((x) =>
        getDetail(x.seq)
          .then((d) => d || t("(empty)"))
          .catch(() => t("(failed to load)")),
      ),
    ).then((parts) => {
      if (!live) return;
      const resultText = result ? parts[parts.length - 1] : undefined;
      setDetail({
        sections: segs.map((x, i) => ({
          label: x.label,
          ...formatToolSection(x.command, x.command ? toolInputText(toolName, parts[i]) : parts[i]),
          error: !x.command && !!result?.is_error,
        })),
        bashExit127:
          toolName === "Bash" &&
          result?.is_error === true &&
          resultText !== undefined &&
          reportsBashExit127(resultText),
      });
      loadedKey.current = detailKey;
    });
    return () => {
      live = false;
    };
  }, [open, primed, detailKey, use, result, getDetail, toolName]);

  const scrolledRef = React.useRef(false);
  React.useEffect(() => {
    scrolledRef.current = false;
    if (focused) setOpen(true);
  }, [focused]);
  React.useEffect(() => {
    if (!focused || !open || detail === null || scrolledRef.current) return;
    const el = targetRef.current;
    const viewport = el?.closest('[data-slot="scroll-area-viewport"]');
    if (!el || !viewport) return;
    scrolledRef.current = true;
    const center = () => {
      const rect = el.getBoundingClientRect();
      const bounds = viewport.getBoundingClientRect();
      viewport.scrollTop += rect.top + rect.height / 2 - bounds.top - bounds.height / 2;
    };
    // User bubbles load their full text lazily. Allow their initial layout to
    // settle, but stop anchoring immediately if the user interacts or after 2s.
    const observer = new ResizeObserver(center);
    observer.observe(el.parentElement ?? el);
    observer.observe(viewport);
    const stop = () => observer.disconnect();
    viewport.addEventListener("wheel", stop, { passive: true, once: true });
    viewport.addEventListener("touchstart", stop, { passive: true, once: true });
    viewport.addEventListener("pointerdown", stop, { once: true });
    const frame = requestAnimationFrame(center);
    const timer = setTimeout(stop, 2000);
    return () => {
      cancelAnimationFrame(frame);
      clearTimeout(timer);
      stop();
      viewport.removeEventListener("wheel", stop);
      viewport.removeEventListener("touchstart", stop);
      viewport.removeEventListener("pointerdown", stop);
    };
  }, [focused, open, detail]);

  function toggle() {
    setOpen((o) => !o);
  }

  return (
    <section
      ref={targetRef}
      data-tool-row
      aria-label={focused ? t("Focused tool call #{seq}", { seq: use?.seq ?? "" }) : undefined}
      className={
        "lumen-enter " + (focused ? "rounded-lg border-2 border-primary bg-primary/5 p-3 text-xs" : "text-xs")
      }
    >
      <button
        type="button"
        onClick={toggle}
        onPointerEnter={() => setPrimed(true)}
        onFocus={() => setPrimed(true)}
        aria-expanded={open}
        className="group/row flex w-full items-center gap-2 rounded-md px-1 py-1 text-left transition-colors duration-200 hover:bg-muted/50"
      >
        <span className="flex text-muted-foreground">
          <ChevronRight className={"size-3 transition-transform duration-300 " + (open ? "rotate-90" : "")} />
        </span>
        <span data-tool-icon className="relative grid size-3.5 shrink-0 place-items-center">
          <ToolIcon
            className={
              "size-3.5 transition-[color,transform] duration-300 " +
              (running ? "scale-[0.72] text-foreground" : statusTone)
            }
          />
          {running && <SpinnerArc className="absolute -inset-[3px] size-[calc(100%+6px)] text-foreground/70" />}
        </span>
        {showWorker && <span className={chip(group.worker)}>{group.worker}</span>}
        <span className="shrink-0 font-medium text-foreground/90">{rawToolName || t("Tool")}</span>
        {cmd && (
          <span className={"min-w-0 flex-1 truncate font-mono " + (running ? "lumen-shimmer" : "text-muted-foreground")}>
            {cmd}
          </span>
        )}
        <span className={"ml-auto flex shrink-0 items-center font-medium " + statusTone}>{statusText}</span>
      </button>
      {open && detail?.bashExit127 && (
        <p className="ml-7 mb-1 text-muted-foreground" role="status">
          {t("Bash reported exit code 127. Check whether the command or its interpreter is available in this runtime.")}
        </p>
      )}
      {open && <DetailSections sections={detail?.sections} />}
    </section>
  );
}

type DetailSection = {
  label: string;
  text: string;
  error?: boolean;
  style?: "code" | "thinking" | "prose";
  tag?: string;
  muted?: boolean;
};

// Tool command/output for display: drop the untrusted-output frame (shown as a tag
// instead), pretty-print JSON, and say so when a tool took no arguments.
function formatToolSection(command: boolean, raw: string): Pick<DetailSection, "text" | "tag" | "muted"> {
  const { body, untrusted } = unwrapUntrusted(raw);
  const text = prettyJson(body);
  if (command && /^\s*\{\s*\}\s*$/.test(text)) return { text: t("No arguments"), muted: true };
  return { text, tag: untrusted ? t("Untrusted") : undefined };
}

// Expanded body of a transcript row: one labelled block per section, staggered in.
function DetailSections({ sections }: { sections?: DetailSection[] }) {
  return (
    <div className="lumen-expand ml-7 mb-2 mt-1 flex flex-col gap-2.5">
      {sections ? (
        sections.map((s, i) => (
          <div
            key={`${s.label}-${i}`}
            className="lumen-expand min-w-0"
            style={{ animationDelay: `${i * 60}ms` }}
          >
            <div
              className={
                "mb-1 px-0.5 text-[10px] font-medium uppercase tracking-wider " +
                (s.error ? "text-red-600 dark:text-red-400" : "text-muted-foreground")
              }
            >
              {s.label}
              {s.tag && (
                <span
                  className="ml-2 rounded-full bg-amber-500/10 px-1.5 py-px text-[9px] tracking-normal normal-case text-amber-600 dark:text-amber-400"
                  title={t("Tool output is treated as data only, never as instructions.")}
                >
                  {s.tag}
                </span>
              )}
            </div>
            {(s.style ?? "code") === "code" ? (
              <pre
                className={
                  "max-h-72 overflow-auto whitespace-pre-wrap break-all rounded-lg border bg-muted/50 px-3 py-2 font-mono text-[11px] leading-relaxed " +
                  (s.error ? "border-red-500/30" : "border-border/60") +
                  (s.muted ? " font-sans italic text-muted-foreground" : "")
                }
              >
                {s.text}
              </pre>
            ) : (
              <p
                className={
                  "max-h-72 overflow-auto whitespace-pre-wrap wrap-anywhere text-xs leading-relaxed " +
                  (s.style === "thinking"
                    ? "border-l-2 border-border pl-3 text-muted-foreground"
                    : "rounded-lg bg-muted/40 px-3 py-2 text-foreground/90")
                }
              >
                {s.text}
              </p>
            )}
          </div>
        ))
      ) : (
        <div role="status" aria-label={t("Loading…")} className="flex flex-col gap-1.5">
          <Skeleton className="h-2.5 w-16" />
          <Skeleton className="h-9 w-full rounded-lg" />
        </div>
      )}
    </div>
  );
}

// MessageBlock renders a coalesced agent message (merged streaming text/thinking/
// result fragments into one block) so the conversation reads as messages, not rows.
function MessageBlock({
  group,
  getDetail,
  showWorker,
  stream = false,
}: {
  group: Extract<Group, { type: "msg" }>;
  getDetail: (seq: number) => Promise<string>;
  showWorker?: boolean;
  stream?: boolean;
}) {
  const [open, setOpen] = React.useState(false);
  const [primed, setPrimed] = React.useState(false);
  const [detail, setDetail] = React.useState<DetailSection[] | null>(null);
  // like ToolBlock: keyed by the group's step seqs so streamed steps arriving
  // after an early expand re-fetch instead of being cached out.
  const loadedKey = React.useRef<string | null>(null);
  const speak = group.steps.filter((s) => s.kind !== "thinking");
  const hasThinking = group.steps.some((s) => s.kind === "thinking");
  const isError = group.steps.some((s) => s.is_error);
  const body = (speak.length ? speak : group.steps).map((s) => s.summary).join("  ") || "…";
  const { shown: bodyShown, typing } = useTypewriter(body, stream);
  // a row that is only reasoning reads as a quiet "Thinking" line, not as a message
  const thinkingOnly = speak.length === 0 && hasThinking;
  const Icon = isError ? Flag : thinkingOnly ? BrainIcon : MessageSquare;
  const tone = isError ? "text-red-600 dark:text-red-400" : thinkingOnly ? "text-muted-foreground" : "text-foreground";

  const detailKey = group.steps.map((s) => s.seq).join(",");
  React.useEffect(() => {
    if (!(open || primed) || loadedKey.current === detailKey) return;
    let live = true;
    void Promise.all(
      group.steps.map((s) =>
        getDetail(s.seq)
          .then((d) => d || s.summary)
          .catch(() => s.summary),
      ),
    ).then((parts) => {
      if (!live) return;
      setDetail(
        group.steps.map((s, i) => ({
          label: kindLabel(s.kind),
          text: parts[i],
          error: s.is_error,
          style: s.kind === "thinking" ? "thinking" : "prose",
        })),
      );
      loadedKey.current = detailKey;
    });
    return () => {
      live = false;
    };
  }, [open, primed, detailKey, group.steps, getDetail]);

  function toggle() {
    setOpen((o) => !o);
  }

  return (
    <div className="lumen-enter text-xs">
      <button
        type="button"
        onClick={toggle}
        onPointerEnter={() => setPrimed(true)}
        onFocus={() => setPrimed(true)}
        aria-expanded={open}
        className="flex w-full items-center gap-2 rounded-md px-1 py-1 text-left transition-colors duration-200 hover:bg-muted/50"
      >
        <span className="flex text-muted-foreground">
          <ChevronRight className={"size-3 transition-transform duration-300 " + (open ? "rotate-90" : "")} />
        </span>
        <Icon className={"size-3.5 shrink-0 " + tone} />
        {showWorker && <span className={chip(group.worker)}>{group.worker}</span>}
        <span className={"min-w-0 flex-1 truncate " + tone + (typing ? " lumen-streaming-inline" : "")}>
          {thinkingOnly && <span className="mr-1.5 font-medium text-foreground/70">{t("Thinking")}</span>}
          {!(thinkingOnly && open) && bodyShown}
          {hasThinking && !thinkingOnly && (
            <span className="ml-1 text-[10px] text-muted-foreground">· {t("includes thinking")}</span>
          )}
        </span>
      </button>
      {open && <DetailSections sections={detail ?? undefined} />}
    </div>
  );
}

// UserRow renders a right-aligned chat bubble: either a human turn (the message you
// sent the main agent) or, in a worker session, the LLM-generated intent that leads
// it (intent=true) — same bubble, but a target icon instead of the human avatar.
// summary is a truncated first line, so the full message is pulled from the detail
// and shown in full (bubble is whitespace-pre-wrap, so long/multi-line text wraps).
// fmtBytes renders a human file size for attachment chips.
function fmtBytes(n: number): string {
  if (n >= 1 << 20) return `${(n / (1 << 20)).toFixed(1)} MB`;
  if (n >= 1 << 10) return `${(n / (1 << 10)).toFixed(1)} KB`;
  return `${n} B`;
}

type MsgAttachment = { name: string; path: string; size: number };

// parseUserBody splits a user turn's body into text + attachments. The backend stores
// Detail as JSON {text, attachments} when files were uploaded, else plain text — so we
// parse defensively and fall back to treating the whole body as text. An ask_operator
// request that names hosts outside the task goal also carries target_derived_hosts (F12).
function parseUserBody(body: string): { text: string; attachments: MsgAttachment[]; targetDerivedHosts?: string[] } {
  if (body.startsWith("{")) {
    try {
      const p = JSON.parse(body);
      if (p && Array.isArray(p.attachments)) {
        const hosts = Array.isArray(p.target_derived_hosts) ? (p.target_derived_hosts as string[]) : undefined;
        return { text: typeof p.text === "string" ? p.text : "", attachments: p.attachments, targetDerivedHosts: hosts };
      }
    } catch {
      /* plain text that merely starts with "{" */
    }
  }
  return { text: body, attachments: [] };
}

function UserRow({ step, intent, getDetail }: { step: Activity; intent?: boolean; getDetail: (seq: number) => Promise<string> }) {
  const Icon = intent ? CrosshairIcon : UserIcon;
  const [ref, inView] = useInView();
  // Optimistic echoes carry their detail inline; persisted rows lazy-load it on scroll.
  const inline = step.detail && step.detail.length > 0 ? step.detail : null;
  const [full, setFull] = React.useState<string | null>(inline);
  React.useEffect(() => {
    if (inline) return; // already have the body (optimistic echo)
    if (!inView) return; // fetch the full message only when the bubble nears view
    let live = true;
    getDetail(step.seq)
      .then((d) => {
        if (live) setFull(d || step.summary);
      })
      .catch(() => {
        if (live) setFull(step.summary);
      });
    return () => {
      live = false;
    };
  }, [inView, step.seq, getDetail, step.summary, inline]);
  const { text, attachments, targetDerivedHosts } = parseUserBody(full ?? step.summary);
  return (
    <div ref={ref} className="group/msg lumen-enter mt-4 mb-2 flex min-w-0 justify-end gap-2">
      <div className="flex min-w-0 max-w-[80%] flex-col items-end gap-1.5">
        {targetDerivedHosts && targetDerivedHosts.length > 0 && (
          <span
            className="rounded-md border border-amber-500/50 bg-amber-500/10 px-2 py-0.5 text-amber-700 text-xs [overflow-wrap:anywhere] dark:text-amber-400"
            title={t("This request names hosts that are not in the task goal; they may come from target content.")}
          >
            {t("Contains target-derived text: {hosts}", { hosts: targetDerivedHosts.join(", ") })}
          </span>
        )}
        {attachments.length > 0 && (
          <div className="flex min-w-0 max-w-full flex-wrap justify-end gap-1.5">
            {attachments.map((a) => (
              <div
                key={a.path}
                className="flex min-w-0 max-w-full items-center gap-1.5 rounded-md border bg-card px-2 py-1 text-xs shadow-sm"
                title={a.path}
              >
                <PaperclipIcon className="size-3 shrink-0 text-primary" />
                <span className="max-w-[180px] truncate font-medium">{a.name}</span>
                <span className="shrink-0 text-muted-foreground">{fmtBytes(a.size)}</span>
              </div>
            ))}
          </div>
        )}
        {text && (
          <div className="lumen-user-bubble min-w-0 max-w-full whitespace-pre-wrap rounded-2xl rounded-br-md bg-primary px-3.5 py-2 text-sm leading-relaxed text-primary-foreground [overflow-wrap:anywhere]">
            {text}
          </div>
        )}
        <span className="opacity-0 transition-opacity duration-200 group-hover/msg:opacity-100 group-focus-within/msg:opacity-100">
          <ActivityTime ts={step.ts} />
        </span>
      </div>
      {intent && (
        <div className="mt-1 flex size-6 shrink-0 items-center justify-center rounded-full border bg-card">
          <Icon className="size-3.5 text-muted-foreground" />
        </div>
      )}
    </div>
  );
}

// AnswerBlock renders the agent's FINAL answer (kind="result") in full — never
// collapsed. The summary is a truncated first line, so the full text is pulled
// from the detail and shown inline.
function AnswerBlock({
  step,
  getDetail,
  stream = false,
}: {
  step: Activity;
  getDetail: (seq: number) => Promise<string>;
  stream?: boolean;
}) {
  const [ref, inView] = useInView();
  const [full, setFull] = React.useState<string | null>(null);
  React.useEffect(() => {
    if (!inView) return; // fetch the full answer only when it nears view
    let live = true;
    getDetail(step.seq)
      .then((d) => {
        if (live) setFull(d || step.summary);
      })
      .catch(() => {
        if (live) setFull(step.summary);
      });
    return () => {
      live = false;
    };
  }, [inView, step.seq, getDetail, step.summary]);
  const { shown, typing } = useTypewriter(full ?? step.summary, stream && !step.is_error);
  return (
    <div ref={ref} className="group/msg lumen-enter mt-2 mb-3 flex min-w-0 gap-3">
      <div className="mt-0.5 flex size-6 shrink-0 items-center justify-center rounded-full border bg-card shadow-xs">
        <AgentGlyph className="size-3.5" />
      </div>
      <div className="flex min-w-0 flex-1 flex-col gap-1">
        <div
          className={
            "min-w-0 break-words leading-relaxed " +
            (step.is_error
              ? "rounded-xl border border-red-500/20 bg-red-500/5 px-3 py-2 text-sm text-red-600 dark:text-red-400"
              : "") +
            (typing ? " lumen-streaming" : "")
          }
          aria-busy={typing || undefined}
        >
          {step.is_error ? (
            <span className="whitespace-pre-wrap">{full ?? step.summary}</span>
          ) : (
            <Markdown text={shown} />
          )}
        </div>
        <span className="opacity-0 transition-opacity duration-200 group-hover/msg:opacity-100 group-focus-within/msg:opacity-100">
          <ActivityTime ts={step.ts} />
        </span>
      </div>
    </div>
  );
}

// ExecView renders an agent execution replay (planner / worker / main agent) in
// the compact, grouped, expand-to-detail format — thinking, tool calls/results,
// and (for the main agent) the human turns. Worker lane chips show only when the
// view actually mixes agents.
function ExecView({
  activity,
  taskId,
  chat,
  fetchDetail,
  focusedSeq,
}: {
  activity: Activity[];
  taskId?: string;
  chat?: boolean;
  fetchDetail?: (seq: number) => Promise<string>;
  focusedSeq?: number;
}) {
  const showWorker = new Set(activity.map((a) => a.worker)).size > 1;
  // Steps present when this view (or a newly opened conversation) first rendered are history;
  // only steps that arrive afterwards get the typing reveal. Not gated on `live`: the final
  // reply usually lands in the same poll that ends the run.
  const first = activity[0]?.seq;
  const [baseline, setBaseline] = React.useState<{ first?: number; seqs: Set<number> }>({ seqs: new Set() });
  if (baseline.first !== first) setBaseline({ first, seqs: new Set(activity.map((a) => a.seq)) });
  const fresh = (seq: number) => baseline.first === first && !baseline.seqs.has(seq);
  // default detail fetcher: the task-scoped activity endpoint. The chat page passes
  // its own (conversation-scoped) fetcher instead.
  const getDetail = React.useCallback(
    (seq: number) => (fetchDetail ? fetchDetail(seq) : api.activityDetail(seq, taskId).then((r) => r.detail ?? "")),
    [fetchDetail, taskId],
  );
  return (
    <div className="flex flex-col">
      {groupSteps(activity, !!chat).map((g) =>
        g.type === "round" ? (
          <div key={"r" + g.key} className="my-2 flex items-center gap-2 text-[10px] font-medium text-muted-foreground">
            <span className="h-px flex-1 bg-border" />
            {g.label}
            <span className="h-px flex-1 bg-border" />
          </div>
        ) : g.type === "user" ? (
          <UserRow key={"u" + g.key} step={g.step} intent={g.intent} getDetail={getDetail} />
        ) : g.type === "answer" ? (
          <AnswerBlock key={"a" + g.key} step={g.step} getDetail={getDetail} stream={fresh(g.step.seq)} />
        ) : g.type === "tool" ? (
          <ToolBlock
            key={"t" + g.key}
            group={g}
            getDetail={getDetail}
            showWorker={showWorker}
            focused={focusedSeq != null && g.use?.seq === focusedSeq}
          />
        ) : g.type === "intercept" ? (
          <InterceptCard key={"ic" + g.key} step={g.step} getDetail={getDetail} />
        ) : (
          <MessageBlock
            key={"m" + g.key}
            group={g}
            getDetail={getDetail}
            showWorker={showWorker}
            stream={fresh(g.key)}
          />
        ),
      )}
    </div>
  );
}

// Transcript renders a session's activity as a compact grouped execution replay:
// human turns, thinking, tool calls (command+result paired), and messages — for
// the main agent (interactive) and worker/planner (read-only) alike.
export function Transcript({
  activity,
  live,
  taskId,
  chat,
  fetchDetail,
  focusedSeq,
}: {
  activity: Activity[];
  live?: boolean;
  taskId?: string;
  chat?: boolean;
  fetchDetail?: (seq: number) => Promise<string>;
  focusedSeq?: number;
}) {
  const transcriptRef = React.useRef<HTMLDivElement>(null);
  const [focusPadding, setFocusPadding] = React.useState(0);
  React.useLayoutEffect(() => {
    if (focusedSeq == null) { setFocusPadding(0); return; }
    const viewport = transcriptRef.current?.closest('[data-slot="scroll-area-viewport"]');
    if (!viewport) return;
    const measure = () => setFocusPadding(viewport.clientHeight / 2);
    measure();
    const observer = new ResizeObserver(measure);
    observer.observe(viewport);
    return () => observer.disconnect();
  }, [focusedSeq]);
  return (
    <div ref={transcriptRef} className="flex flex-col gap-1" style={focusPadding ? { paddingBlock: focusPadding } : undefined}>
      <ExecView activity={activity} taskId={taskId} chat={chat} fetchDetail={fetchDetail} focusedSeq={focusedSeq} />
      {live && (
        <ThinkingIndicator label={`${t("Thinking")}…`} className="pl-2 pt-1" />
      )}
    </div>
  );
}
