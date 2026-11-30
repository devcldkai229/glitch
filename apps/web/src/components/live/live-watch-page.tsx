"use client";

import { LiveWatch } from "@/components/live/live-watch";

/** The watch page; M6 adds the Flares overlay and gift tray here. */
export function LiveWatchPage({ id }: { id: string }) {
  return (
    <div className="mx-auto w-full max-w-6xl px-4 py-6">
      <LiveWatch id={id} />
    </div>
  );
}
