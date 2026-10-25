"use client";

import { cn } from "@/lib/utils";

export function ToggleRow({
  id,
  label,
  description,
  checked,
  onChange,
}: {
  id: string;
  label: string;
  description: string;
  checked: boolean;
  onChange: (next: boolean) => void;
}) {
  return (
    <div className="flex items-start justify-between gap-4 border-b border-glitch-border/60 py-4 last:border-0">
      <div className="min-w-0 space-y-1">
        <label htmlFor={id} className="text-sm font-medium text-glitch-text">
          {label}
        </label>
        <p className="text-xs leading-relaxed text-glitch-muted">{description}</p>
      </div>
      <button
        id={id}
        type="button"
        role="switch"
        aria-checked={checked}
        onClick={() => onChange(!checked)}
        className={cn(
          "relative h-7 w-12 shrink-0 rounded-full transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-glitch-accent",
          checked ? "bg-glitch-accent" : "bg-glitch-border",
        )}
      >
        <span
          className={cn(
            "absolute top-0.5 left-0.5 size-6 rounded-full bg-glitch-bg transition-transform",
            checked && "translate-x-5",
          )}
        />
      </button>
    </div>
  );
}
