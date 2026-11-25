"use client";

import * as React from "react";
import Link from "next/link";
import { usePathname } from "next/navigation";
import { ChevronRightIcon } from "lucide-react";

import { Collapsible, CollapsibleContent, CollapsibleTrigger } from "@/components/ui/collapsible";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuGroup,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import {
  SidebarGroup,
  SidebarGroupLabel,
  SidebarMenu,
  SidebarMenuButton,
  SidebarMenuItem,
  SidebarMenuSub,
  SidebarMenuSubButton,
  SidebarMenuSubItem,
  useSidebar,
} from "@/components/ui/sidebar";
import { t } from "@/i18n";
import { api } from "@/lib/api";
import { setVisibleInterval } from "@/lib/polling";
import type { NavGroup, NavMainParentItem } from "@/navigation/sidebar/sidebar-items";

function activeSidebarUrl(items: readonly NavGroup[], rawPath: string) {
  let path = rawPath;
  try {
    path = decodeURIComponent(rawPath);
  } catch {
    // An invalid escape can still be compared as a literal pathname.
  }

  let active = "";
  for (const group of items) {
    for (const item of group.items) {
      for (const { url } of item.subItems ?? [item]) {
        if (url && url.length > active.length && (path === url || path.startsWith(url + "/"))) active = url;
      }
    }
  }
  return active;
}

function usePendingApprovals() {
  const [count, setCount] = React.useState(0);
  React.useEffect(() => {
    let live = true;
    async function poll() {
      try {
        const list = await api.interceptPending();
        if (live) setCount(list.length);
      } catch {
        // Keep the last count until the next successful refresh.
      }
    }
    void poll();
    const stop = setVisibleInterval(poll, 5000);
    return () => {
      live = false;
      stop();
    };
  }, []);
  return count;
}

function ApprovalCount({ count, className }: { count: number; className?: string }) {
  if (!count) return null;
  return (
    <span
      aria-label={t("Pending approvals ({count})", { count })}
      className={`min-w-4 shrink-0 rounded-full bg-amber-500/15 px-1 text-center text-[10px] leading-4 font-semibold tabular-nums text-amber-800 dark:text-amber-300 ${className ?? ""}`}
    >
      {count > 99 ? "99+" : count}
    </span>
  );
}

export function NavMain({ items }: { readonly items: readonly NavGroup[] }) {
  const activeUrl = activeSidebarUrl(items, usePathname());
  const pending = usePendingApprovals();
  const { isMobile, setOpenMobile, state } = useSidebar();
  const closeMobile = () => {
    if (isMobile) setOpenMobile(false);
  };

  return (
    <nav aria-label={t("Sidebar")} className="flex w-full shrink-0 flex-col gap-1 px-2 pb-2">
      {items.map((group, index) => (
        <SidebarGroup key={group.id} className={index === 0 ? "p-0" : "border-t border-sidebar-border/70 p-0 pt-2"}>
          {group.label && (
            <SidebarGroupLabel className="h-6 px-2.5 text-[11px] group-data-[collapsible=icon]:hidden">
              {group.label}
            </SidebarGroupLabel>
          )}
          <SidebarMenu>
            {group.items.map((item) => {
              if (item.subItems) {
                return (
                  <NavGroupMenu
                    key={item.id}
                    item={item}
                    activeUrl={activeUrl}
                    pending={pending}
                    isMobile={isMobile}
                    iconOnly={state === "collapsed" && !isMobile}
                    onNavigate={closeMobile}
                  />
                );
              }
              const active = item.url === activeUrl;
              return (
                <SidebarMenuItem key={item.id}>
                  <SidebarMenuButton
                    asChild
                    tooltip={item.title}
                    isActive={active}
                    aria-disabled={item.disabled}
                    className="rounded-lg px-2.5 max-md:h-9"
                  >
                    <Link
                      href={item.url}
                      aria-current={active ? "page" : undefined}
                      target={item.newTab ? "_blank" : undefined}
                      rel={item.newTab ? "noreferrer" : undefined}
                      onClick={closeMobile}
                    >
                      {item.icon && <item.icon />}
                      <span className="group-data-[collapsible=icon]:sr-only">{item.title}</span>
                    </Link>
                  </SidebarMenuButton>
                </SidebarMenuItem>
              );
            })}
          </SidebarMenu>
        </SidebarGroup>
      ))}
    </nav>
  );
}

function NavGroupMenu({
  item,
  activeUrl,
  pending,
  isMobile,
  iconOnly,
  onNavigate,
}: {
  item: NavMainParentItem;
  activeUrl: string;
  pending: number;
  isMobile: boolean;
  iconOnly: boolean;
  onNavigate: () => void;
}) {
  const hasApprovals = item.subItems.some((sub) => sub.id === "approvals");
  const active = item.subItems.some((sub) => sub.url === activeUrl);
  const [open, setOpen] = React.useState(active);
  // Opening a page inside a group (e.g. from search) unfolds that group.
  React.useEffect(() => {
    if (active) setOpen(true);
  }, [active]);

  // Expanded sidebar: the group unfolds in place as a sub-list.
  if (!iconOnly) {
    return (
      <Collapsible asChild open={open} onOpenChange={setOpen}>
        <SidebarMenuItem>
          <CollapsibleTrigger asChild>
            <SidebarMenuButton
              tooltip={item.title}
              disabled={item.disabled}
              className="group/parent rounded-lg px-2.5 max-md:h-9"
            >
              {item.icon && <item.icon />}
              <span className="min-w-0 flex-1 truncate">{item.title}</span>
              {hasApprovals && pending > 0 && !open && <ApprovalCount count={pending} />}
              <ChevronRightIcon
                aria-hidden="true"
                className="size-3! opacity-50 transition-transform duration-300 group-data-[state=open]/parent:rotate-90"
              />
            </SidebarMenuButton>
          </CollapsibleTrigger>
          <CollapsibleContent className="overflow-hidden data-[state=closed]:animate-collapsible-up data-[state=open]:animate-collapsible-down">
            <SidebarMenuSub className="mr-0 pr-0">
              {item.subItems.map((sub) => {
                const selected = activeUrl === sub.url;
                return (
                  <SidebarMenuSubItem key={sub.id}>
                    <SidebarMenuSubButton asChild isActive={selected} aria-disabled={sub.disabled}>
                      <Link
                        href={sub.url}
                        target={sub.newTab ? "_blank" : undefined}
                        rel={sub.newTab ? "noreferrer" : undefined}
                        aria-current={selected ? "page" : undefined}
                        onClick={onNavigate}
                      >
                        {sub.icon && <sub.icon />}
                        <span className="min-w-0 flex-1 truncate">{sub.title}</span>
                        {sub.id === "approvals" && <ApprovalCount count={pending} />}
                      </Link>
                    </SidebarMenuSubButton>
                  </SidebarMenuSubItem>
                );
              })}
            </SidebarMenuSub>
          </CollapsibleContent>
        </SidebarMenuItem>
      </Collapsible>
    );
  }

  // Icon-only sidebar: no room to unfold, so the group opens as a menu beside it.
  return (
    <SidebarMenuItem>
      <DropdownMenu>
        <DropdownMenuTrigger asChild>
          <SidebarMenuButton
            tooltip={item.title}
            isActive={active}
            disabled={item.disabled}
            className="relative rounded-lg px-2.5 max-md:h-9 data-[state=open]:bg-sidebar-accent"
          >
            {item.icon && <item.icon />}
            <span className="min-w-0 flex-1 truncate group-data-[collapsible=icon]:sr-only">{item.title}</span>
            {hasApprovals && pending > 0 && (
              <>
                <ApprovalCount count={pending} className="group-data-[collapsible=icon]:sr-only" />
                <span
                  aria-hidden="true"
                  className="absolute end-0.5 top-0.5 hidden size-2 rounded-full bg-amber-500 ring-2 ring-sidebar group-data-[collapsible=icon]:block"
                />
              </>
            )}
            <ChevronRightIcon aria-hidden="true" className="size-3! opacity-50 group-data-[collapsible=icon]:hidden" />
          </SidebarMenuButton>
        </DropdownMenuTrigger>
        <DropdownMenuContent
          side={isMobile ? "bottom" : "right"}
          align="start"
          sideOffset={isMobile ? 4 : 12}
          className="w-56 max-w-(--radix-dropdown-menu-content-available-width) p-1.5"
        >
          <DropdownMenuLabel className="px-2 text-xs text-muted-foreground">{item.title}</DropdownMenuLabel>
          <DropdownMenuGroup>
            {item.subItems.map((sub) => {
              const selected = activeUrl === sub.url;
              return (
                <DropdownMenuItem
                  key={sub.id}
                  asChild
                  disabled={sub.disabled}
                  className="min-h-8 gap-2 rounded-md px-2 aria-[current=page]:bg-accent aria-[current=page]:font-medium"
                >
                  <Link
                    href={sub.url}
                    target={sub.newTab ? "_blank" : undefined}
                    rel={sub.newTab ? "noreferrer" : undefined}
                    aria-current={selected ? "page" : undefined}
                    onClick={onNavigate}
                  >
                    {sub.icon && <sub.icon />}
                    <span className="min-w-0 flex-1 truncate">{sub.title}</span>
                    {sub.id === "approvals" && <ApprovalCount count={pending} />}
                  </Link>
                </DropdownMenuItem>
              );
            })}
          </DropdownMenuGroup>
        </DropdownMenuContent>
      </DropdownMenu>
    </SidebarMenuItem>
  );
}
