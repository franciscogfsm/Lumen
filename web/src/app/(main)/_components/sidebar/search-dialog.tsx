"use client";

import * as React from "react";

import { useRouter } from "next/navigation";

import { ArrowUpRightIcon, SearchIcon } from "lucide-react";

import { Button } from "@/components/ui/button";
import {
  Command,
  CommandEmpty,
  CommandGroup,
  CommandInput,
  CommandItem,
  CommandList,
  CommandSeparator,
} from "@/components/ui/command";
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle, DialogTrigger } from "@/components/ui/dialog";
import { t } from "@/i18n";
import type { NavMainItem } from "@/navigation/sidebar/sidebar-items";
import { sidebarItems } from "@/navigation/sidebar/sidebar-items";

type SearchItem = {
  id: string;
  group: string;
  label: string;
  url: string;
  icon?: NavMainItem["icon"];
  disabled?: boolean;
  newTab?: boolean;
};

const sidebarGroupLabels = new Set(sidebarItems.flatMap((group) => (group.label ? [group.label] : [])));

function getSubItemGroup(groupLabel: string | undefined, itemTitle: string) {
  return sidebarGroupLabels.has(itemTitle) ? (groupLabel ?? t("Other")) : itemTitle;
}

const searchItems: SearchItem[] = sidebarItems.flatMap((group) =>
  group.items.flatMap((item) => {
    if (item.subItems) {
      return item.subItems.map((sub) => ({
        id: sub.id,
        group: getSubItemGroup(group.label, item.title),
        label: sub.title,
        url: sub.url,
        icon: sub.icon ?? item.icon,
        disabled: sub.disabled,
        newTab: sub.newTab,
      }));
    }
    return [
      {
        id: item.id,
        group: group.label ?? t("Other"),
        label: item.title,
        url: item.url,
        icon: item.icon,
        disabled: item.disabled,
        newTab: item.newTab,
      },
    ];
  }),
);

const availableItems = searchItems.filter((item) => !item.disabled && !item.url.includes("coming-soon"));
const quickItems = ["dashboard", "tasks", "findings", "approvals"].flatMap((id) =>
  availableItems.filter((item) => item.id === id),
);

function groupBy(items: SearchItem[]) {
  const groups = [...new Set(items.map((item) => item.group))];
  return groups.map((group) => ({
    group,
    items: items.filter((item) => item.group === group),
  }));
}

export function SearchDialog() {
  const [open, setOpen] = React.useState(false);
  const [query, setQuery] = React.useState("");
  const [modifier, setModifier] = React.useState("Ctrl");
  const input = React.useRef<HTMLInputElement>(null);
  const router = useRouter();

  React.useEffect(() => {
    if (/Mac|iPhone|iPad/.test(navigator.userAgent)) setModifier("⌘");
    const down = (e: KeyboardEvent) => {
      if (!e.defaultPrevented && !e.altKey && !e.shiftKey && (e.metaKey || e.ctrlKey) && ["k", "j"].includes(e.key.toLowerCase())) {
        e.preventDefault();
        if (!e.repeat) {
          setQuery("");
          setOpen((prev) => !prev);
        }
      }
    };
    document.addEventListener("keydown", down);
    return () => document.removeEventListener("keydown", down);
  }, []);

  const handleOpenChange = (value: boolean) => {
    setOpen(value);
    if (!value) setQuery("");
  };

  const handleSelect = (item: SearchItem) => {
    if (item.disabled) return;
    handleOpenChange(false);
    if (item.newTab) {
      window.open(item.url, "_blank", "noopener,noreferrer");
    } else {
      router.push(item.url);
    }
  };

  const renderGroup = (group: string, items: SearchItem[]) => (
        <CommandGroup heading={group} className="px-2">
          {items.map((item) => (
            <CommandItem
              className="min-h-11 gap-3 px-2 [&>svg:last-child]:hidden"
              key={item.id}
              value={`${item.label} ${item.id}`}
              keywords={[item.group, item.id.replace(/-/g, " "), ...item.url.split("/").filter(Boolean)]}
              onSelect={() => handleSelect(item)}
            >
              {item.icon && (
                <span className="grid size-7 shrink-0 place-items-center rounded-lg border border-border/70 bg-background/65 text-muted-foreground">
                  <item.icon aria-hidden="true" />
                </span>
              )}
              <span className="min-w-0 flex-1 truncate">{item.label}</span>
              <ArrowUpRightIcon aria-hidden="true" className="mr-1 size-3.5 opacity-0 group-data-selected/command-item:opacity-65" />
            </CommandItem>
          ))}
        </CommandGroup>
  );

  return (
    <Dialog open={open} onOpenChange={handleOpenChange}>
      <DialogTrigger asChild>
        <Button
          variant="outline"
          aria-label={t("Search pages")}
          aria-keyshortcuts="Control+K Meta+K Control+J Meta+J"
          className="h-10 min-w-0 flex-1 justify-start gap-2.5 rounded-full border-border/75 bg-background px-3.5 text-sm font-normal text-muted-foreground shadow-sm hover:border-border hover:bg-muted hover:text-foreground dark:bg-background"
        >
          <SearchIcon aria-hidden="true" />
          <span className="min-w-0 flex-1 truncate text-left">{t("Search pages")}</span>
          <kbd aria-hidden="true" className="hidden h-5 shrink-0 items-center gap-1 rounded-full border bg-background/80 px-2 text-[10px] font-semibold sm:inline-flex">
            {modifier} K
          </kbd>
        </Button>
      </DialogTrigger>
      <DialogContent
        className="top-[min(14dvh,7rem)] max-h-[84dvh] translate-y-0 gap-0 overflow-hidden rounded-[1.5rem] p-0 shadow-xl sm:max-w-lg [&>[data-slot=dialog-close]]:top-5 [&>[data-slot=dialog-close]]:right-3 [&>[data-slot=dialog-close]]:rounded-full"
        onOpenAutoFocus={(event) => {
          event.preventDefault();
          input.current?.focus();
        }}
      >
        <DialogHeader className="sr-only">
          <DialogTitle>{t("Search pages")}</DialogTitle>
          <DialogDescription>{t("Search pages and sections")}</DialogDescription>
        </DialogHeader>
        <Command label={t("Search pages")} className="min-h-0 rounded-none! bg-transparent p-0">
          <div className="border-b p-3 pe-12 **:data-[slot=command-input-wrapper]:p-0 **:data-[slot=input-group]:h-11! **:data-[slot=input-group]:rounded-full!">
            <CommandInput ref={input} placeholder={t("Search pages and sections")} value={query} onValueChange={setQuery} />
          </div>
          <CommandList className="max-h-[min(50dvh,24rem)] px-1 py-1.5">
            <CommandEmpty className="text-muted-foreground">{t("No results found.")}</CommandEmpty>
            {query.trim() ? groupBy(availableItems).map(({ group, items }, index) => (
              <React.Fragment key={group}>
                {index > 0 && <CommandSeparator />}
                {renderGroup(group, items)}
              </React.Fragment>
            )) : renderGroup(t("Quick access"), quickItems)}
          </CommandList>
          <div className="hidden items-center justify-end gap-3 border-t bg-muted/25 px-4 py-2 text-xs text-muted-foreground sm:flex">
            <span><kbd className="font-mono">↑ ↓</kbd> {t("Navigate")}</span>
            <span><kbd className="font-mono">↵</kbd> {t("Open")}</span>
            <span><kbd className="font-mono">Esc</kbd> {t("Close")}</span>
          </div>
        </Command>
      </DialogContent>
    </Dialog>
  );
}
