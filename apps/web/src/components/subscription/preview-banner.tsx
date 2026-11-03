"use client";

export function PreviewBanner({ children }: { children?: React.ReactNode }) {
  return (
    <div
      role="status"
      className="rounded-lg border border-amber-500/30 bg-amber-500/10 px-3 py-2 text-[12px] leading-relaxed text-amber-100/90"
    >
      {children ?? (
        <>
          Local Membership Studio preview — DEMO PRICING · NOT FINAL. No
          network, cards, or Subscription Service calls.
        </>
      )}
    </div>
  );
}
