"use client";

import { type ReactNode, useEffect, useRef, useState } from "react";

import { ArrowUpIcon, MessageCircleQuestionIcon, SquareIcon, Trash2Icon, XIcon } from "lucide-react";

import { Markdown } from "@/components/markdown";
import { Alert, AlertDescription } from "@/components/ui/alert";
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from "@/components/ui/alert-dialog";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Drawer, DrawerContent, DrawerDescription, DrawerHeader, DrawerTitle } from "@/components/ui/drawer";
import { InputGroup, InputGroupAddon, InputGroupButton, InputGroupTextarea } from "@/components/ui/input-group";
import { ResizableHandle, ResizablePanel, ResizablePanelGroup } from "@/components/ui/resizable";
import { Skeleton } from "@/components/ui/skeleton";
import { useIsMobile } from "@/hooks/use-mobile";
import type { SideQuestions } from "@/hooks/use-side-questions";
import { intlLocale, t } from "@/i18n";
import { cn } from "@/lib/utils";

type ComposerLayout = "inline" | "stacked";

const preparationLabels = {
  preparing: t("Preparing context…"),
  summarizing_history: t("Summarizing earlier side Q&A…"),
  compressing_snapshot: t("Compressing the side-question context copy…"),
  retrying: t("Model context exceeded, shrinking and retrying…"),
  answering: t("Answering…"),
};

export function SideQuestionButton({ side }: { side: SideQuestions }) {
  if (!side.enabled) return null;
  return (
    <Button
      variant="ghost"
      size="sm"
      className="shrink-0 rounded-full text-muted-foreground hover:text-foreground"
      onClick={() => side.setOpen(true)}
      title={t("/btw side question")}
    >
      <MessageCircleQuestionIcon data-icon="inline-start" />
      {t("Side question")}
    </Button>
  );
}

function SidePanel({
  side,
  label,
  composerLayout,
}: {
  side: SideQuestions;
  label: string;
  composerLayout: ComposerLayout;
}) {
  const inlineComposer = composerLayout === "inline";
  const [confirm, setConfirm] = useState(false);
  const viewport = useRef<HTMLDivElement>(null);
  const pinned = useRef(true);
  const tail = side.items.at(-1);
  // biome-ignore lint/correctness/useExhaustiveDependencies: New cumulative text scrolls only readers who remain at the bottom.
  useEffect(() => {
    if (pinned.current && viewport.current) viewport.current.scrollTop = viewport.current.scrollHeight;
  }, [tail?.answer, tail?.id]);
  const status = {
    running: t("Answering"),
    completed: t("Completed"),
    failed: t("Failed"),
    cancelled: t("Stopped"),
    interrupted: t("Interrupted"),
  };
  return (
    <section className="flex h-full min-h-0 flex-col bg-background" aria-label={t("Side question panel")}>
      <div className="flex items-center gap-2.5 border-b border-border/60 px-3 py-2.5">
        <span className="grid size-8 shrink-0 place-items-center rounded-xl bg-muted">
          <MessageCircleQuestionIcon className="size-4" />
        </span>
        <div className="min-w-0 flex-1">
          <p className="flex items-center gap-1.5 font-semibold text-sm">
            {t("Side question")}
            <code className="rounded bg-muted px-1 font-mono font-normal text-[10px] text-muted-foreground">/btw</code>
          </p>
          <p
            className="truncate text-muted-foreground text-[11px]"
            title={
              side.snapshot
                ? t("Context updated {time}", { time: new Date(side.snapshot.captured_at).toLocaleString(intlLocale) })
                : undefined
            }
          >
            {side.snapshot
              ? [
                  label,
                  side.snapshot.model.model,
                  t("context {time}", {
                    time: new Date(side.snapshot.captured_at).toLocaleTimeString(intlLocale, {
                      hour: "2-digit",
                      minute: "2-digit",
                    }),
                  }),
                ].join(" · ")
              : label}
          </p>
        </div>
        <Button
          variant="ghost"
          size="icon-sm"
          onClick={() => setConfirm(true)}
          disabled={!side.items.length || side.busy}
          aria-label={t("Clear side-question history")}
        >
          <Trash2Icon />
        </Button>
        <Button variant="ghost" size="icon-sm" onClick={() => side.setOpen(false)} aria-label={t("Close side-question panel")}>
          <XIcon />
        </Button>
      </div>
      {!side.snapshot && (
        <p className="border-b border-border/60 bg-muted/40 px-3 py-2 text-muted-foreground text-xs">
          {t("Ask anytime after the main agent's first run")}
        </p>
      )}
      <div
        ref={viewport}
        onScroll={(event) => {
          const el = event.currentTarget;
          pinned.current = el.scrollHeight - el.scrollTop - el.clientHeight < 80;
        }}
        className="min-h-0 flex-1 overflow-y-auto p-3"
      >
        {side.nextCursor > 0 && (
          <Button variant="ghost" size="sm" onClick={() => void side.load(side.nextCursor)}>
            {t("Load earlier side Q&A")}
          </Button>
        )}
        {side.loading && <Skeleton className="h-16 w-full" />}
        {!side.loading && side.items.length === 0 && (
          <div className="flex flex-col items-center gap-3 px-2 pt-10 text-center">
            <span className="grid size-10 place-items-center rounded-2xl bg-muted">
              <MessageCircleQuestionIcon className="size-5 text-muted-foreground" />
            </span>
            <div>
              <p className="font-medium text-sm">{t("Ask a question anytime")}</p>
              <p className="mt-1 text-muted-foreground text-xs leading-relaxed">
                {t("Answered from the current agent's context while the main task keeps running.")}
              </p>
            </div>
            {side.snapshot?.available && (
              <div className="mt-1 flex w-full flex-col gap-1.5">
                {[t("Summarize the progress so far"), t("What is the agent working on right now?"), t("What should I check next?")].map(
                  (q) => (
                    <button
                      key={q}
                      type="button"
                      onClick={() => side.setDraft(q)}
                      className="rounded-xl border border-border/70 px-3 py-2 text-left text-xs transition-colors hover:bg-muted"
                    >
                      {q}
                    </button>
                  ),
                )}
              </div>
            )}
          </div>
        )}
        <div className="flex flex-col gap-5">
          {side.items.map((item) => (
            <article key={item.id} className="lumen-enter flex min-w-0 flex-col gap-2">
              <div className="ml-6 self-end whitespace-pre-wrap wrap-break-word rounded-2xl rounded-br-md bg-primary px-3.5 py-2 text-primary-foreground text-sm">
                {item.question}
              </div>
              <div
                className="flex flex-wrap items-center gap-2 text-muted-foreground text-[11px]"
                title={`${item.model.model} · ${t("Context {time}", { time: new Date(item.snapshot_at).toLocaleString(intlLocale) })}`}
              >
                {item.status !== "completed" && (
                  <Badge variant={item.status === "failed" ? "destructive" : "secondary"}>{status[item.status]}</Badge>
                )}
              </div>
              {item.context?.estimated_input_tokens != null && (
                <p className="text-muted-foreground text-xs">
                  {t("Last {count} Q&A exchanges verbatim", { count: item.context.recent_exchanges })}
                  {item.context.history_summarized && ` · ${t("earlier Q&A summarized")}`}
                  {item.context.snapshot_summarized && ` · ${t("uses the main-context digest")}`}
                </p>
              )}
              {item.answer && <Markdown text={item.answer} />}
              {!item.answer && item.status === "running" && (
                <p role="status" className="text-muted-foreground text-sm">
                  {preparationLabels[item.context?.phase ?? "answering"]}
                </p>
              )}
              {item.error && (
                <Alert variant="destructive">
                  <AlertDescription>{item.error}</AlertDescription>
                </Alert>
              )}
            </article>
          ))}
        </div>
      </div>
      <div className="shrink-0 p-3 pb-1.5">
        {(side.error || side.snapshot?.reason) && (
          <Alert variant="destructive" className="mb-2">
            <AlertDescription>{side.error || side.snapshot?.reason}</AlertDescription>
          </Alert>
        )}
        <InputGroup className={cn("rounded-2xl", inlineComposer ? "min-h-10" : "min-h-9")}>
          <InputGroupTextarea
            rows={1}
            className={cn("overflow-y-auto", inlineComposer ? "max-h-40 min-h-0" : "max-h-36 min-h-9")}
            aria-label={t("Side question")}
            placeholder={t("Ask about the current context…")}
            value={side.draft}
            maxLength={4000}
            disabled={side.busy}
            onChange={(event) => side.setDraft(event.target.value)}
            onKeyDown={(event) => {
              if (event.key === "Enter" && !event.shiftKey && !event.nativeEvent.isComposing) {
                event.preventDefault();
                void side.ask(side.draft);
              }
            }}
          />
          <InputGroupAddon align={inlineComposer ? "inline-end" : "block-end"}>
            {!inlineComposer && <span className="text-muted-foreground text-xs">{t("Standalone Q&A · No tool execution")}</span>}
            {side.running ? (
              <InputGroupButton
                className="ml-auto"
                variant="destructive"
                size="icon-xs"
                onClick={() => void side.stop()}
                aria-label={t("Stop the side answer")}
              >
                <SquareIcon />
              </InputGroupButton>
            ) : (
              <InputGroupButton
                className="ml-auto"
                variant="default"
                size="icon-xs"
                onClick={() => void side.ask(side.draft)}
                disabled={side.busy || !side.draft.trim() || !side.snapshot?.available}
                aria-label={t("Send side question")}
              >
                <ArrowUpIcon />
              </InputGroupButton>
            )}
          </InputGroupAddon>
        </InputGroup>
      </div>
      {inlineComposer && (
        <div className="shrink-0 truncate px-3 pb-2 text-center text-muted-foreground text-[11px]">{t("Standalone Q&A · No tool execution")}</div>
      )}
      <AlertDialog open={confirm} onOpenChange={setConfirm}>
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>{t("Clear side-question history?")}</AlertDialogTitle>
            <AlertDialogDescription>
              {t(
                "Deletes this agent's side Q&A and stops any answer still being generated. The main session and context snapshot are kept.",
              )}
            </AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel>{t("Cancel")}</AlertDialogCancel>
            <AlertDialogAction onClick={() => void side.clear()}>{t("Clear history")}</AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </section>
  );
}

export function SideQuestionWorkspace({
  side,
  label,
  children,
  composerLayout = "stacked",
}: {
  side: SideQuestions;
  label: string;
  children: ReactNode;
  composerLayout?: ComposerLayout;
}) {
  const mobile = useIsMobile();
  return (
    <>
      <ResizablePanelGroup orientation="horizontal" className="min-h-0 min-w-0 flex-1">
        <ResizablePanel id="main-conversation" minSize="35%" className="flex min-h-0 min-w-0 flex-col">
          {children}
        </ResizablePanel>
        {side.open && side.enabled && !mobile && (
          <>
            <ResizableHandle withHandle />
            <ResizablePanel id="side-question" defaultSize="38%" minSize="280px" maxSize="65%">
              <SidePanel side={side} label={label} composerLayout={composerLayout} />
            </ResizablePanel>
          </>
        )}
      </ResizablePanelGroup>
      <Drawer open={mobile && side.open && side.enabled} onOpenChange={side.setOpen}>
        <DrawerContent className="h-[85svh]">
          <DrawerHeader className="sr-only">
            <DrawerTitle>{t("Side question")}</DrawerTitle>
            <DrawerDescription>{t("Standalone Q&A for {label}", { label })}</DrawerDescription>
          </DrawerHeader>
          <SidePanel side={side} label={label} composerLayout={composerLayout} />
        </DrawerContent>
      </Drawer>
    </>
  );
}
