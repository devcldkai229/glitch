"use client";

import {
  HardDrive,
  Hash,
  Image as ImageIcon,
  UsersRound,
} from "lucide-react";

import { cn } from "@/lib/utils";

type Meter = {
  key: string;
  label: string;
  icon: typeof UsersRound;
  consumed: number;
  freeLimit: number;
  proLimit: number;
  format?: (n: number) => string;
};

function fmtMb(n: number) {
  if (n >= 1024) return `${(n / 1024).toFixed(n % 1024 === 0 ? 0 : 1)} GB`;
  return `${n} MB`;
}

export function CommunityCapacityPreview({
  selected,
  membersConsumed,
  channelsConsumed,
  attachmentFreeMb = 10,
  attachmentProMb = 100,
  storageFreeMb = 1024,
  storageProMb = 51_200,
  storageConsumed = 0,
}: {
  selected: "FREE" | "PRO";
  membersConsumed: number;
  channelsConsumed: number;
  attachmentFreeMb?: number;
  attachmentProMb?: number;
  storageFreeMb?: number;
  storageProMb?: number;
  storageConsumed?: number;
}) {
  const meters: Meter[] = [
    {
      key: "members",
      label: "Members",
      icon: UsersRound,
      consumed: membersConsumed,
      freeLimit: 500,
      proLimit: 50_000,
    },
    {
      key: "channels",
      label: "Channels",
      icon: Hash,
      consumed: channelsConsumed,
      freeLimit: 100,
      proLimit: 500,
    },
    {
      key: "attach",
      label: "Attachment max",
      icon: ImageIcon,
      consumed: selected === "PRO" ? attachmentProMb : attachmentFreeMb,
      freeLimit: attachmentFreeMb,
      proLimit: attachmentProMb,
      format: fmtMb,
    },
    {
      key: "storage",
      label: "Storage / month",
      icon: HardDrive,
      consumed: storageConsumed,
      freeLimit: storageFreeMb,
      proLimit: storageProMb,
      format: fmtMb,
    },
  ];

  return (
    <div className="rounded-2xl border border-glitch-border/60 bg-[#0e1117] p-4 sm:p-5">
      <p className="text-[12px] text-glitch-muted">Community capacity preview</p>
      <p className="font-display mt-0.5 text-xl font-semibold text-glitch-text">
        {selected === "PRO" ? "With Community Pro" : "On Community Free"}
      </p>
      <ul className="mt-4 space-y-3">
        {meters.map((m) => {
          const limit = selected === "PRO" ? m.proLimit : m.freeLimit;
          const isCapFeature = m.key === "attach";
          const displayConsumed = isCapFeature ? limit : m.consumed;
          const ratio = isCapFeature
            ? 1
            : Math.min(1, displayConsumed / Math.max(limit, 1));
          const Icon = m.icon;
          const fmt = m.format ?? ((n: number) => n.toLocaleString());
          return (
            <li key={m.key}>
              <div className="mb-1.5 flex items-center justify-between gap-2 text-[13px]">
                <span className="flex items-center gap-1.5 text-glitch-text">
                  <Icon className="size-3.5 text-glitch-muted" aria-hidden />
                  {m.label}
                </span>
                <span
                  key={`${m.key}-${limit}`}
                  className="font-mono text-[12px] text-glitch-muted motion-safe:animate-in motion-safe:fade-in-0 motion-safe:duration-200"
                >
                  {isCapFeature ? (
                    <>
                      {fmt(m.freeLimit)} →{" "}
                      <span className="text-glitch-text">{fmt(m.proLimit)}</span>
                    </>
                  ) : (
                    <>
                      {fmt(displayConsumed)} /{" "}
                      <span className="text-glitch-text">{fmt(limit)}</span>
                    </>
                  )}
                </span>
              </div>
              <div className="h-1.5 overflow-hidden rounded-full bg-white/5">
                <div
                  className={cn(
                    "h-full rounded-full bg-glitch-accent motion-safe:transition-[width] motion-safe:duration-200",
                  )}
                  style={{ width: `${Math.round(ratio * 100)}%` }}
                />
              </div>
              {!isCapFeature ? (
                <p className="mt-1 text-[11px] text-glitch-muted">
                  Free {fmt(m.freeLimit)} → Pro {fmt(m.proLimit)} · usage stays{" "}
                  {fmt(m.consumed)}
                </p>
              ) : null}
            </li>
          );
        })}
      </ul>
      <p className="mt-4 text-[12px] text-glitch-muted">
        Live minutes and community AI pool stay Planned — not sold as live
        capabilities here.
      </p>
    </div>
  );
}
