"use client";

import { cn } from "@/lib/utils";

export function PreviewStateSwitcher<T extends string>({
  label = "Dev Lab",
  states,
  value,
  onChange,
  formatLabel,
  className,
}: {
  label?: string;
  states: readonly T[];
  value: T;
  onChange: (v: T) => void;
  formatLabel?: (v: T) => string;
  className?: string;
}) {
  return (
    <div
      className={cn(
        "flex max-w-full flex-wrap items-center gap-1",
        className,
      )}
    >
      <span className="text-[9px] uppercase tracking-wide text-glitch-muted">
        {label}
      </span>
      {states.map((state) => {
        const active = value === state;
        return (
          <button
            key={state}
            type="button"
            title={`SIMULATED — ${state}`}
            onClick={() => onChange(state)}
            className={cn(
              "rounded-md px-1.5 py-0.5 text-[9px] font-medium uppercase tracking-wide motion-safe:transition-colors",
              active
                ? "bg-glitch-accent/20 text-glitch-accent"
                : "text-glitch-muted hover:bg-glitch-surface/60 hover:text-glitch-text",
            )}
          >
            {formatLabel
              ? formatLabel(state)
              : state.replaceAll("_", " ")}
          </button>
        );
      })}
    </div>
  );
}
