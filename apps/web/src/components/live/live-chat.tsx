"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import { MessageSquareOff, Send, UserX, Users } from "lucide-react";

import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { useBilingual } from "@/components/live/gift-overlay";
import { useGifts } from "@/hooks/live/use-flares";
import { liveTicket } from "@/hooks/live/use-live";
import { useFormat, useT } from "@/i18n/provider";
import { bffFetch } from "@/lib/bff/client";
import type { ProfileRef } from "@/lib/community/mappers";
import { isGiftFrame } from "@/lib/live/flares";
import { LIVE_REACTION_EMOJI, LIVE_REACTIONS } from "@/lib/live/types";
import { cn } from "@/lib/utils";

type ChatLine = { id: string; user_id: string; text: string; at: string; gift?: { sku: string; quantity: number } };
type Burst = { id: number; emoji: string; left: number };

/** Extra frames (gift overlays, M6) other components may listen to. */
export type LaneFrame = Record<string, unknown> & { type: string };

/**
 * Live chat, reactions and the viewer count over the Realtime live lane
 * (GL-ADR-041). Admission is a short-lived Broadcast Control ticket; the
 * socket reconnects with a fresh ticket. The lane decides rate limits,
 * slow mode and bans; this only shows its answers.
 */
export function LiveChat({
  broadcastId,
  onFrame,
  onEnded,
  onRemoved,
  moderate,
  hostId,
  className,
}: {
  broadcastId: string;
  onFrame?: (f: LaneFrame) => void;
  onEnded?: () => void;
  /** The host removed this viewer from the broadcast (the lane closes the socket). */
  onRemoved?: () => void;
  /** Host tools on each chat line: ban from chat, remove from the broadcast. */
  moderate?: (userId: string, action: "BAN_CHAT" | "BAN_WATCH") => void;
  hostId?: string;
  /** Full-screen watch: the chat column over the black stage. */
  className?: string;
}) {
  const t = useT();
  const fmt = useFormat();
  const [lines, setLines] = useState<ChatLine[]>([]);
  const [names, setNames] = useState<Record<string, ProfileRef>>({});
  const [viewers, setViewers] = useState(0);
  const [canChat, setCanChat] = useState(false);
  const [slow, setSlow] = useState(0);
  const [online, setOnline] = useState(false);
  const [notice, setNotice] = useState("");
  const [text, setText] = useState("");
  const [bursts, setBursts] = useState<Burst[]>([]);
  const pick = useBilingual();
  const giftNames = Object.fromEntries((useGifts().data?.items ?? []).map((g) => [g.sku, g.name]));
  const ws = useRef<WebSocket | null>(null);
  const frameCb = useRef(onFrame);
  const endedCb = useRef(onEnded);
  const removedCb = useRef(onRemoved);
  useEffect(() => {
    frameCb.current = onFrame;
    endedCb.current = onEnded;
    removedCb.current = onRemoved;
  });
  const pending = useRef(new Set<string>());

  const resolveNames = useCallback((ids: string[]) => {
    const missing = ids.filter((id) => !pending.current.has(id));
    if (!missing.length) return;
    missing.forEach((id) => pending.current.add(id));
    void bffFetch<{ profiles: Record<string, ProfileRef> }>(`/api/bff/live/profiles?ids=${missing.join(",")}`)
      .then((r) => setNames((n) => ({ ...n, ...r.profiles })))
      .catch(() => missing.forEach((id) => pending.current.delete(id)));
  }, []);

  useEffect(() => {
    let closed = false;
    let backoff = 1_000;
    let timer: number | undefined;
    const connect = async () => {
      try {
        const tk = await liveTicket(broadcastId);
        if (closed) return;
        const sock = new WebSocket(`${tk.ws_url}?ticket=${encodeURIComponent(tk.ticket)}`);
        ws.current = sock;
        sock.onopen = () => {
          setOnline(true);
          backoff = 1_000;
        };
        const handle = (f: LaneFrame) => {
          switch (f.type) {
            case "hello":
              setCanChat(Boolean(f.can_chat));
              setSlow(Number(f.slow) || 0);
              setViewers(Number(f.viewers) || 0);
              break;
            case "viewers":
              setViewers(Number(f.n) || 0);
              break;
            case "chat": {
              const line = f as unknown as ChatLine;
              setLines((ls) => [...ls.slice(-199), line]);
              resolveNames([line.user_id]);
              break;
            }
            case "reactions": {
              const counts = (f.counts ?? {}) as Record<string, number>;
              const add: Burst[] = [];
              for (const [k, n] of Object.entries(counts)) {
                const emoji = LIVE_REACTION_EMOJI[k as keyof typeof LIVE_REACTION_EMOJI];
                for (let i = 0; i < Math.min(n, 6) && emoji; i++) add.push({ id: Math.random(), emoji, left: 10 + Math.random() * 80 });
              }
              if (add.length) setBursts((b) => [...b.slice(-30), ...add]);
              break;
            }
            case "moderation":
              if (f.action === "SLOW_MODE") setSlow(Number(f.seconds) || 0);
              break;
            case "gift":
              if (isGiftFrame(f)) {
                const line: ChatLine = { id: f.gift_send_id, user_id: f.sender_id, text: "", at: f.at, gift: { sku: f.sku, quantity: f.quantity } };
                setLines((ls) => [...ls.slice(-199), line]);
                resolveNames([f.sender_id]);
              }
              break;
            case "error":
              setNotice(f.code === "rate_limited" ? t("live.chat.rateLimited") : f.code === "chat_not_allowed" ? t("live.chat.notAllowed") : "");
              break;
            case "ended":
              endedCb.current?.();
              break;
            case "removed":
              closed = true; // no reconnect: Broadcast Control refuses a new ticket
              removedCb.current?.();
              break;
          }
          frameCb.current?.(f);
        };
        sock.onmessage = (ev) => {
          let f: LaneFrame;
          try {
            f = JSON.parse(String(ev.data)) as LaneFrame;
          } catch {
            return;
          }
          // A busy room coalesces frames: {"type":"batch","frames":[…]}.
          if (f.type === "batch" && Array.isArray(f.frames)) (f.frames as LaneFrame[]).forEach(handle);
          else handle(f);
        };
        sock.onclose = () => {
          setOnline(false);
          if (closed) return;
          timer = window.setTimeout(() => void connect(), backoff);
          backoff = Math.min(backoff * 2, 15_000);
        };
      } catch {
        if (closed) return;
        timer = window.setTimeout(() => void connect(), backoff);
        backoff = Math.min(backoff * 2, 15_000);
      }
    };
    void connect();
    return () => {
      closed = true;
      window.clearTimeout(timer);
      ws.current?.close();
    };
  }, [broadcastId, resolveNames, t]);

  // Bursts float away after their animation.
  useEffect(() => {
    if (!bursts.length) return;
    const id = window.setTimeout(() => setBursts((b) => b.slice(Math.min(b.length, 6))), 1_600);
    return () => window.clearTimeout(id);
  }, [bursts]);

  const send = () => {
    const msg = text.trim();
    if (!msg || !ws.current || ws.current.readyState !== WebSocket.OPEN) return;
    ws.current.send(JSON.stringify({ type: "chat", text: msg, nonce: crypto.randomUUID() }));
    setText("");
    setNotice("");
  };
  const react = (key: string) => ws.current?.readyState === WebSocket.OPEN && ws.current.send(JSON.stringify({ type: "react", key }));

  return (
    <section aria-label={t("live.chat.title")} className={cn("relative flex min-h-80 flex-col rounded-2xl border border-glitch-border bg-glitch-surface", className)}>
      <header className="flex items-center justify-between border-b border-glitch-border/70 px-3 py-2">
        <h2 className="text-sm font-semibold text-glitch-text">{t("live.chat.title")}</h2>
        <span className="inline-flex items-center gap-1 text-xs text-glitch-muted" aria-live="polite" data-testid="live-viewers">
          <Users className="size-3.5" aria-hidden /> {t("live.viewers", { count: viewers, n: fmt.number(viewers) })}
        </span>
      </header>
      <div className="pointer-events-none absolute inset-x-0 bottom-24 h-40 overflow-hidden" aria-hidden>
        {bursts.map((b) => (
          <span key={b.id} className="absolute bottom-0 text-xl motion-safe:animate-[live-float_1.6s_ease-out_forwards]" style={{ left: `${b.left}%` }}>
            {b.emoji}
          </span>
        ))}
      </div>
      <ol className="scroll-quiet min-h-0 flex-1 space-y-1.5 overflow-y-auto p-3 text-sm" aria-live="polite" data-testid="live-chat-lines">
        {lines.length === 0 ? <li className="text-xs text-glitch-muted">{online ? t("live.chat.empty") : t("live.chat.offline")}</li> : null}
        {lines.map((l) => (
          <li key={l.id} className="group/line relative break-words">
            {moderate && !l.gift && l.user_id !== hostId ? (
              <span className="absolute top-0 right-0 hidden gap-0.5 rounded-md bg-glitch-surface-2 p-0.5 ring-1 ring-glitch-border group-focus-within/line:flex group-hover/line:flex">
                <button
                  type="button"
                  onClick={() => moderate(l.user_id, "BAN_CHAT")}
                  aria-label={t("live.chat.banChat", { name: names[l.user_id]?.displayName ?? "…" })}
                  title={t("live.chat.banChat", { name: names[l.user_id]?.displayName ?? "…" })}
                  className="grid size-6 place-items-center rounded text-glitch-muted outline-none hover:text-glitch-text focus-visible:ring-2 focus-visible:ring-glitch-accent"
                >
                  <MessageSquareOff className="size-3.5" aria-hidden />
                </button>
                <button
                  type="button"
                  onClick={() => moderate(l.user_id, "BAN_WATCH")}
                  aria-label={t("live.chat.removeViewer", { name: names[l.user_id]?.displayName ?? "…" })}
                  title={t("live.chat.removeViewer", { name: names[l.user_id]?.displayName ?? "…" })}
                  className="grid size-6 place-items-center rounded text-glitch-danger outline-none hover:bg-glitch-danger/10 focus-visible:ring-2 focus-visible:ring-glitch-accent"
                  data-testid="remove-viewer"
                >
                  <UserX className="size-3.5" aria-hidden />
                </button>
              </span>
            ) : null}
            <span className="font-semibold text-glitch-accent">{names[l.user_id]?.displayName ?? "…"}</span>{" "}
            {l.gift ? (
              <span className="text-amber-300" data-testid="chat-gift">
                🎁 {t("live.flares.chatLine", { qty: l.gift.quantity, gift: pick(giftNames[l.gift.sku]) || l.gift.sku })}
              </span>
            ) : (
              <span className="text-glitch-text">{l.text}</span>
            )}
          </li>
        ))}
      </ol>
      <div className="space-y-2 border-t border-glitch-border/70 p-2">
        <div className="flex gap-1">
          {LIVE_REACTIONS.map((k) => (
            <button
              key={k}
              type="button"
              aria-label={t("live.react", { reaction: k })}
              onClick={() => react(k)}
              className="grid size-8 place-items-center rounded-lg text-base outline-none hover:bg-glitch-surface-2 focus-visible:ring-2 focus-visible:ring-glitch-accent"
            >
              {LIVE_REACTION_EMOJI[k]}
            </button>
          ))}
        </div>
        {slow > 0 ? <p className="text-[11px] text-glitch-muted">{t("live.chat.slow", { n: slow })}</p> : null}
        {notice ? <p className="text-[11px] text-glitch-danger" role="status">{notice}</p> : null}
        <form
          className="flex gap-2"
          onSubmit={(e) => {
            e.preventDefault();
            send();
          }}
        >
          <Input
            value={text}
            maxLength={300}
            disabled={!canChat || !online}
            aria-label={t("live.chat.placeholder")}
            placeholder={canChat ? t("live.chat.placeholder") : t("live.chat.notAllowed")}
            onChange={(e) => setText(e.target.value)}
          />
          <Button type="submit" size="icon" disabled={!canChat || !online || !text.trim()} aria-label={t("live.chat.send")} className={cn(!canChat && "opacity-50")}>
            <Send aria-hidden />
          </Button>
        </form>
      </div>
    </section>
  );
}
