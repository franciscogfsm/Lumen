"use client";

import { type ReactNode, useEffect, useState } from "react";

import { usePathname } from "next/navigation";

import { X } from "lucide-react";

import { SidebarOpenTrigger } from "@/components/ui/sidebar";
import { t } from "@/i18n";
import { api } from "@/lib/api";
import { getLocalStorageValue, setLocalStorageValue } from "@/lib/local-storage.client";
import { cn } from "@/lib/utils";

import { LayoutControls } from "./sidebar/layout-controls";
import { SearchDialog } from "./sidebar/search-dialog";
import { SpendChip } from "./spend-chip";
import { ThemeSwitcher } from "./sidebar/theme-switcher";

// Task detail pages stay as-is: they bring their own header/Tabs and padding, so no extra global header or padding is stacked here.
function isFullBleed(pathname: string) {
  const p = (() => {
    try {
      return decodeURIComponent(pathname);
    } catch {
      return pathname;
    }
  })();
  // Static export enables trailingSlash, so the list page's own pathname is "/function/tasks/",
  // strip the trailing slash before the prefix test, or the list page would be mistaken for a detail page and lose the global header.
  const normalized = p.replace(/\/+$/, "");
  return normalized.startsWith("/function/tasks/");
}

const RELEASES_URL = "https://github.com/BaaRai/ARTEX/releases";
const UPDATE_DISMISSED_KEY = "artex-update-dismissed";

export function MainContent({ children }: { children: ReactNode }) {
  const pathname = usePathname();
  // Only set when the backend has the opt-in update check on (LUMEN_UPDATE_CHECK) and found a newer release.
  const [latest, setLatest] = useState("");

  useEffect(() => {
    api
      .health()
      .then((h) => {
        const l = h.latest_version ?? "";
        setLatest(l && getLocalStorageValue(UPDATE_DISMISSED_KEY) !== l ? l : "");
      })
      .catch(() => setLatest(""));
  }, []);

  const updateBanner = latest ? (
    <div className="flex shrink-0 items-center justify-center gap-2 border-b bg-muted/50 px-4 py-1 text-xs">
      <a href={RELEASES_URL} target="_blank" rel="noreferrer" className="underline-offset-2 hover:underline">
        {t("Lumen {version} is available. See the release notes.", { version: latest })}
      </a>
      <button
        type="button"
        aria-label={t("Dismiss update notice")}
        className="text-muted-foreground hover:text-foreground"
        onClick={() => {
          setLocalStorageValue(UPDATE_DISMISSED_KEY, latest);
          setLatest("");
        }}
      >
        <X className="size-3.5" />
      </button>
    </div>
  ) : null;

  if (isFullBleed(pathname)) {
    return (
      <>
        {updateBanner}
        {children}
      </>
    );
  }

  return (
    <>
      {updateBanner}
      <header
        className={cn(
          "grid shrink-0 grid-cols-[auto_minmax(0,1fr)_auto] items-center gap-x-2 px-3 pt-3 md:px-6 lg:grid-cols-[minmax(0,1fr)_minmax(0,26rem)_minmax(0,1fr)]",
          "[html[data-navbar-style=sticky]_&]:sticky [html[data-navbar-style=sticky]_&]:top-0 [html[data-navbar-style=sticky]_&]:z-40",
        )}
      >
        <SidebarOpenTrigger className="col-start-1 row-start-1 size-9 justify-self-start rounded-full border border-border/80 bg-background shadow-sm" />
        <div className="col-start-2 row-start-1 flex min-w-0">
          <SearchDialog />
        </div>
        <div className="col-start-3 row-start-1 flex items-center justify-self-end gap-1.5 sm:gap-2">
          <SpendChip className="hidden border-border/70 bg-background shadow-sm sm:flex" />
          <LayoutControls className="size-10 border-border/70 bg-background shadow-sm" />
          <ThemeSwitcher className="size-10 border-border/70 bg-background shadow-sm" />
        </div>
      </header>
      <div
        key={pathname}
        data-page-root
        className="min-h-0 min-w-0 flex-1 overflow-x-hidden p-4 has-data-[content-padding=false]:p-0 md:p-6 md:has-data-[content-padding=false]:p-0"
      >
        {children}
      </div>
    </>
  );
}
