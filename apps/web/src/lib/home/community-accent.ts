import { cn } from "@/lib/utils";

/** Distinct lettermark surfaces — avoid identical community cards. */
const ACCENT_CLASS: Record<string, string> = {
  workshop:
    "from-sky-500/25 via-glitch-surface to-glitch-bg text-sky-200 ring-sky-500/30",
  arcade:
    "from-violet-500/25 via-glitch-surface to-glitch-bg text-violet-200 ring-violet-500/30",
  lab: "from-emerald-500/20 via-glitch-surface to-glitch-bg text-emerald-200 ring-emerald-500/30",
  design:
    "from-amber-500/25 via-glitch-surface to-glitch-bg text-amber-100 ring-amber-500/30",
  open: "from-cyan-500/20 via-glitch-surface to-glitch-bg text-cyan-100 ring-cyan-500/30",
  indie:
    "from-fuchsia-500/20 via-glitch-surface to-glitch-bg text-fuchsia-100 ring-fuchsia-500/30",
  applied:
    "from-indigo-500/25 via-glitch-surface to-glitch-bg text-indigo-100 ring-indigo-500/30",
};

/** Left-edge accent strip for announcements / highlights. */
const EDGE_CLASS: Record<string, string> = {
  workshop: "bg-sky-400/80",
  arcade: "bg-violet-400/80",
  lab: "bg-emerald-400/80",
  design: "bg-amber-400/80",
  open: "bg-cyan-400/80",
  indie: "bg-fuchsia-400/80",
  applied: "bg-indigo-400/80",
};

/** Soft ambient tint on hover / featured surfaces. */
const TINT_CLASS: Record<string, string> = {
  workshop: "hover:bg-sky-500/[0.06]",
  arcade: "hover:bg-violet-500/[0.07]",
  lab: "hover:bg-emerald-500/[0.06]",
  design: "hover:bg-amber-500/[0.06]",
  open: "hover:bg-cyan-500/[0.06]",
  indie: "hover:bg-fuchsia-500/[0.06]",
  applied: "hover:bg-indigo-500/[0.06]",
};

const UNREAD_DOT: Record<string, string> = {
  workshop: "bg-sky-400",
  arcade: "bg-violet-400",
  lab: "bg-emerald-400",
  design: "bg-amber-400",
  open: "bg-cyan-400",
  indie: "bg-fuchsia-400",
  applied: "bg-indigo-400",
};

export function communityAccentClass(accent: string): string {
  return cn(
    "bg-gradient-to-br ring-1",
    ACCENT_CLASS[accent] ??
      "from-glitch-accent/20 via-glitch-surface to-glitch-bg text-glitch-accent ring-glitch-accent/25",
  );
}

export function communityEdgeClass(accent: string): string {
  return EDGE_CLASS[accent] ?? "bg-glitch-accent/70";
}

export function communityTintClass(accent: string): string {
  return TINT_CLASS[accent] ?? "hover:bg-glitch-accent/[0.05]";
}

export function communityUnreadDotClass(accent: string): string {
  return UNREAD_DOT[accent] ?? "bg-glitch-accent";
}
