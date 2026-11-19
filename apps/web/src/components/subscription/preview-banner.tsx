"use client";

import { cn } from "@/lib/utils";

/** Quiet one-line demo notice — consumer pages, not a hero warning. */
export function PreviewBanner({
  children,
  className,
}: {
  children?: React.ReactNode;
  className?: string;
}) {
  return (
    <p
      role="status"
      className={cn(
        "text-[12px] leading-relaxed text-glitch-muted",
        className,
      )}
    >
      {children ?? (
        <>
          Demo membership preview · sample prices · no real payments
        </>
      )}
    </p>
  );
}
