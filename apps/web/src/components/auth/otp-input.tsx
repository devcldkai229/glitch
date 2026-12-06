"use client";

import {
  useCallback,
  useRef,
  type ClipboardEvent,
  type KeyboardEvent,
} from "react";

import { cn } from "@/lib/utils";
import { useT } from "@/i18n/provider";

const LENGTH = 6;

export function OtpInput({
  value,
  onChange,
  disabled,
  error,
  id = "otp",
}: {
  value: string;
  onChange: (next: string) => void;
  disabled?: boolean;
  error?: boolean;
  id?: string;
}) {
  const t = useT();
  const digits = Array.from({ length: LENGTH }, (_, i) => value[i] ?? "");
  const refs = useRef<(HTMLInputElement | null)[]>([]);

  const setDigit = useCallback(
    (index: number, char: string) => {
      const clean = char.replace(/\D/g, "").slice(-1);
      const next = digits.map((d, i) => (i === index ? clean : d));
      const joined = next.join("").slice(0, LENGTH);
      onChange(joined);
      if (clean && index < LENGTH - 1) {
        refs.current[index + 1]?.focus();
      }
    },
    [digits, onChange],
  );

  const onKeyDown = (index: number, e: KeyboardEvent<HTMLInputElement>) => {
    if (e.key === "Backspace") {
      e.preventDefault();
      if (digits[index]) {
        setDigit(index, "");
      } else if (index > 0) {
        refs.current[index - 1]?.focus();
        setDigit(index - 1, "");
      }
    } else if (e.key === "ArrowLeft" && index > 0) {
      refs.current[index - 1]?.focus();
    } else if (e.key === "ArrowRight" && index < LENGTH - 1) {
      refs.current[index + 1]?.focus();
    }
  };

  const onPaste = (e: ClipboardEvent<HTMLInputElement>) => {
    e.preventDefault();
    const pasted = e.clipboardData
      .getData("text")
      .replace(/\D/g, "")
      .slice(0, LENGTH);
    if (!pasted) return;
    onChange(pasted);
    const focusIdx = Math.min(pasted.length, LENGTH - 1);
    refs.current[focusIdx]?.focus();
  };

  return (
    <div
      role="group"
      aria-labelledby={`${id}-label`}
      className="flex justify-between gap-2 sm:gap-3"
    >
      <span id={`${id}-label`} className="sr-only">
        {t("misc.otpLabel")}
      </span>
      {digits.map((digit, i) => (
        <input
          key={i}
          ref={(el) => {
            refs.current[i] = el;
          }}
          type="text"
          inputMode="numeric"
          autoComplete={i === 0 ? "one-time-code" : "off"}
          maxLength={1}
          value={digit}
          disabled={disabled}
          aria-invalid={error || undefined}
          aria-label={`Digit ${i + 1} of ${LENGTH}`}
          onChange={(e) => setDigit(i, e.target.value)}
          onKeyDown={(e) => onKeyDown(i, e)}
          onPaste={onPaste}
          onFocus={(e) => e.target.select()}
          className={cn(
            "h-12 w-10 rounded-lg border bg-glitch-surface text-center font-mono text-lg text-glitch-text outline-none transition-colors sm:h-14 sm:w-12 sm:text-xl",
            "border-glitch-border focus-visible:border-glitch-accent focus-visible:ring-2 focus-visible:ring-glitch-accent/40",
            error && "border-destructive ring-2 ring-destructive/30",
            disabled && "opacity-50",
          )}
        />
      ))}
    </div>
  );
}
