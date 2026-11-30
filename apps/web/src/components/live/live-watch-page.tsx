"use client";

import { GiftOverlay } from "@/components/live/gift-overlay";
import { GiftTray } from "@/components/live/gift-tray";
import { LiveWatch } from "@/components/live/live-watch";

/** The watch page: player + Flares overlay and gift button, chat (GL-ADR-042). */
export function LiveWatchPage({ id }: { id: string }) {
  return (
    <div className="mx-auto w-full max-w-[90rem] px-4 py-6">
      <LiveWatch id={id} side overlay={GiftOverlay} tray={(b, close) => <GiftTray broadcast={b} onSent={close} />} />
    </div>
  );
}
