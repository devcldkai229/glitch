"use client";

import { Switch } from "@/components/ui/switch";

/** A settings row with a switch (shared Switch primitive, keyboard + screen-reader friendly). */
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
      <Switch id={id} checked={checked} onCheckedChange={(v) => onChange(Boolean(v))} />
    </div>
  );
}
