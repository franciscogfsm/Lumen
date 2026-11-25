import type * as React from "react";

// Lumen glyph set: 24px grid, 1.5 stroke, one softly tinted shape per icon.
export type GlyphIcon = React.ComponentType<React.SVGProps<SVGSVGElement>>;

const tint = { fill: "currentColor", fillOpacity: 0.18, stroke: "none" } as const;
const solid = { fill: "currentColor", stroke: "none" } as const;

function glyph(name: string, body: React.ReactNode): GlyphIcon {
  const Glyph = (props: React.SVGProps<SVGSVGElement>) => (
    // biome-ignore lint/a11y/noSvgWithoutTitle: decorative unless the caller passes aria-label (then it is named)
    <svg
      viewBox="0 0 24 24"
      width={24}
      height={24}
      fill="none"
      stroke="currentColor"
      strokeWidth={1.5}
      strokeLinecap="round"
      strokeLinejoin="round"
      aria-hidden={props["aria-label"] ? undefined : true}
      {...props}
    >
      {body}
    </svg>
  );
  Glyph.displayName = name;
  return Glyph;
}

export const LumenMark = glyph(
  "LumenMark",
  <>
    <circle cx="12" cy="12" r="9.25" />
    <path {...solid} d="M12 2.75a9.25 9.25 0 0 1 0 18.5a5.25 9.25 0 0 0 0-18.5Z" />
  </>,
);

export const AgentGlyph = glyph(
  "AgentGlyph",
  <>
    <ellipse cx="12" cy="12" rx="9.5" ry="4" transform="rotate(-30 12 12)" />
    <circle {...tint} cx="12" cy="12" r="3" />
    <circle cx="12" cy="12" r="3" />
    <circle {...solid} cx="20.23" cy="7.25" r="1.4" />
  </>,
);

export const DashboardGlyph = glyph(
  "DashboardGlyph",
  <>
    <rect {...tint} x="3" y="3" width="8" height="10" rx="2.5" />
    <rect x="3" y="3" width="8" height="10" rx="2.5" />
    <rect x="13" y="3" width="8" height="6" rx="2.5" />
    <rect x="13" y="11" width="8" height="10" rx="2.5" />
    <rect x="3" y="15" width="8" height="6" rx="2.5" />
  </>,
);

export const ChatGlyph = glyph(
  "ChatGlyph",
  <>
    <path
      {...tint}
      d="M20 11.5c0 4-3.6 7-8 7-1.1 0-2.2-.2-3.1-.6L4 19.5l1.3-3.6C4.5 14.7 4 13.2 4 11.5c0-4 3.6-7 8-7s8 3 8 7Z"
    />
    <path d="M20 11.5c0 4-3.6 7-8 7-1.1 0-2.2-.2-3.1-.6L4 19.5l1.3-3.6C4.5 14.7 4 13.2 4 11.5c0-4 3.6-7 8-7s8 3 8 7Z" />
    <path d="M9 11.5h6" />
  </>,
);

export const TargetGlyph = glyph(
  "TargetGlyph",
  <>
    <circle cx="12" cy="12" r="7.5" />
    <circle {...tint} cx="12" cy="12" r="2.5" />
    <circle cx="12" cy="12" r="2.5" />
    <path d="M12 2v3M12 19v3M2 12h3M19 12h3" />
  </>,
);

export const FindingGlyph = glyph(
  "FindingGlyph",
  <>
    <path {...tint} d="M12 2.8 20 7.4v9.2L12 21.2 4 16.6V7.4Z" />
    <path d="M12 2.8 20 7.4v9.2L12 21.2 4 16.6V7.4Z" />
    <path d="M12 8v4.8" />
    <circle {...solid} cx="12" cy="16" r="1" />
  </>,
);

export const TrafficGlyph = glyph("TrafficGlyph", <path d="M2 12h3l2.5-6 4 12 3-9 2 3H22" />);

export const TerminalGlyph = glyph(
  "TerminalGlyph",
  <>
    <rect {...tint} x="3" y="4" width="18" height="16" rx="3" />
    <rect x="3" y="4" width="18" height="16" rx="3" />
    <path d="m7 10 2.5 2L7 14M12 14.5h4" />
  </>,
);

export const RecordingGlyph = glyph(
  "RecordingGlyph",
  <>
    <circle {...solid} cx="12" cy="12" r="2.6" />
    <path d="M7.4 7.4a6.5 6.5 0 0 0 0 9.2M16.6 7.4a6.5 6.5 0 0 1 0 9.2M4.6 4.6a10.5 10.5 0 0 0 0 14.8M19.4 4.6a10.5 10.5 0 0 1 0 14.8" />
  </>,
);

export const AssetsGlyph = glyph(
  "AssetsGlyph",
  <>
    <circle {...tint} cx="12" cy="5" r="2.5" />
    <circle cx="12" cy="5" r="2.5" />
    <circle cx="5" cy="18" r="2.5" />
    <circle cx="19" cy="18" r="2.5" />
    <path d="M10.8 7.2 6.2 15.8M13.2 7.2l4.6 8.6M7.5 18h9" />
  </>,
);

export const SyncGlyph = glyph(
  "SyncGlyph",
  <>
    <path d="M20 12a8 8 0 0 1-13.7 5.6M4 12a8 8 0 0 1 13.7-5.6M18 3v3.8h-3.8M6 21v-3.8h3.8" />
    <circle {...tint} cx="12" cy="12" r="2.5" />
  </>,
);

export const WorkspaceGlyph = glyph(
  "WorkspaceGlyph",
  <>
    <path {...tint} d="m12 3 9 5-9 5-9-5Z" />
    <path d="m12 3 9 5-9 5-9-5ZM3 12.5l9 5 9-5M3 16.5l9 5 9-5" />
  </>,
);

export const ModelGlyph = glyph(
  "ModelGlyph",
  <>
    <rect {...tint} x="6" y="6" width="12" height="12" rx="3" />
    <rect x="6" y="6" width="12" height="12" rx="3" />
    <rect x="9.5" y="9.5" width="5" height="5" rx="1" />
    <path d="M9 3v3M15 3v3M9 18v3M15 18v3M3 9h3M3 15h3M18 9h3M18 15h3" />
  </>,
);

export const BridgeGlyph = glyph(
  "BridgeGlyph",
  <>
    <rect x="2.5" y="8.5" width="7" height="7" rx="2" />
    <rect {...tint} x="14.5" y="8.5" width="7" height="7" rx="2" />
    <rect x="14.5" y="8.5" width="7" height="7" rx="2" />
    <path d="M9.5 12h5" />
  </>,
);

export const SkillGlyph = glyph(
  "SkillGlyph",
  <>
    <path {...tint} d="M11 3c.7 4.3 3.7 7.3 8 8-4.3.7-7.3 3.7-8 8-.7-4.3-3.7-7.3-8-8 4.3-.7 7.3-3.7 8-8Z" />
    <path d="M11 3c.7 4.3 3.7 7.3 8 8-4.3.7-7.3 3.7-8 8-.7-4.3-3.7-7.3-8-8 4.3-.7 7.3-3.7 8-8Z" />
    <path
      {...solid}
      d="M19 16.5c.25 1.3 1.2 2.25 2.5 2.5-1.3.25-2.25 1.2-2.5 2.5-.25-1.3-1.2-2.25-2.5-2.5 1.3-.25 2.25-1.2 2.5-2.5Z"
    />
  </>,
);

export const ToolkitGlyph = glyph(
  "ToolkitGlyph",
  <>
    <rect {...tint} x="3" y="8" width="18" height="12" rx="2.5" />
    <rect x="3" y="8" width="18" height="12" rx="2.5" />
    <path d="M9 8V6a1.5 1.5 0 0 1 1.5-1.5h3A1.5 1.5 0 0 1 15 6v2M3 13h18M10.5 13v2h3v-2" />
  </>,
);

export const BellGlyph = glyph(
  "BellGlyph",
  <>
    <path {...tint} d="M6 16v-5a6 6 0 0 1 12 0v5l1.5 2h-15Z" />
    <path d="M6 16v-5a6 6 0 0 1 12 0v5l1.5 2h-15ZM10 20.5a2 2 0 0 0 4 0" />
    <circle {...solid} cx="18.5" cy="5.5" r="2" />
  </>,
);

export const ShieldGlyph = glyph(
  "ShieldGlyph",
  <>
    <path {...tint} d="M12 3l7.5 3v5.5c0 4.5-3.2 8.2-7.5 9.5-4.3-1.3-7.5-5-7.5-9.5V6Z" />
    <path d="M12 3l7.5 3v5.5c0 4.5-3.2 8.2-7.5 9.5-4.3-1.3-7.5-5-7.5-9.5V6ZM9 10.5h6M10 14h4" />
  </>,
);

export const BlockGlyph = glyph(
  "BlockGlyph",
  <>
    <circle {...tint} cx="12" cy="12" r="8.5" />
    <circle cx="12" cy="12" r="8.5" />
    <path d="m6 6 12 12" />
  </>,
);

export const ApprovalGlyph = glyph(
  "ApprovalGlyph",
  <>
    <rect {...tint} x="5" y="3" width="14" height="18" rx="3" />
    <rect x="5" y="3" width="14" height="18" rx="3" />
    <path d="M9 7.5h6M9 13l2 2 4-4.5" />
  </>,
);

export const LogGlyph = glyph(
  "LogGlyph",
  <>
    <circle {...solid} cx="5" cy="6" r="1.2" />
    <circle {...solid} cx="5" cy="12" r="1.2" />
    <circle {...solid} cx="5" cy="18" r="1.2" />
    <path d="M9 6h11M9 12h8M9 18h10" />
  </>,
);

export const SlidersGlyph = glyph(
  "SlidersGlyph",
  <>
    <path d="M4 7h9M17 7h3M4 17h3M11 17h9" />
    <circle {...tint} cx="15" cy="7" r="2" />
    <circle cx="15" cy="7" r="2" />
    <circle cx="9" cy="17" r="2" />
  </>,
);
