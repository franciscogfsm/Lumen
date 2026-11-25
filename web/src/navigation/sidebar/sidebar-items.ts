import {
  AgentGlyph,
  ApprovalGlyph,
  AssetsGlyph,
  BellGlyph,
  BlockGlyph,
  BridgeGlyph,
  ChatGlyph,
  DashboardGlyph,
  FindingGlyph,
  type GlyphIcon,
  LogGlyph,
  ModelGlyph,
  RecordingGlyph,
  ShieldGlyph,
  SkillGlyph,
  SlidersGlyph,
  SyncGlyph,
  TargetGlyph,
  TerminalGlyph,
  ToolkitGlyph,
  TrafficGlyph,
  WorkspaceGlyph,
} from "@/components/icons/glyphs";

import { t } from "@/i18n";

export type NavBadge = "new" | "soon";

export interface NavSubItem {
  id: string;
  title: string;
  url: string;
  icon?: GlyphIcon;
  badge?: NavBadge;
  disabled?: boolean;
  newTab?: boolean;
}

interface NavItemBase {
  id: string;
  title: string;
  icon?: GlyphIcon;
  badge?: NavBadge;
  disabled?: boolean;
  newTab?: boolean;
}

export interface NavMainLinkItem extends NavItemBase {
  url: string;
  subItems?: never;
}

export interface NavMainParentItem extends NavItemBase {
  subItems: NavSubItem[];
}

export type NavMainItem = NavMainLinkItem | NavMainParentItem;

export interface NavGroup {
  id: number;
  label?: string;
  items: NavMainItem[];
}

export const sidebarItems: NavGroup[] = [
  {
    id: 1,
    label: t("Functions"),
    items: [
      { id: "dashboard", title: t("Dashboard"), url: "/dashboard", icon: DashboardGlyph },
      { id: "chat", title: t("Chat"), url: "/chat", icon: ChatGlyph },
      { id: "tasks", title: t("Tasks"), url: "/function/tasks", icon: TargetGlyph },
      { id: "findings", title: t("Findings"), url: "/function/findings", icon: FindingGlyph },
      { id: "traffic", title: t("Traffic"), url: "/function/traffic", icon: TrafficGlyph },
      { id: "assets", title: t("Assets"), url: "/function/assets", icon: AssetsGlyph },
      { id: "workspace", title: t("Workspace"), url: "/function/workspace", icon: WorkspaceGlyph },
    ],
  },
  {
    id: 2,
    label: t("System"),
    items: [
      {
        id: "records",
        title: t("Activity records"),
        icon: RecordingGlyph,
        subItems: [
          { id: "commands", title: t("Tool Execution"), url: "/function/commands", icon: TerminalGlyph },
          { id: "llm-records", title: t("LLM Recording"), url: "/function/llm-records", icon: RecordingGlyph },
          { id: "logs", title: t("Logs"), url: "/system/logs", icon: LogGlyph },
        ],
      },
      {
        id: "models-tools",
        title: t("Models and tools"),
        icon: ToolkitGlyph,
        subItems: [
          { id: "llm", title: t("LLM"), url: "/system/llm", icon: ModelGlyph },
          { id: "agents", title: t("Agent"), url: "/system/agents", icon: AgentGlyph },
          { id: "mcp", title: t("MCP"), url: "/system/mcp", icon: BridgeGlyph },
          { id: "skills", title: t("Skill"), url: "/system/skills", icon: SkillGlyph },
          { id: "tools", title: t("Tools"), url: "/system/tools", icon: ToolkitGlyph },
        ],
      },
      {
        id: "approval-controls",
        title: t("Approvals and rules"),
        icon: ShieldGlyph,
        subItems: [
          { id: "approvals", title: t("Approval Records"), url: "/system/intercept/approvals", icon: ApprovalGlyph },
          { id: "intercept", title: t("Interception Rules"), url: "/system/intercept", icon: ShieldGlyph },
          { id: "asset-intercept", title: t("Asset Interception"), url: "/system/intercept/assets", icon: BlockGlyph },
        ],
      },
      {
        id: "configuration",
        title: t("Configuration"),
        icon: SlidersGlyph,
        subItems: [
          { id: "settings", title: t("System Settings"), url: "/system/settings", icon: SlidersGlyph },
          { id: "notify", title: t("Notifications"), url: "/system/notify", icon: BellGlyph },
          { id: "sync", title: t("Asset Sync"), url: "/function/sync", icon: SyncGlyph },
        ],
      },
    ],
  },
];
