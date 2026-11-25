import { cn } from "@/lib/utils";
import {
  statusMeta,
  toneClasses,
  toneDot,
  type StatusDomain,
  type Tone,
} from "@/lib/status";

export function StatusBadge({
  domain,
  value,
  dot = false,
  className,
}: {
  domain: StatusDomain;
  value: string;
  dot?: boolean;
  className?: string;
}) {
  const meta = statusMeta(domain, value);
  // With a dot it's a state (running, paused…): a calm neutral pill where only the dot carries
  // color, and the dot pings while the state is live. Without a dot (severity) it keeps the fill.
  if (dot) {
    return (
      <span
        className={cn(
          "inline-flex items-center gap-1.5 rounded-full border border-border/80 bg-background/60 px-2 py-0.5 font-medium text-foreground/85 text-xs whitespace-nowrap",
          className,
        )}
      >
        <span
          className={cn(
            "size-1.5 rounded-full",
            meta.tone === "rose" ? "bg-rose-500" : toneDot[meta.tone],
            meta.tone === "blue" && "animate-pulse",
          )}
        />
        {meta.label}
      </span>
    );
  }
  return (
    <span
      className={cn(
        "inline-flex items-center gap-1.5 rounded-md border px-2 py-0.5 text-xs font-medium whitespace-nowrap",
        toneClasses[meta.tone],
        className,
      )}
    >
      {meta.label}
    </span>
  );
}

export function ToneDot({ tone }: { tone: Tone }) {
  return <span className={cn("size-2 rounded-full", toneDot[tone])} />;
}
