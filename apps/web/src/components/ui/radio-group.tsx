"use client";

import { createContext, useContext, type ReactNode } from "react";

import { cn } from "@/lib/utils";

type RadioCtx = {
  value: string;
  onChange: (v: string) => void;
  name: string;
};

const Ctx = createContext<RadioCtx | null>(null);

export function RadioGroup({
  value,
  onValueChange,
  name = "radio",
  className,
  children,
}: {
  value: string;
  onValueChange: (v: string) => void;
  name?: string;
  className?: string;
  children: ReactNode;
}) {
  return (
    <Ctx.Provider value={{ value, onChange: onValueChange, name }}>
      <div role="radiogroup" className={cn("grid gap-2", className)}>
        {children}
      </div>
    </Ctx.Provider>
  );
}

export function RadioGroupItem({
  value,
  id,
  className,
  children,
}: {
  value: string;
  id?: string;
  className?: string;
  children?: ReactNode;
}) {
  const ctx = useContext(Ctx);
  if (!ctx) throw new Error("RadioGroupItem outside RadioGroup");
  const selected = ctx.value === value;
  const inputId = id ?? `${ctx.name}-${value}`;

  return (
    <label
      htmlFor={inputId}
      className={cn(
        "relative flex cursor-pointer items-start gap-3 rounded-xl border px-4 py-3 transition-colors duration-200",
        selected
          ? "border-glitch-accent/50 bg-glitch-accent/10"
          : "border-glitch-border/60 bg-glitch-surface/20 hover:border-glitch-border",
        className,
      )}
    >
      <input
        id={inputId}
        type="radio"
        name={ctx.name}
        value={value}
        checked={selected}
        onChange={() => ctx.onChange(value)}
        className="mt-1 size-4 accent-[var(--glitch-accent,#7c9cff)]"
      />
      <span className="min-w-0 flex-1">{children}</span>
    </label>
  );
}
