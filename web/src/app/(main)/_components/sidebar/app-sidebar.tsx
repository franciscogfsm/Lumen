"use client";

import Link from "next/link";

import { useShallow } from "zustand/react/shallow";

import { LumenMark } from "@/components/icons/glyphs";
import {
  Sidebar,
  SidebarContent,
  SidebarFooter,
  SidebarHeader,
  SidebarMenu,
  SidebarMenuButton,
  SidebarMenuItem,
  SidebarTrigger,
} from "@/components/ui/sidebar";
import { APP_CONFIG } from "@/config/app-config";
import { useCurrentUser } from "@/hooks/use-current-user";
import { sidebarItems } from "@/navigation/sidebar/sidebar-items";
import { usePreferencesStore } from "@/stores/preferences/preferences-provider";

import { NavMain } from "./nav-main";
import { NavUser } from "./nav-user";

export function AppSidebar({ ...props }: React.ComponentProps<typeof Sidebar>) {
  const currentUser = useCurrentUser();
  const { sidebarVariant, sidebarCollapsible, isSynced } = usePreferencesStore(
    useShallow((s) => ({
      sidebarVariant: s.sidebarVariant,
      sidebarCollapsible: s.sidebarCollapsible,
      isSynced: s.isSynced,
    })),
  );

  const variant = isSynced ? sidebarVariant : props.variant;
  const collapsible = isSynced ? sidebarCollapsible : props.collapsible;

  return (
    <Sidebar {...props} variant={variant} collapsible={collapsible}>
      <SidebarHeader className="flex-row items-center gap-1 group-data-[collapsible=icon]:flex-col">
        <SidebarMenu>
          <SidebarMenuItem>
            <SidebarMenuButton asChild tooltip={APP_CONFIG.name} className="h-11 px-2.5 group-data-[collapsible=icon]:p-0!">
              <Link prefetch={false} href="/dashboard" aria-label={APP_CONFIG.name}>
                <span className="flex size-8 shrink-0 items-center justify-center rounded-xl bg-primary text-primary-foreground shadow-[inset_0_1px_0_rgb(255_255_255/0.25)]">
                  <LumenMark className="size-4.5" />
                </span>
                <span className="text-base font-semibold tracking-tight group-data-[collapsible=icon]:sr-only">{APP_CONFIG.name}</span>
              </Link>
            </SidebarMenuButton>
          </SidebarMenuItem>
        </SidebarMenu>
        {collapsible !== "none" && (
          <SidebarTrigger className="size-7 shrink-0 rounded-full text-sidebar-foreground/65 hover:text-sidebar-foreground" />
        )}
      </SidebarHeader>
      <SidebarContent className="overflow-x-hidden overflow-y-auto [scrollbar-width:none] group-data-[collapsible=icon]:overflow-y-auto [&::-webkit-scrollbar]:hidden">
        <NavMain items={sidebarItems} />
      </SidebarContent>
      <SidebarFooter>
        <NavUser user={currentUser} />
      </SidebarFooter>
    </Sidebar>
  );
}
