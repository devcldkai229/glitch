import { cn } from "@/lib/utils";

export function StatusBadge({
  children,
  tone = "neutral",
  className,
}: {
  children: React.ReactNode;
  tone?: "neutral" | "accent" | "warn" | "danger" | "ok";
  className?: string;
}) {
  return (
    <span
      className={cn(
        "inline-flex items-center rounded-md px-2 py-0.5 text-[11px] font-medium tracking-wide",
        tone === "neutral" && "bg-glitch-surface text-glitch-muted ring-1 ring-glitch-border",
        tone === "accent" && "bg-glitch-accent/15 text-glitch-accent ring-1 ring-glitch-accent/30",
        tone === "warn" && "bg-amber-500/15 text-amber-700 ring-1 ring-amber-500/30 dark:text-amber-200",
        tone === "danger" && "bg-red-500/15 text-red-700 ring-1 ring-red-500/30 dark:text-red-200",
        tone === "ok" && "bg-emerald-500/15 text-emerald-700 ring-1 ring-emerald-500/30 dark:text-emerald-200",
        className,
      )}
    >
      {children}
    </span>
  );
}
