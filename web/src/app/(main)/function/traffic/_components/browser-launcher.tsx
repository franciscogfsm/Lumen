"use client";

import * as React from "react";

import { CheckIcon, CopyIcon, GlobeIcon, Loader2Icon } from "lucide-react";
import { toast } from "sonner";

import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Popover, PopoverContent, PopoverTitle, PopoverTrigger } from "@/components/ui/popover";
import { t } from "@/i18n";
import { ApiError, api } from "@/lib/api";
import { copyText } from "@/lib/utils";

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

export function BrowserLauncher({
  recorder,
  onWatch,
  onImportHar,
}: {
  recorder?: string;
  onWatch: (host: string) => void;
  onImportHar?: () => void;
}) {
  const [open, setOpen] = React.useState(false);
  const [url, setUrl] = React.useState("");
  const [launching, setLaunching] = React.useState(false);
  const [manual, setManual] = React.useState(false);
  const localRecorder = recorder && /^https?:\/\/(?:127(?:\.\d{1,3}){3}|localhost|\[::1\])(?=[:/]|$)/i.test(recorder);
  const [copied, setCopied] = React.useState(false);

  // Read after mount: the page is prerendered, so state must start the same as on the server.
  React.useEffect(() => {
    try {
      setUrl(localStorage.getItem(LAST_URL_KEY) ?? "");
    } catch {
      // storage blocked: start empty
    }
  }, []);

  const changeOpen = (next: boolean) => {
    setOpen(next);
    if (!next) {
      setManual(false);
      setCopied(false);
    }
  };

  const startURL = () => {
    const href = toHref(url);
    if (href === null) toast.error(t("Enter an http(s) address, e.g. example.com"));
    return href;
  };

  const watch = (href: string) => {
    changeOpen(false);
    onWatch(href ? new URL(href).hostname : "");
  };

  const launch = async () => {
    if (launching) return;
    const href = startURL();
    if (href === null) return;
    setManual(false);
    setCopied(false);
    try {
      localStorage.setItem(LAST_URL_KEY, url.trim());
    } catch {
      // storage blocked: nothing to remember
    }
    setLaunching(true);
    try {
      const r = await api.trafficOpenBrowser(href);
      toast.success(t("{browser} opened. Its requests show up here live.", { browser: r.browser }));
      watch(href);
    } catch (e) {
      if (e instanceof ApiError && e.status === 501) {
        setManual(true);
      } else {
        toast.error((e as Error).message);
      }
    } finally {
      setLaunching(false);
    }
  };

  const copy = async () => {
    if (!recorder) return;
    if (!(await copyText(recorder))) {
      toast.error(t("Copy failed; select the text manually to copy"));
      return;
    }
    setCopied(true);
  };

  return (
    <Popover open={open} onOpenChange={changeOpen}>
      <PopoverTrigger asChild>
        <Button size="sm" className="h-8">
          <GlobeIcon className="size-3.5" />
          {t("Open browser")}
        </Button>
      </PopoverTrigger>
      <PopoverContent
        align="end"
        aria-label={t("Browse through the recorder")}
        collisionPadding={12}
        className="max-h-(--radix-popover-content-available-height) w-96 max-w-(--radix-popover-content-available-width) overflow-y-auto"
      >
        <div className="space-y-1">
          <PopoverTitle>{t("Browse through the recorder")}</PopoverTitle>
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
            disabled={launching}
            placeholder="https://target.example"
            className="h-8 min-w-0 font-mono text-xs"
            aria-label={t("Start URL")}
          />
          <Button type="submit" size="sm" className="h-8" disabled={launching}>
            {launching ? <Loader2Icon className="size-3.5 animate-spin" /> : null}
            {t("Launch")}
          </Button>
        </form>
        {recorder && (
          <Button
            variant="outline"
            size="sm"
            className="self-start"
            disabled={launching}
            onClick={() => {
              const href = startURL();
              if (href !== null) watch(href);
            }}
          >
            {t("Watch traffic")}
          </Button>
        )}
        {manual ? (
          <section aria-label={t("Browser launch unavailable")} className="space-y-2 rounded-md border bg-muted/40 p-3">
            <h3 className="text-sm font-medium">{t("Browser launch unavailable")}</h3>
            <p className="text-muted-foreground text-xs">
              {t("Lumen could not open a window on its host. Use a separate browser profile with the recorder as its HTTP and HTTPS proxy.")}
            </p>
            {recorder && (
              <div className="flex items-center gap-2">
                <code className="min-w-0 flex-1 rounded bg-background px-2 py-1.5 font-mono text-xs wrap-anywhere">
                  {recorder}
                </code>
                <Button variant="ghost" size="icon-sm" aria-label={t("Copy proxy address")} onClick={() => void copy()}>
                  {copied ? <CheckIcon className="size-3.5" /> : <CopyIcon className="size-3.5" />}
                </Button>
              </div>
            )}
            {localRecorder && (
              <p className="text-muted-foreground text-xs">
                {t("This address is local to the Lumen host. If you are on a different device, ask your administrator for the reachable recorder address.")}
              </p>
            )}
            <p className="text-muted-foreground text-xs">
              {t("For HTTPS, ask your administrator for the recorder’s CA certificate.")}
            </p>
            {onImportHar && (
              <Button
                variant="outline"
                size="sm"
                onClick={() => {
                  changeOpen(false);
                  onImportHar();
                }}
              >
                {t("Import HAR")}
              </Button>
            )}
          </section>
        ) : null}
      </PopoverContent>
    </Popover>
  );
}
