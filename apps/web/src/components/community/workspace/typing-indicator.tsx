"use client";

import { useEffect, useState } from "react";

import { useT } from "@/i18n/provider";
import { activeTypers, useTypingStore } from "@/stores/typing-store";

/** "Lan is typing…" for a channel; hides itself when nobody types. */
export function TypingIndicator({
  channelId,
  selfId,
  nameOf,
}: {
  channelId: string;
  selfId?: string | null;
  nameOf: (userId: string) => string | undefined;
}) {
  const t = useT();
  const entries = useTypingStore((s) => s.byChannel[channelId]);
  const [now, setNow] = useState(() => Date.now());
  const typers = activeTypers(entries, now, selfId);
  useEffect(() => {
    if (!entries || Object.keys(entries).length === 0) return;
    const id = setInterval(() => setNow(Date.now()), 1_000);
    return () => clearInterval(id);
  }, [entries]);
  if (typers.length === 0) return <div className="h-4" aria-hidden />;
  const names = typers.map((id) => nameOf(id) ?? "…");
  const text =
    names.length === 1
      ? t("typing.one", { name: names[0] })
      : names.length === 2
        ? t("typing.two", { a: names[0], b: names[1] })
        : t("typing.many");
  return (
    <div className="flex h-4 items-center gap-1.5 text-[11px] text-glitch-muted" role="status" aria-live="polite">
      <span className="flex gap-0.5" aria-hidden>
        {[0, 1, 2].map((i) => (
          <span
            key={i}
            className="size-1 animate-bounce rounded-full bg-glitch-muted motion-reduce:animate-none"
            style={{ animationDelay: `${i * 120}ms` }}
          />
        ))}
      </span>
      {text}
    </div>
  );
}
