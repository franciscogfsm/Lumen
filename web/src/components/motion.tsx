import * as React from "react";

import { revealCut } from "@/lib/reveal";
import { cn } from "@/lib/utils";

type SvgProps = React.SVGProps<SVGSVGElement>;

const svgBase = {
  viewBox: "0 0 24 24",
  fill: "none",
  stroke: "currentColor",
  strokeLinecap: "round",
  strokeLinejoin: "round",
} as const;

// Same ellipse as the orbit ring (rx 9.5, ry 4 around 12,12), traced by the satellite.
const ORBIT_PATH: React.CSSProperties = {
  offsetPath: "path('M21.5 12a9.5 4 0 1 1-19 0a9.5 4 0 1 1 19 0')",
  offsetRotate: "0deg",
};

// The agent glyph, alive: a breathing core with a satellite running its orbit.
export function ThinkingOrbit({ className, ...props }: SvgProps) {
  return (
    <svg aria-hidden="true" {...svgBase} strokeWidth={1.5} className={cn("size-4", className)} {...props}>
      <ellipse cx="12" cy="12" rx="9.5" ry="4" transform="rotate(-30 12 12)" opacity={0.35} />
      <circle className="lumen-breathe" cx="12" cy="12" r="3" fill="currentColor" fillOpacity={0.25} />
      <g transform="rotate(-30 12 12)">
        <circle className="lumen-satellite" r="1.6" fill="currentColor" stroke="none" style={ORBIT_PATH} />
      </g>
    </svg>
  );
}

// A thin arc that circles whatever it wraps (the tool icon while a call runs).
export function SpinnerArc({ className, ...props }: SvgProps) {
  return (
    <svg aria-hidden="true" {...svgBase} strokeWidth={1.75} className={cn("lumen-spin", className)} {...props}>
      <circle cx="12" cy="12" r="10" opacity={0.15} />
      <path d="M12 2a10 10 0 0 1 10 10" />
    </svg>
  );
}

export function CheckDraw({ className, ...props }: SvgProps) {
  return (
    <svg aria-hidden="true" {...svgBase} strokeWidth={2} className={cn("lumen-pop size-3.5", className)} {...props}>
      <path className="lumen-draw" pathLength={1} d="m5 12.5 4.5 4.5L19 7.5" />
    </svg>
  );
}

export function CrossDraw({ className, ...props }: SvgProps) {
  return (
    <svg aria-hidden="true" {...svgBase} strokeWidth={2} className={cn("lumen-pop size-3.5", className)} {...props}>
      <path className="lumen-draw" pathLength={1} d="M7 7l10 10M17 7 7 17" />
    </svg>
  );
}

// "Thinking…" with a light sweep, led by the orbiting agent glyph.
export function ThinkingIndicator({ label, className }: { label: string; className?: string }) {
  return (
    <div role="status" aria-live="polite" className={cn("lumen-enter flex items-center gap-2 text-xs", className)}>
      <ThinkingOrbit className="size-4 text-foreground/80" />
      <span className="lumen-shimmer font-medium">{label}</span>
    </div>
  );
}

// useTypewriter reveals `text` word by word when `enabled` (a reply that just arrived live).
// It finishes in ~1.4s however long the text is, never slower than ~45 chars/s, and
// resumes from where it was if the text grows (e.g. the full reply replaces a preview).
export function useTypewriter(text: string, enabled: boolean): { shown: string; typing: boolean } {
  const [end, setEnd] = React.useState(() => (enabled ? 0 : text.length));
  const pos = React.useRef(end);
  React.useEffect(() => {
    const reduce = typeof window !== "undefined" && window.matchMedia("(prefers-reduced-motion: reduce)").matches;
    if (!enabled || reduce || pos.current >= text.length) {
      pos.current = text.length;
      setEnd(text.length);
      return;
    }
    const rate = Math.max(45, (text.length - pos.current) / 1.4);
    let last = performance.now();
    let frame = 0;
    const tick = (now: number) => {
      pos.current = Math.min(text.length, pos.current + (rate * (now - last)) / 1000);
      last = now;
      setEnd(revealCut(text, pos.current));
      if (pos.current < text.length) frame = requestAnimationFrame(tick);
    };
    frame = requestAnimationFrame(tick);
    return () => cancelAnimationFrame(frame);
  }, [text, enabled]);
  const shown = end >= text.length ? text : text.slice(0, end);
  return { shown, typing: shown.length < text.length };
}
