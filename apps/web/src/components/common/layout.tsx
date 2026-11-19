import type { LucideIcon } from "lucide-react";
import type { ReactNode } from "react";

import { cn } from "@/lib/utils";

/** Page title block: icon tile, title, one-line subtitle, actions on the right. */
export function PageHeader({
  icon: Icon,
  title,
  subtitle,
  actions,
  className,
}: {
  icon?: LucideIcon;
  title: string;
  subtitle?: string;
  actions?: ReactNode;
  className?: string;
}) {
  return (
    <header className={cn("flex flex-wrap items-center gap-4", className)}>
      {Icon ? (
        <span aria-hidden className="grid size-11 place-items-center rounded-2xl bg-glitch-accent/12 text-glitch-accent ring-1 ring-glitch-accent/20">
          <Icon className="size-5" />
        </span>
      ) : null}
      <div className="min-w-0 flex-1">
        <h1 className="truncate font-display text-xl font-semibold tracking-tight text-glitch-text sm:text-2xl">{title}</h1>
        {subtitle ? <p className="mt-0.5 text-sm text-glitch-muted">{subtitle}</p> : null}
      </div>
      {actions ? <div className="flex items-center gap-2">{actions}</div> : null}
    </header>
  );
}

/** A settings group: icon + heading + short hint, then its rows in a card. */
export function SettingsSection({
  icon: Icon,
  title,
  description,
  children,
  footer,
  className,
}: {
  icon?: LucideIcon;
  title: string;
  description?: string;
  children: ReactNode;
  footer?: ReactNode;
  className?: string;
}) {
  return (
    <section className={cn("overflow-hidden rounded-2xl border border-glitch-border/70 bg-glitch-surface", className)}>
      <div className="flex items-start gap-3 border-b border-glitch-border/60 px-5 py-4">
        {Icon ? (
          <span aria-hidden className="mt-0.5 grid size-8 shrink-0 place-items-center rounded-xl bg-glitch-surface-2 text-glitch-muted">
            <Icon className="size-4" />
          </span>
        ) : null}
        <div className="min-w-0">
          <h2 className="text-sm font-semibold text-glitch-text">{title}</h2>
          {description ? <p className="mt-0.5 text-xs text-glitch-muted">{description}</p> : null}
        </div>
      </div>
      <div className="divide-y divide-glitch-border/50">{children}</div>
      {footer ? <div className="border-t border-glitch-border/60 bg-glitch-surface-2/40 px-5 py-3">{footer}</div> : null}
    </section>
  );
}

/** One row of a SettingsSection: label + hint on the left, control on the right. */
export function SettingsRow({
  label,
  hint,
  control,
  htmlFor,
}: {
  label: string;
  hint?: string;
  control: ReactNode;
  htmlFor?: string;
}) {
  return (
    <div className="flex items-center justify-between gap-4 px-5 py-3.5">
      <div className="min-w-0">
        <label htmlFor={htmlFor} className="text-sm font-medium text-glitch-text">
          {label}
        </label>
        {hint ? <p className="mt-0.5 text-xs text-glitch-muted">{hint}</p> : null}
      </div>
      <div className="shrink-0">{control}</div>
    </div>
  );
}

/** Usage meter: label, "used / limit", coloured bar (green → amber → red). */
export function UsageMeter({ label, used, limit, unit }: { label: string; used: number; limit: number | null; unit?: string }) {
  const pct = limit && limit > 0 ? Math.min(100, Math.round((used / limit) * 100)) : 0;
  const tone = pct >= 90 ? "bg-glitch-danger" : pct >= 70 ? "bg-glitch-warning" : "bg-glitch-success";
  const fmt = (n: number) => n.toLocaleString();
  return (
    <div className="space-y-2">
      <div className="flex items-baseline justify-between gap-3 text-sm">
        <span className="font-medium text-glitch-text">{label}</span>
        <span className="tabular-nums text-glitch-muted">
          {fmt(used)}
          {limit !== null ? ` / ${fmt(limit)}` : ""}
          {unit ? ` ${unit}` : ""}
          {limit === null ? " · unlimited" : ""}
        </span>
      </div>
      <div className="h-2 overflow-hidden rounded-full bg-glitch-surface-2" role="meter" aria-valuenow={pct} aria-valuemin={0} aria-valuemax={100} aria-label={label}>
        <div className={cn("h-full rounded-full transition-[width] duration-500", limit === null ? "bg-glitch-accent/40" : tone)} style={{ width: `${limit === null ? 100 : pct}%` }} />
      </div>
    </div>
  );
}

/** Small stat tile. */
export function StatTile({ icon: Icon, label, value, hint }: { icon: LucideIcon; label: string; value: ReactNode; hint?: string }) {
  return (
    <div className="flex items-start gap-3 rounded-2xl border border-glitch-border/70 bg-glitch-surface p-4">
      <span aria-hidden className="grid size-9 shrink-0 place-items-center rounded-xl bg-glitch-accent/10 text-glitch-accent">
        <Icon className="size-4" />
      </span>
      <div className="min-w-0">
        <p className="text-xs text-glitch-muted">{label}</p>
        <p className="mt-0.5 font-display text-lg font-semibold text-glitch-text">{value}</p>
        {hint ? <p className="mt-0.5 text-xs text-glitch-muted">{hint}</p> : null}
      </div>
    </div>
  );
}
