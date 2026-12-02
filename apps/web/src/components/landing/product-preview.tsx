"use client";

import { useMemo, useState } from "react";
import { Hash, MessageSquare, X } from "lucide-react";

import {
  communityName,
  demoChannels,
  demoMessagesByChannel,
  demoThread,
} from "@/data/landing/product-preview";
import { cn } from "@/lib/utils";
import { useT } from "@/i18n/provider";

export function ProductPreview() {
  const t = useT();
  const [channelId, setChannelId] = useState("build-in-public");
  const [threadOpen, setThreadOpen] = useState(true);

  const channel = useMemo(
    () => demoChannels.find((c) => c.id === channelId) ?? demoChannels[0],
    [channelId],
  );
  const messages = demoMessagesByChannel[channelId] ?? [];

  const categories = useMemo(() => {
    const map = new Map<string, typeof demoChannels>();
    for (const ch of demoChannels) {
      const list = map.get(ch.category) ?? [];
      list.push(ch);
      map.set(ch.category, list);
    }
    return Array.from(map.entries());
  }, []);

  return (
    <div className="overflow-hidden rounded-xl border border-glitch-border bg-glitch-surface shadow-[0_24px_80px_-32px_rgba(0,0,0,0.8)]">
      <div className="flex items-center gap-2 border-b border-glitch-border px-4 py-2.5">
        <span className="size-2.5 rounded-full bg-[#ff5f57]" />
        <span className="size-2.5 rounded-full bg-[#febc2e]" />
        <span className="size-2.5 rounded-full bg-[#28c840]" />
        <span className="ml-3 text-xs text-glitch-muted">
          {t("landing.experience.previewLabel")}
        </span>
      </div>

      <div className="grid min-h-[420px] grid-cols-1 md:grid-cols-[200px_1fr] lg:grid-cols-[200px_1fr_240px]">
        <aside className="border-b border-glitch-border bg-[#10141a] p-3 md:border-r md:border-b-0">
          <p className="mb-3 px-2 font-display text-sm font-semibold text-glitch-text">
            {communityName}
          </p>
          {categories.map(([category, channels]) => (
            <div key={category} className="mb-3">
              <p className="mb-1 px-2 text-[10px] font-medium tracking-[0.14em] text-glitch-muted uppercase">
                {t(`landingDemo.channels.${channels[0]?.id}.category`)}
              </p>
              <ul className="space-y-0.5">
                {channels.map((ch) => (
                  <li key={ch.id}>
                    <button
                      type="button"
                      onClick={() => {
                        setChannelId(ch.id);
                        setThreadOpen(ch.id === "build-in-public");
                      }}
                      className={cn(
                        "flex w-full items-center gap-1.5 rounded-md px-2 py-1.5 text-left text-sm transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-glitch-accent",
                        ch.id === channelId
                          ? "bg-glitch-accent/15 text-glitch-text"
                          : "text-glitch-muted hover:bg-white/5 hover:text-glitch-text",
                      )}
                    >
                      <Hash className="size-3.5 shrink-0 opacity-70" />
                      {ch.name}
                    </button>
                  </li>
                ))}
              </ul>
            </div>
          ))}
        </aside>

        <div className="flex min-h-[320px] flex-col">
          <div className="border-b border-glitch-border px-4 py-3">
            <div className="flex items-center gap-2">
              <Hash className="size-4 text-glitch-muted" />
              <h3 className="font-medium text-glitch-text">{channel.name}</h3>
            </div>
            <p className="mt-1 text-xs text-glitch-muted">{t(`landingDemo.channels.${channel.id}.topic`)}</p>
          </div>

          <ul className="flex-1 space-y-4 overflow-y-auto p-4">
            {messages.map((msg) => (
              <li key={msg.id} className="group flex gap-3">
                <div className="relative">
                  <div className="flex size-9 items-center justify-center rounded-full bg-[#1c222c] text-xs font-medium text-glitch-text">
                    {msg.initials}
                  </div>
                  {msg.online ? (
                    <span
                      className="absolute right-0 bottom-0 size-2.5 rounded-full border-2 border-glitch-surface bg-emerald-400"
                      aria-hidden
                    />
                  ) : null}
                </div>
                <div className="min-w-0 flex-1">
                  <div className="flex flex-wrap items-baseline gap-2">
                    <span className="text-sm font-medium text-glitch-text">
                      {msg.author}
                    </span>
                    <time className="text-xs text-glitch-muted">{msg.time}</time>
                  </div>
                  <p className="mt-0.5 text-sm leading-relaxed text-glitch-muted">
                    {t(`landingDemo.messages.${msg.id}`)}
                  </p>
                  {msg.threadReplies ? (
                    <button
                      type="button"
                      onClick={() => setThreadOpen(true)}
                      className="mt-2 inline-flex items-center gap-1.5 text-xs text-glitch-accent hover:underline focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-glitch-accent"
                    >
                      <MessageSquare className="size-3.5" />
                      {msg.threadReplies} replies
                    </button>
                  ) : null}
                </div>
              </li>
            ))}
          </ul>
        </div>

        {threadOpen && channelId === "build-in-public" ? (
          <aside className="hidden border-l border-glitch-border bg-[#10141a] lg:flex lg:flex-col">
            <div className="flex items-center justify-between border-b border-glitch-border px-3 py-3">
              <p className="text-xs font-medium text-glitch-text">
                {t("landingDemo.threadTitle")}
              </p>
              <button
                type="button"
                onClick={() => setThreadOpen(false)}
                className="rounded p-1 text-glitch-muted hover:text-glitch-text focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-glitch-accent"
                aria-label={t("landing.experience.closeThread")}
              >
                <X className="size-4" />
              </button>
            </div>
            <ul className="space-y-3 p-3">
              {demoThread.replies.map((reply) => (
                <li key={reply.id} className="flex gap-2">
                  <div className="flex size-7 shrink-0 items-center justify-center rounded-full bg-[#1c222c] text-[10px] font-medium">
                    {reply.initials}
                  </div>
                  <div>
                    <div className="flex items-baseline gap-2">
                      <span className="text-xs font-medium text-glitch-text">
                        {reply.author}
                      </span>
                      <time className="text-[10px] text-glitch-muted">
                        {reply.time}
                      </time>
                    </div>
                    <p className="mt-0.5 text-xs leading-relaxed text-glitch-muted">
                      {t(`landingDemo.messages.${reply.id}`)}
                    </p>
                  </div>
                </li>
              ))}
            </ul>
          </aside>
        ) : (
          <aside className="hidden border-l border-glitch-border lg:block" />
        )}
      </div>
    </div>
  );
}
