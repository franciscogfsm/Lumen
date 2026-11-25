"use client";

import * as React from "react";

import { CheckIcon, CopyIcon, FileTextIcon } from "lucide-react";
import type { Components } from "react-markdown";
import { toast } from "sonner";

import { Markdown } from "@/components/markdown";
import { Button } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import { t } from "@/i18n";
import { api } from "@/lib/api";
import { copyText, cn } from "@/lib/utils";

// "[High] Title" inside bold text becomes a colored severity pill followed by the title.
const SEVERITY = /^\[(critical|high|medium|low|info)\]\s*/i;
const severityPill: Record<string, string> = {
  critical: "bg-rose-600 text-white",
  high: "bg-red-500/12 text-red-700 dark:text-red-400",
  medium: "bg-amber-500/15 text-amber-700 dark:text-amber-400",
  low: "bg-slate-500/12 text-slate-700 dark:text-slate-300",
  info: "bg-blue-500/12 text-blue-700 dark:text-blue-400",
};

// Document typography for the report: a real title, quiet section labels, roomy body text.
const doc: Components = {
  h1: ({ node, ...p }) => (
    <h1 className="mb-6 border-b pb-4 font-semibold text-2xl tracking-tight" {...p} />
  ),
  h2: ({ node, ...p }) => (
    <h2 className="mt-9 mb-3 font-semibold text-muted-foreground text-xs uppercase tracking-[0.08em]" {...p} />
  ),
  h3: ({ node, ...p }) => <h3 className="mt-6 mb-2 font-semibold text-sm" {...p} />,
  h4: ({ node, ...p }) => <h4 className="mt-4 mb-1.5 font-medium text-sm" {...p} />,
  p: ({ node, ...p }) => <p className="text-[0.95rem] text-foreground/90 leading-7" {...p} />,
  ul: ({ node, ...p }) => <ul className="list-disc space-y-1.5 pl-5 marker:text-muted-foreground/60" {...p} />,
  ol: ({ node, ...p }) => (
    <ol className="list-decimal space-y-2.5 pl-5 marker:text-muted-foreground marker:text-sm" {...p} />
  ),
  li: ({ node, ...p }) => <li className="pl-1 text-[0.95rem] text-foreground/90 leading-7" {...p} />,
  blockquote: ({ node, ...p }) => (
    <blockquote
      className="mt-8 rounded-xl border bg-muted/40 px-4 py-3 text-muted-foreground text-sm [&_p]:text-sm [&_p]:text-muted-foreground"
      {...p}
    />
  ),
  a: ({ node, ...p }) => (
    <a
      className="underline decoration-border underline-offset-4 transition-colors hover:decoration-foreground"
      target="_blank"
      rel="noreferrer"
      {...p}
    />
  ),
  strong: ({ node, children, ...p }) => {
    const parts = React.Children.toArray(children);
    const head = parts[0];
    const m = typeof head === "string" ? SEVERITY.exec(head) : null;
    if (!m || typeof head !== "string") {
      return (
        <strong className="font-semibold text-foreground" {...p}>
          {children}
        </strong>
      );
    }
    const level = m[1].toLowerCase();
    return (
      <>
        <span
          className={cn(
            "mr-1.5 inline-flex -translate-y-px items-center rounded-full px-2 py-0.5 align-middle font-semibold text-[11px] leading-none",
            severityPill[level],
          )}
        >
          {m[1][0].toUpperCase() + m[1].slice(1).toLowerCase()}
        </span>
        <strong className="font-semibold text-foreground" {...p}>
          {head.slice(m[0].length)}
          {parts.slice(1)}
        </strong>
      </>
    );
  },
};

export function ReportTab({ taskId }: { taskId: string }) {
  const [report, setReport] = React.useState<string>("");
  const [loading, setLoading] = React.useState(true);
  const [copied, setCopied] = React.useState(false);

  React.useEffect(() => {
    let active = true;
    setLoading(true);
    api
      .report(taskId)
      .then((text) => {
        if (active) setReport(text);
      })
      .catch(() => {
        if (active) setReport("");
      })
      .finally(() => {
        if (active) setLoading(false);
      });
    return () => {
      active = false;
    };
  }, [taskId]);

  async function copy() {
    if (!report) return;
    const ok = await copyText(report);
    if (ok) {
      setCopied(true);
      toast.success(t("Markdown copied"));
      setTimeout(() => setCopied(false), 1500);
    } else {
      toast.error(t("Copy failed; please select the text and copy it manually"));
    }
  }

  return (
    <div className="mx-auto flex w-full max-w-3xl flex-col gap-3">
      <div className="flex items-center justify-between gap-2 px-1">
        <span className="flex items-center gap-2 font-medium text-muted-foreground text-xs">
          <FileTextIcon className="size-3.5" /> {t("Penetration test report (Markdown)")}
        </span>
        {report && (
          <Button size="sm" variant="ghost" className="rounded-full" onClick={copy}>
            {copied ? <CheckIcon /> : <CopyIcon />} {t("Copy")}
          </Button>
        )}
      </div>
      <article
        className="lumen-enter rounded-2xl border bg-card px-6 py-8 shadow-sm sm:px-12 sm:py-12"
        aria-busy={loading || undefined}
      >
        {loading ? (
          <div className="flex flex-col gap-3">
            <Skeleton className="h-7 w-2/3" />
            <Skeleton className="mt-4 h-3 w-24" />
            <Skeleton className="h-4 w-full" />
            <Skeleton className="h-4 w-5/6" />
            <Skeleton className="mt-4 h-3 w-24" />
            <Skeleton className="h-4 w-full" />
            <Skeleton className="h-4 w-4/6" />
          </div>
        ) : report ? (
          <Markdown text={report} overrides={doc} className="min-w-0 space-y-3 [&>*:first-child]:mt-0" />
        ) : (
          <div className="flex flex-col items-center justify-center gap-2 py-12 text-muted-foreground text-sm">
            <FileTextIcon className="size-8 opacity-40" />
            {t("No report yet")}
          </div>
        )}
      </article>
    </div>
  );
}
