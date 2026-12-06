"use client";

import * as React from "react";

import { PlusIcon, TrashIcon } from "lucide-react";
import { toast } from "sonner";

import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Empty, EmptyDescription, EmptyHeader, EmptyTitle } from "@/components/ui/empty";
import { Input } from "@/components/ui/input";
import { Skeleton } from "@/components/ui/skeleton";
import { Textarea } from "@/components/ui/textarea";
import { t } from "@/i18n";
import { api } from "@/lib/api";
import type { TaskSession } from "@/lib/types";

// parseHeaders turns "Name: value" lines into a header map; blank lines and
// lines without a colon are ignored.
function parseHeaders(text: string): Record<string, string> {
  const out: Record<string, string> = {};
  for (const line of text.split("\n")) {
    const i = line.indexOf(":");
    if (i <= 0) continue;
    const name = line.slice(0, i).trim();
    const value = line.slice(i + 1).trim();
    if (name) out[name] = value;
  }
  return out;
}

// Session bank: named credential sets (cookie/bearer/etc) scoped to this task.
// The authz_diff tool replays a request as each session to surface IDOR/BOLA;
// the tool is offered to the agent only once at least two sessions exist.
export function SessionBankTab({ taskId }: { taskId: string }) {
  const [items, setItems] = React.useState<TaskSession[] | null>(null);
  const [error, setError] = React.useState("");
  const [name, setName] = React.useState("");
  const [headersText, setHeadersText] = React.useState("");
  const [busy, setBusy] = React.useState(false);

  const load = React.useCallback(() => {
    api
      .taskSessions(taskId)
      .then((r) => {
        setItems(r);
        setError("");
      })
      .catch((e) => setError((e as Error).message));
  }, [taskId]);

  React.useEffect(() => {
    load();
  }, [load]);

  async function add() {
    const headers = parseHeaders(headersText);
    if (!name.trim() || Object.keys(headers).length === 0) return;
    setBusy(true);
    try {
      await api.upsertTaskSession(taskId, name.trim(), headers);
      setName("");
      setHeadersText("");
      load();
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setBusy(false);
    }
  }

  async function remove(id: number) {
    try {
      await api.deleteTaskSession(taskId, id);
      load();
    } catch (e) {
      setError((e as Error).message);
    }
  }

  async function seed() {
    setBusy(true);
    try {
      const { seeded } = await api.seedTaskSessions(taskId);
      if (seeded > 0) toast.success(t("{count} sessions seeded from recorded traffic", { count: seeded }));
      else toast.info(t("No Cookie or Authorization header recorded yet for this task's scope"));
      load();
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setBusy(false);
    }
  }

  return (
    <Card>
      <CardHeader>
        <CardTitle>{t("Session bank")}</CardTitle>
        <CardDescription>
          {t(
            "Named credential sets (cookie/bearer/etc headers) for this task. The authz_diff tool replays a request as each session to find access-control gaps (IDOR/BOLA); it is offered to the agent once at least two sessions exist. Seed pulls credentials the capture proxy already recorded.",
          )}
        </CardDescription>
      </CardHeader>
      <CardContent className="flex flex-col gap-4">
        {error ? <p className="text-destructive text-sm">{error}</p> : null}
        {items === null ? (
          <Skeleton className="h-24 w-full" />
        ) : items.length === 0 ? (
          <Empty>
            <EmptyHeader>
              <EmptyTitle>{t("No sessions")}</EmptyTitle>
              <EmptyDescription>
                {t("Add one below, or seed from recorded traffic. Two or more are needed to compare principals.")}
              </EmptyDescription>
            </EmptyHeader>
          </Empty>
        ) : (
          <div className="flex flex-col divide-y">
            {items.map((s) => (
              <div key={s.id} className="flex flex-wrap items-center gap-2 py-2.5">
                <code className="text-sm font-medium">{s.name}</code>
                {Object.keys(s.headers).map((h) => (
                  <Badge key={h} variant="outline">
                    {h}
                  </Badge>
                ))}
                <Button
                  size="icon"
                  variant="ghost"
                  className="ml-auto size-7"
                  aria-label={t("Delete session")}
                  onClick={() => remove(s.id)}
                >
                  <TrashIcon />
                </Button>
              </div>
            ))}
          </div>
        )}
        <div className="grid gap-2">
          <Input
            placeholder={t("session name (e.g. admin, user1)")}
            value={name}
            onChange={(e) => setName(e.target.value)}
          />
          <Textarea
            placeholder={t("one header per line, e.g.\nAuthorization: Bearer ...\nCookie: session=...")}
            className="min-h-20 font-mono text-xs"
            value={headersText}
            onChange={(e) => setHeadersText(e.target.value)}
          />
          <div className="flex gap-2">
            <Button
              variant="outline"
              disabled={busy || !name.trim() || Object.keys(parseHeaders(headersText)).length === 0}
              onClick={add}
            >
              <PlusIcon /> {t("Add session")}
            </Button>
            <Button variant="ghost" disabled={busy} onClick={seed}>
              {t("Seed from traffic")}
            </Button>
          </div>
        </div>
      </CardContent>
    </Card>
  );
}
