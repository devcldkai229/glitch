"use client";

import type { FeatureKey, PlanEntitlementRecord } from "@/data/subscription/types";
import { formatQuota, formatStorageMb } from "@/lib/subscription/format";
import { cn } from "@/lib/utils";

const LABELS: Partial<Record<FeatureKey, string>> = {
  "community.owned_max": "Owned communities",
  "community.member_limit": "Member capacity",
  "community.channel_max": "Channels",
  "message.attachment_max_mb": "Attachment size",
  "upload.storage_mb_month": "Storage / month",
  "ai.tokens_month": "AI tokens / month",
  "media.live_minutes_month": "Live minutes / month",
};

function fmt(key: FeatureKey, limit: number | null, availability: string) {
  if (availability === "PLANNED") return "Planned";
  if (limit === null) return "—";
  if (key.includes("_mb") || key.endsWith(".mb")) return formatStorageMb(limit);
  return formatQuota(limit);
}

export function EntitlementComparison({
  leftName,
  rightName,
  left,
  right,
  selected = "right",
}: {
  leftName: string;
  rightName: string;
  left: PlanEntitlementRecord[];
  right: PlanEntitlementRecord[];
  selected?: "left" | "right";
}) {
  const keys = [
    ...new Set([...left, ...right].map((e) => e.featureKey)),
  ] as FeatureKey[];

  return (
    <div className="overflow-hidden rounded-2xl border border-glitch-border/70">
      <div className="grid grid-cols-[1.2fr_1fr_1fr] border-b border-glitch-border/60 bg-glitch-surface px-4 py-3 text-[11px] text-glitch-muted">
        <span>Capability</span>
        <span className={cn(selected === "left" && "text-glitch-accent")}>
          {leftName}
        </span>
        <span className={cn(selected === "right" && "text-glitch-accent")}>
          {rightName}
        </span>
      </div>
      <ul>
        {keys.map((key) => {
          const l = left.find((e) => e.featureKey === key);
          const r = right.find((e) => e.featureKey === key);
          return (
            <li
              key={key}
              className="grid grid-cols-[1.2fr_1fr_1fr] border-b border-glitch-border/40 px-4 py-3 text-sm last:border-0"
            >
              <span className="text-glitch-text">
                {LABELS[key] ?? key}
              </span>
              <span className="text-glitch-muted">
                {l
                  ? fmt(key, l.quotaLimit, l.availability)
                  : "—"}
              </span>
              <span className="text-glitch-text">
                {r
                  ? fmt(key, r.quotaLimit, r.availability)
                  : "—"}
              </span>
            </li>
          );
        })}
      </ul>
    </div>
  );
}
