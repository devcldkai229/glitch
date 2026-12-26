"use client";

import { GiftOverlay } from "@/components/live/gift-overlay";
import { GiftTray } from "@/components/live/gift-tray";
import { LiveWatch } from "@/components/live/live-watch";

/** The watch page: player + Flares overlay and gift button, chat (GL-ADR-042). */
export function LiveWatchPage({ id }: { id: string }) {
  return (
    <div className="w-full px-3 py-3 sm:px-4 lg:py-4">
      <LiveWatch id={id} side overlay={GiftOverlay} tray={(b, close) => <GiftTray broadcast={b} onSent={close} />} />
    </div>
  );
}
