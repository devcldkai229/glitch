"use client";

import { GiftOverlay } from "@/components/live/gift-overlay";
import { GiftTray } from "@/components/live/gift-tray";
import { LiveWatch } from "@/components/live/live-watch";

/** The watch page: player + Flares overlay, chat, and the gift tray (GL-ADR-042). */
export function LiveWatchPage({ id }: { id: string }) {
  return (
    <div className="mx-auto w-full max-w-6xl px-4 py-6">
      <LiveWatch id={id} overlay={GiftOverlay} footer={(b) => <GiftTray broadcast={b} />} />
    </div>
  );
}
