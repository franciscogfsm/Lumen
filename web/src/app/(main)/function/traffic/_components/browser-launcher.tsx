"use client";

import * as React from "react";

import { CheckIcon, CopyIcon, GlobeIcon, Loader2Icon } from "lucide-react";
import { toast } from "sonner";

import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Popover, PopoverContent, PopoverTrigger } from "@/components/ui/popover";
import { t } from "@/i18n";
import { ApiError, api } from "@/lib/api";
import { copyText } from "@/lib/utils";

// Same flags the server passes (server/traffic_browser.go), for a Lumen that
// cannot open a window itself (Docker, headless host): the operator runs it.
function launchCommand(proxy: string, href: string): { shell: string; cmd: string } {
  const flags = `--proxy-server=${proxy} --proxy-bypass-list="<-loopback>" --ignore-certificate-errors --no-first-run --no-default-browser-check`;
  const ua = typeof navigator === "undefined" ? "" : navigator.userAgent;
  if (/Windows/.test(ua)) {
    return {
      shell: "Command Prompt",
      cmd: `start "" chrome ${flags} --user-data-dir="%TEMP%\\lumen-browser"${href ? ` "${href}"` : ""}`,
    };
  }
  // A URL keeps ' in its path unencoded; encode it so the single quotes hold.
  const target = href ? ` '${href.replaceAll("'", "%27")}'` : "";
  if (/Mac OS X/.test(ua)) {
    return {
      shell: "Terminal",
      cmd: `open -na "Google Chrome" --args ${flags} --user-data-dir="$HOME/.lumen-browser"${target}`,
    };
  }
  return { shell: "Terminal", cmd: `google-chrome ${flags} --user-data-dir="$HOME/.lumen-browser"${target} &` };
}

const LAST_URL_KEY = "lumen.traffic.browserUrl";

// toHref accepts "example.com" too; "" means open a blank window.
function toHref(raw: string): string | null {
  const v = raw.trim();
  if (!v) return "";
  try {
    const u = new URL(v.includes("://") ? v : `https://${v}`);
    return u.protocol === "http:" || u.protocol === "https:" ? u.href : null;
  } catch {
    return null;
  }
}

export function BrowserLauncher({ recorder, onLaunched }: { recorder?: string; onLaunched: (host: string) => void }) {
  const [open, setOpen] = React.useState(false);
  const [url, setUrl] = React.useState("");
  const [launching, setLaunching] = React.useState(false);
  const [manual, setManual] = React.useState<{ shell: string; cmd: string; host: string } | null>(null);
  const [copied, setCopied] = React.useState(false);

  // Read after mount: the page is prerendered, so state must start the same as on the server.
  React.useEffect(() => {
    try {
      setUrl(localStorage.getItem(LAST_URL_KEY) ?? "");
    } catch {
      // storage blocked: start empty
    }
  }, []);

  const launch = async () => {
    const href = toHref(url);
    if (href === null) {
      toast.error(t("Enter an http(s) address, e.g. example.com"));
      return;
    }
    try {
      localStorage.setItem(LAST_URL_KEY, url.trim());
    } catch {
      // storage blocked: nothing to remember
    }
    const host = href ? new URL(href).hostname : "";
    setLaunching(true);
    try {
      const r = await api.trafficOpenBrowser(href);
      toast.success(t("{browser} opened. Its requests show up here live.", { browser: r.browser }));
      setOpen(false);
      onLaunched(host);
    } catch (e) {
      if (e instanceof ApiError && e.status === 501 && recorder) {
        setManual({ ...launchCommand(recorder, href), host });
      } else {
        toast.error((e as Error).message);
      }
    } finally {
      setLaunching(false);
    }
  };

  const copy = async () => {
    if (!manual) return;
    if (!(await copyText(manual.cmd))) {
      toast.error(t("Copy failed; select the text manually to copy"));
      return;
    }
    setCopied(true);
    setTimeout(() => setCopied(false), 1500);
    onLaunched(manual.host); // the operator runs it next; start watching now
  };

  return (
    <Popover
      open={open}
      onOpenChange={(v) => {
        setOpen(v);
        if (!v) setManual(null);
      }}
    >
      <PopoverTrigger asChild>
        <Button size="sm" className="h-8">
          <GlobeIcon className="size-3.5" />
          {t("Open browser")}
        </Button>
      </PopoverTrigger>
      <PopoverContent align="end" className="w-96 space-y-3">
        <div className="space-y-1">
          <p className="text-sm font-medium">{t("Browse through the recorder")}</p>
          <p className="text-muted-foreground text-xs">
            {t(
              "Opens Chrome, Edge or Brave on a separate profile routed through the recording proxy. Every request it makes appears in this list as it happens.",
            )}
          </p>
        </div>
        <form
          className="flex gap-2"
          onSubmit={(e) => {
            e.preventDefault();
            void launch();
          }}
        >
          <Input
            autoFocus
            value={url}
            onChange={(e) => setUrl(e.target.value)}
            placeholder="https://target.example"
            className="h-8 font-mono text-xs"
            aria-label={t("Start URL")}
          />
          <Button type="submit" size="sm" className="h-8" disabled={launching}>
            {launching ? <Loader2Icon className="size-3.5 animate-spin" /> : null}
            {t("Launch")}
          </Button>
        </form>
        {manual ? (
          <div className="space-y-2 rounded-md border bg-muted/40 p-2">
            <p className="text-xs">
              {t("Lumen runs where it cannot open a window (Docker or a headless host). Run this in {shell}:", {
                shell: manual.shell,
              })}
            </p>
            <div className="flex items-start gap-1">
              <code className="max-h-28 flex-1 overflow-auto rounded bg-background p-1.5 font-mono text-[11px] break-all">
                {manual.cmd}
              </code>
              <Button variant="ghost" size="icon-xs" aria-label={t("Copy command")} onClick={() => void copy()}>
                {copied ? <CheckIcon className="size-3.5" /> : <CopyIcon className="size-3.5" />}
              </Button>
            </div>
            <p className="text-muted-foreground text-[11px]">
              {t("Uses Chrome; swap in msedge or brave if that is your browser.")}
            </p>
          </div>
        ) : null}
      </PopoverContent>
    </Popover>
  );
}
