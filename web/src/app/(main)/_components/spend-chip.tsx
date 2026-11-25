"use client";

import { useEffect, useState } from "react";

import { Tooltip, TooltipContent, TooltipTrigger } from "@/components/ui/tooltip";
import { t } from "@/i18n";
import { api } from "@/lib/api";
import { cn } from "@/lib/utils";

type Spend = Awaited<ReturnType<typeof api.llmSpend>>;

const usd = (n = 0) => `$${n < 10 ? n.toFixed(2) : n.toFixed(1)}`;

// Top-bar chip: real spend billed by the provider, refreshed every minute.
export function SpendChip({ className }: { className?: string }) {
  const [spend, setSpend] = useState<Spend | null>(null);

  useEffect(() => {
    const load = () =>
      api
        .llmSpend()
        .then(setSpend)
        .catch(() => setSpend(null));
    load();
    const id = setInterval(load, 60_000);
    return () => clearInterval(id);
  }, []);

  if (!spend?.supported) return null;

  return (
    <Tooltip>
      <TooltipTrigger asChild>
        <div
          className={cn(
            "flex h-10 items-center rounded-full border px-3.5 text-sm font-medium tabular-nums whitespace-nowrap",
            className,
          )}
        >
          {t("{amount} today", { amount: usd(spend.today) })}
        </div>
      </TooltipTrigger>
      <TooltipContent>
        <div className="grid grid-cols-[auto_auto] gap-x-4 gap-y-0.5 tabular-nums">
          <span>{t("Since Lumen started")}</span>
          <span className="text-right">{usd(spend.session)}</span>
          <span>{t("Today (UTC)")}</span>
          <span className="text-right">{usd(spend.today)}</span>
          <span>{t("This month")}</span>
          <span className="text-right">{usd(spend.month)}</span>
        </div>
      </TooltipContent>
    </Tooltip>
  );
}
