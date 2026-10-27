"use client";

import { Pin } from "lucide-react";

import type { SampleMessage } from "@/data/community/types";

export function PinnedMessageBanner({
  pinned,
}: {
  pinned: SampleMessage[];
}) {
  if (pinned.length === 0) return null;
  const first = pinned[0]!;
  const preview =
    first.blocks?.find((b) => b.type === "heading")?.text ??
    first.body.slice(0, 80);

  return (
    <button
      type="button"
      className="flex w-full shrink-0 items-center gap-2 border-b border-glitch-border/60 bg-glitch-surface/30 px-4 py-2 text-left text-xs transition hover:bg-glitch-surface/50"
      onClick={() => {
        document
          .getElementById(`msg-${first.id}`)
          ?.scrollIntoView({ behavior: "smooth", block: "center" });
      }}
    >
      <Pin className="size-3.5 shrink-0 text-glitch-accent" aria-hidden />
      <span className="truncate text-glitch-muted">
        <span className="font-medium text-glitch-text">Pinned</span>
        {" — "}
        {preview}
        {pinned.length > 1 ? ` · +${pinned.length - 1} more` : ""}
      </span>
    </button>
  );
}
