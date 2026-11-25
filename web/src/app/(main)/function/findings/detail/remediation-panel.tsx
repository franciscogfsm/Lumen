"use client";

import { useCallback, useEffect, useRef, useState, type FormEvent } from "react";
import { ClipboardCheckIcon, DownloadIcon, RotateCwIcon } from "lucide-react";

import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Textarea } from "@/components/ui/textarea";
import { intlLocale, t } from "@/i18n";
import { api, ApiError } from "@/lib/api";
import { statusMeta } from "@/lib/status";
import type { Finding, FindingRemediation, RemediationEvidence, RemediationStage } from "@/lib/types";

const STAGES: Record<RemediationStage, () => string> = {
  open: () => t("Open"),
  in_progress: () => t("In progress"),
  ready_for_review: () => t("Ready for review"),
  closed: () => t("Closed"),
};

function compareEvidence(before: RemediationEvidence[], after: RemediationEvidence[]) {
  const previous = new Map(before.map((ref) => [ref.id, ref]));
  const current = new Map(after.map((ref) => [ref.id, ref]));
  const added = after.filter((ref) => !previous.has(ref.id));
  const removed = before.filter((ref) => !current.has(ref.id));
  const changed = after.filter((ref) => {
    const old = previous.get(ref.id);
    return old && (
      old.snapshot_id !== ref.snapshot_id || old.role !== ref.role ||
      old.note_version !== ref.note_version || old.position !== ref.position
    );
  });
  return { added, removed, changed };
}

function downloadHandoff(finding: Finding, id: string, data: FindingRemediation) {
  const latest = data.history.at(-1);
  const title = finding.name || finding.vulnclass || t("Findings");
  const status = latest ? STAGES[latest.stage]() : t("Open");
  const lines = [
    `${title} (#${id})`,
    `${t("Severity")}: ${statusMeta("severity", finding.severity).label}`,
    `${t("Triage status")}: ${statusMeta("finding", finding.status).label}`,
    `${t("Remediation stage")}: ${status}`,
    `${t("Remediation owner")}: ${latest?.owner ?? "—"}`,
    t("Evidence version {version}", { version: data.version }),
  ];
  if (latest && latest.version !== data.version) lines.push(t("Evidence changed after the last checkpoint."));
  if (finding.report_stale) lines.push(t("Traffic evidence has changed; the detailed report is pending an update."));
  if (finding.summary.trim()) lines.push("", t("Summary"), finding.summary.trim());
  lines.push("", t("Evidence references"));
  for (const ref of data.evidence) lines.push(`- #${ref.id} • ${ref.role} • ${ref.snapshot_id}`);
  if (data.evidence.length === 0) lines.push(t("No linked evidence."));
  lines.push("", t("Remediation history"));
  for (const entry of data.history) {
    lines.push(
      `${new Date(entry.saved_at).toLocaleString(intlLocale)} • ${STAGES[entry.stage]()} • ${entry.owner}`,
      t("Evidence version {version}", { version: entry.version }),
      ...entry.evidence.map((ref) => `- #${ref.id} • ${ref.role} • ${ref.snapshot_id}`),
      entry.note,
      "",
    );
  }
  const url = URL.createObjectURL(new Blob([lines.join("\n")], { type: "text/plain;charset=utf-8" }));
  const link = document.createElement("a");
  link.href = url;
  link.download = `finding-${id}-remediation.txt`;
  document.body.append(link);
  link.click();
  link.remove();
  window.setTimeout(() => URL.revokeObjectURL(url), 1000);
}

const selectClass = "h-9 w-full min-w-0 rounded-md border bg-background px-2 text-sm focus-visible:outline-2 focus-visible:outline-ring";

export function RemediationPanel({
  finding,
  id,
  contextTask,
}: {
  finding: Finding;
  id: string;
  contextTask?: string;
}) {
  const [data, setData] = useState<FindingRemediation | null>(null);
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const [loadError, setLoadError] = useState(false);
  const [saveError, setSaveError] = useState("");
  const [editing, setEditing] = useState(false);
  const [owner, setOwner] = useState("");
  const [note, setNote] = useState("");
  const [stage, setStage] = useState<RemediationStage>("open");
  const [baselineIndex, setBaselineIndex] = useState<number | null>(null);
  const request = useRef(0);
  const evidenceVersion = finding.evidence_version ?? 0;

  const load = useCallback(async () => {
    const version = ++request.current;
    setLoading(true);
    try {
      const result = await api.findingRemediation(id, contextTask);
      if (version !== request.current) return;
      setData(result);
      setLoadError(false);
    } catch {
      if (version === request.current) setLoadError(true);
    } finally {
      if (version === request.current) setLoading(false);
    }
  }, [contextTask, id]);

  useEffect(() => {
    void evidenceVersion;
    void load();
    return () => { request.current++; };
  }, [evidenceVersion, load]);

  const latest = data?.history.at(-1);
  const stale = !!(data && latest && latest.version !== data.version);
  const canClose = latest?.stage === "ready_for_review" && !stale;
  const baseline = data?.history[baselineIndex ?? Math.max(0, data.history.length - 1)];
  const difference = baseline && data ? compareEvidence(baseline.evidence, data.evidence) : null;

  function startEditing() {
    setOwner(latest?.owner ?? "");
    setNote("");
    setStage(canClose ? "closed" : !latest || latest.stage === "closed" ? "open" : latest.stage);
    setSaveError("");
    setEditing(true);
  }

  async function save(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!data || saving || loading || loadError || !owner.trim() || !note.trim()) return;
    setSaving(true);
    setSaveError("");
    try {
      const next = await api.appendFindingRemediation(id, {
        stage, owner: owner.trim(), note: note.trim(), version: data.version, revision: data.history.length,
      }, contextTask);
      request.current++;
      setLoading(false);
      setData(next);
      setEditing(false);
      setBaselineIndex(null);
    } catch (error) {
      setSaveError(error instanceof ApiError && error.status === 409
        ? t("The finding changed. Check the latest evidence and try again.")
        : t("Could not save the checkpoint."));
      if (error instanceof ApiError && error.status === 409) await load();
    } finally {
      setSaving(false);
    }
  }

  return (
    <Card className="gap-4 overflow-hidden py-0">
      <CardHeader className="flex flex-wrap items-center justify-between gap-3 border-b bg-primary/5 py-4">
        <CardTitle className="flex items-center gap-2 text-base">
          <ClipboardCheckIcon className="size-5 text-primary" aria-hidden="true" />
          {t("Remediation review")}
        </CardTitle>
        <div className="flex flex-wrap gap-2">
          <Button size="sm" variant="ghost" disabled={loading || saving} onClick={() => void load()} aria-label={t("Refresh")}>
            <RotateCwIcon />
          </Button>
          <Button size="sm" variant="outline" disabled={!data || loading || loadError || saving} onClick={() => data && downloadHandoff(finding, id, data)}>
            <DownloadIcon /> {t("Download handoff")}
          </Button>
        </div>
      </CardHeader>
      <CardContent className="grid gap-4 pb-5">
        {!data && loading && <p role="status" className="text-sm text-muted-foreground">{t("Loading…")}</p>}
        {loadError && <p role="status" className="text-sm text-muted-foreground">{t("Failed to load results.")}</p>}
        {data && (
          <>
            <dl className="grid gap-3 sm:grid-cols-3">
              <div className="rounded-lg border bg-muted/20 px-3 py-2.5">
                <dt className="text-xs text-muted-foreground">{t("Remediation stage")}</dt>
                <dd className="mt-1 text-sm font-medium">{latest ? STAGES[latest.stage]() : t("Open")}</dd>
              </div>
              <div className="rounded-lg border bg-muted/20 px-3 py-2.5">
                <dt className="text-xs text-muted-foreground">{t("Remediation owner")}</dt>
                <dd className="mt-1 break-words text-sm font-medium">{latest?.owner ?? "—"}</dd>
              </div>
              <div className="rounded-lg border bg-muted/20 px-3 py-2.5">
                <dt className="text-xs text-muted-foreground">{t("Evidence references")}</dt>
                <dd className="mt-1 text-sm font-medium">
                  <a href="#finding-linked-evidence" className="hover:underline">{data.evidence.length}</a>
                  <span className="ml-2 text-xs font-normal text-muted-foreground">
                    {t("Evidence version {version}", { version: data.version })}
                  </span>
                </dd>
              </div>
            </dl>
            {stale && (
              <p role="status" className="rounded-md border border-amber-500/30 bg-amber-500/10 px-3 py-2 text-sm">
                {t("Evidence changed after the last checkpoint.")}
              </p>
            )}
            {baseline && difference && (
              <details open={stale} className="rounded-lg border px-3 py-2">
                <summary className="cursor-pointer text-sm font-medium">{t("Compare evidence")}</summary>
                <div className="mt-3 grid gap-2">
                  <label className="grid gap-1 text-xs text-muted-foreground">
                    {t("Compare against checkpoint")}
                    <select className={selectClass} value={baselineIndex ?? data.history.length - 1} onChange={(event) => setBaselineIndex(Number(event.target.value))}>
                      {data.history.map((entry, index) => (
                        <option key={index} value={index}>{new Date(entry.saved_at).toLocaleString(intlLocale)} · {STAGES[entry.stage]()}</option>
                      ))}
                    </select>
                  </label>
                  <div className="grid gap-2 text-sm sm:grid-cols-3">
                    {([
                      [t("Added"), difference.added],
                      [t("Removed"), difference.removed],
                      [t("Changed"), difference.changed],
                    ] as const).map(([label, refs]) => (
                      <div key={label} className="min-w-0 rounded-md bg-muted/35 px-2 py-1.5">
                        <p className="font-medium">{label} <span className="tabular-nums">{refs.length}</span></p>
                        {refs.length > 0 && <p className="break-words text-xs text-muted-foreground">{refs.map((ref) => `#${ref.id}`).join(", ")}</p>}
                      </div>
                    ))}
                  </div>
                </div>
              </details>
            )}
            {editing ? (
              <form onSubmit={(event) => void save(event)} className="grid gap-3 rounded-lg border p-3">
                <div className="grid gap-3 sm:grid-cols-2">
                  <label className="grid gap-1 text-sm">
                    {t("Remediation stage")}
                    <select className={selectClass} value={stage} disabled={saving} onChange={(event) => setStage(event.target.value as RemediationStage)}>
                      {Object.entries(STAGES).map(([value, label]) => <option key={value} value={value} disabled={value === "closed" && !canClose}>{label()}</option>)}
                    </select>
                  </label>
                  <label className="grid gap-1 text-sm">
                    {t("Remediation owner")}
                    <Input value={owner} maxLength={160} required disabled={saving} onChange={(event) => setOwner(event.target.value)} />
                  </label>
                </div>
                <label className="grid gap-1 text-sm">
                  {t("Checkpoint note")}
                  <Textarea value={note} maxLength={4000} required disabled={saving} onChange={(event) => setNote(event.target.value)} />
                </label>
                {saveError && <p role="alert" className="text-sm text-destructive">{saveError}</p>}
                <div className="flex justify-end gap-2">
                  <Button type="button" variant="ghost" size="sm" disabled={saving} onClick={() => setEditing(false)}>{t("Cancel")}</Button>
                  <Button type="submit" size="sm" disabled={saving || loading || loadError || !owner.trim() || !note.trim() || (stage === "closed" && !canClose)}>{saving ? t("Saving…") : t("Save checkpoint")}</Button>
                </div>
              </form>
            ) : !finding.inherited && (
              <div><Button size="sm" onClick={startEditing} disabled={loading || loadError}>{t("Record checkpoint")}</Button></div>
            )}
            {data.history.length > 0 && (
              <div>
                <h3 className="mb-2 text-sm font-semibold">{t("Remediation history")}</h3>
                <ol className="grid gap-3 border-l pl-4">
                  {data.history.slice().reverse().map((entry, index) => (
                    <li key={data.history.length - index} className="relative before:absolute before:top-1.5 before:-left-[1.27rem] before:size-1.5 before:rounded-full before:bg-primary">
                      <div className="flex flex-wrap items-baseline gap-x-2 gap-y-1 text-sm">
                        <span className="font-semibold">{STAGES[entry.stage]()}</span>
                        <span className="break-words text-muted-foreground">{entry.owner}</span>
                        <time className="text-xs text-muted-foreground" dateTime={entry.saved_at}>{new Date(entry.saved_at).toLocaleString(intlLocale)}</time>
                        <span className="text-xs text-muted-foreground">{t("Evidence version {version}", { version: entry.version })}</span>
                      </div>
                      <p className="mt-1 text-sm break-words whitespace-pre-wrap">{entry.note}</p>
                    </li>
                  ))}
                </ol>
              </div>
            )}
          </>
        )}
      </CardContent>
    </Card>
  );
}
