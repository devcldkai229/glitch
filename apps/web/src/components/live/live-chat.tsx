"use client";

import { useCallback, useEffect, useLayoutEffect, useMemo, useRef, useState } from "react";
import { ArrowDown, Clock, CornerDownRight, MessageSquareOff, MoreHorizontal, Pin, PinOff, Reply, Send, Shield, ShieldOff, Smile, Trash2, UserX, Users, X } from "lucide-react";
import { useQueryClient } from "@tanstack/react-query";
import { toast } from "sonner";
import { useAppSession } from "@/hooks/use-app-session";

import { UserAvatar } from "@/components/common/user-avatar";
import { DecoratedAvatar, Nameplate } from "@/components/cosmetics/decorations";
import { useBilingual } from "@/components/live/gift-overlay";
import { GiftThumb } from "@/components/live/gift-thumb";
import { Button } from "@/components/ui/button";
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuSeparator, DropdownMenuTrigger } from "@/components/ui/dropdown-menu";
import { Input } from "@/components/ui/input";
import { useGiftEffects, useGifts } from "@/hooks/live/use-flares";
import { liveTicket, useModerate, useModeration, useSetModerator, type ModerateBody } from "@/hooks/live/use-live";
import { useFormat, useT } from "@/i18n/provider";
import { bffFetch } from "@/lib/bff/client";
import type { ProfileRef } from "@/lib/community/mappers";
import { isGiftFrame, refKey, type GiftRef } from "@/lib/live/flares";
import { CHAT_EMOJI, mentionsOf, mentionQuery, mergeLines, splitMentions, type ChatLine } from "@/lib/live/chat";
import { LIVE_REACTION_EMOJI, LIVE_REACTIONS } from "@/lib/live/types";
import { cn } from "@/lib/utils";

type Burst = { id: number; emoji: string; left: number };
type Pinned = { id: string; user_id: string; text: string; role?: string } | null;

/** Extra frames (gift overlays, M6) other components may listen to. */
export type LaneFrame = Record<string, unknown> & { type: string };

const ROLE_BADGE: Record<string, string> = {
  HOST: "bg-glitch-danger/15 text-glitch-danger ring-glitch-danger/30",
  COHOST: "bg-violet-500/15 text-violet-300 ring-violet-400/30",
  MODERATOR: "bg-emerald-500/15 text-emerald-300 ring-emerald-400/30",
};
const TIER_RING: Record<string, string> = {
  SMALL: "ring-white/10",
  MEDIUM: "ring-sky-400/30",
  LARGE: "ring-violet-400/40",
  EPIC: "ring-fuchsia-400/50",
  LEGENDARY: "ring-amber-300/70",
};

function RoleBadge({ role }: { role?: string }) {
  const t = useT();
  if (!role || !ROLE_BADGE[role]) return null;
  return (
    <span className={cn("rounded px-1 py-px text-[9px] leading-3 font-bold tracking-wide uppercase ring-1", ROLE_BADGE[role])} data-testid="chat-role">
      {t(`live.chat.role.${role}`)}
    </span>
  );
}

/**
 * Live chat over the Realtime live lane (GL-ADR-041, GL-ADR-045). Admission
 * is a short-lived Broadcast Control ticket; the socket reconnects with a
 * fresh one. The lane decides rate limits, slow mode, bans and who may pin;
 * it also keeps the recent history and quotes replies from its own copy.
 * This view shows: decorated avatars, nameplates and stage badges, replies
 * and @mentions, the pinned message, gift cards with their artwork, an emoji
 * picker, who is chatting, and a scroll that follows the bottom only while
 * the reader is there.
 */
export function LiveChat({
  broadcastId,
  onFrame,
  onEnded,
  onRemoved,
  hostId,
  className,
}: {
  broadcastId: string;
  onFrame?: (f: LaneFrame) => void;
  onEnded?: () => void;
  /** The host removed this viewer from the broadcast (the lane closes the socket). */
  onRemoved?: () => void;
  hostId?: string;
  /** Full-screen watch: the chat column over the black stage. */
  className?: string;
}) {
  const t = useT();
  const fmt = useFormat();
  const me = useAppSession().data?.userId ?? "";
  const [lines, setLines] = useState<ChatLine[]>([]);
  const [names, setNames] = useState<Record<string, ProfileRef>>({});
  const [viewers, setViewers] = useState(0);
  const [canChat, setCanChat] = useState(false);
  const [role, setRole] = useState("");
  const [slow, setSlow] = useState(0);
  const [online, setOnline] = useState(false);
  const [notice, setNotice] = useState("");
  const [text, setText] = useState("");
  const [replyTo, setReplyTo] = useState<ChatLine | null>(null);
  const [pinned, setPinned] = useState<Pinned>(null);
  const [bursts, setBursts] = useState<Burst[]>([]);
  const [emoji, setEmoji] = useState(false);
  const [people, setPeople] = useState(false);
  const [unseen, setUnseen] = useState(0);
  const pick = useBilingual();
  const gifts = useGifts();
  const giftBySku = useMemo(() => Object.fromEntries((gifts.data?.items ?? []).map((g) => [g.sku, g])), [gifts.data]);
  const giftRefs = useMemo(() => {
    const out: GiftRef[] = [];
    for (const l of lines) if (l.gift?.effect) out.push(l.gift.effect);
    return out;
  }, [lines]);
  const effects = useGiftEffects(giftRefs);
  const ws = useRef<WebSocket | null>(null);
  const list = useRef<HTMLOListElement>(null);
  const input = useRef<HTMLInputElement>(null);
  const atBottom = useRef(true);
  const frameCb = useRef(onFrame);
  const endedCb = useRef(onEnded);
  const removedCb = useRef(onRemoved);
  useEffect(() => {
    frameCb.current = onFrame;
    endedCb.current = onEnded;
    removedCb.current = onRemoved;
  });
  const pending = useRef(new Set<string>());
  const qc = useQueryClient();
  // Moderation aimed at me (ban, timeout, lift, moderator role) applies at once.
  const meRef = useRef(me);
  const unmute = useRef<number | undefined>(undefined);
  const applyRef = useRef<(f: LaneFrame) => void>(() => {});
  useEffect(() => {
    meRef.current = me;
    applyRef.current = (f: LaneFrame) => {
      window.clearTimeout(unmute.current);
      switch (f.action) {
        case "BAN_CHAT":
          setCanChat(false);
          setNotice(t("live.chat.youBanned"));
          break;
        case "TIMEOUT_CHAT": {
          const until = typeof f.until === "string" ? Date.parse(f.until) : NaN;
          setCanChat(false);
          if (Number.isFinite(until)) {
            setNotice(t("live.chat.youTimedOut", { time: fmt.date(new Date(until), { timeStyle: "short" }) }));
            unmute.current = window.setTimeout(() => {
              setCanChat(true);
              setNotice(t("live.chat.youCanChat"));
            }, Math.max(0, until - Date.now()));
          }
          break;
        }
        case "UNBAN_CHAT":
          setCanChat(true);
          setNotice(t("live.chat.youCanChat"));
          break;
        case "MODERATOR":
          setRole((r) => (r === "HOST" || r === "COHOST" ? r : f.active ? "MODERATOR" : ""));
          if (f.active) setNotice(t("live.chat.youMod"));
          break;
      }
    };
  });
  useEffect(() => () => window.clearTimeout(unmute.current), []);

  const resolveNames = useCallback((ids: string[]) => {
    const missing = [...new Set(ids)].filter((id) => id && !pending.current.has(id));
    if (!missing.length) return;
    missing.forEach((id) => pending.current.add(id));
    void bffFetch<{ profiles: Record<string, ProfileRef> }>(`/api/bff/live/profiles?ids=${missing.slice(0, 50).join(",")}`)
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
            case "hello": {
              setCanChat(Boolean(f.can_chat));
              setRole(typeof f.role === "string" ? f.role : "");
              setSlow(Number(f.slow) || 0);
              setViewers(Number(f.viewers) || 0);
              // Recent history (oldest first) and the pinned message, from the lane.
              const hist = Array.isArray(f.history) ? (f.history as ChatLine[]) : [];
              setLines((ls) => mergeLines(ls, hist));
              resolveNames(hist.flatMap((l) => [l.user_id, l.reply?.user_id ?? ""]));
              const p = f.pinned as Pinned;
              setPinned(p && typeof p.id === "string" ? p : null);
              if (p?.user_id) resolveNames([p.user_id]);
              break;
            }
            case "viewers":
              setViewers(Number(f.n) || 0);
              break;
            case "chat": {
              const line = f as unknown as ChatLine;
              setLines((ls) => mergeLines(ls, [line]));
              resolveNames([line.user_id, line.reply?.user_id ?? ""]);
              break;
            }
            case "pinned": {
              const p = f.message as Pinned;
              setPinned(p && typeof p.id === "string" ? p : null);
              if (p?.user_id) resolveNames([p.user_id]);
              break;
            }
            case "reactions": {
              const counts = (f.counts ?? {}) as Record<string, number>;
              const add: Burst[] = [];
              for (const [k, n] of Object.entries(counts)) {
                const em = LIVE_REACTION_EMOJI[k as keyof typeof LIVE_REACTION_EMOJI];
                for (let i = 0; i < Math.min(n, 6) && em; i++) add.push({ id: Math.random(), emoji: em, left: 10 + Math.random() * 80 });
              }
              if (add.length) setBursts((b) => [...b.slice(-30), ...add]);
              break;
            }
            case "moderation":
              if (f.action === "SLOW_MODE") setSlow(Number(f.seconds) || 0);
              if (f.user_id && f.user_id === meRef.current) applyRef.current(f);
              // The host's / moderators' panel follows actions taken by others too.
              void qc.invalidateQueries({ queryKey: ["live", "moderation", broadcastId] });
              break;
            case "deleted":
              // The stage or a moderator removed a message for everyone.
              setLines((ls) => ls.filter((l) => l.id !== f.id));
              break;
            case "gift":
              if (isGiftFrame(f)) {
                const line: ChatLine = {
                  id: f.gift_send_id,
                  user_id: f.sender_id,
                  text: "",
                  at: f.at,
                  gift: { sku: f.sku, quantity: f.quantity, tier: typeof f.tier === "string" ? f.tier : undefined, effect: f.effect },
                };
                setLines((ls) => mergeLines(ls, [line]));
                resolveNames([f.sender_id]);
              }
              break;
            case "error":
              setNotice(
                f.code === "rate_limited"
                  ? t("live.chat.rateLimited")
                  : f.code === "chat_not_allowed"
                    ? t("live.chat.notAllowed")
                    : f.code === "not_found"
                      ? t("live.chat.pinGone")
                      : f.code === "not_allowed"
                        ? t("live.chat.pinNotAllowed")
                        : "",
              );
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
  }, [broadcastId, resolveNames, t, qc]);

  // Bursts float away after their animation.
  useEffect(() => {
    if (!bursts.length) return;
    const id = window.setTimeout(() => setBursts((b) => b.slice(Math.min(b.length, 6))), 1_600);
    return () => window.clearTimeout(id);
  }, [bursts]);

  // Smart scroll: follow new lines only while the reader is at the bottom.
  const lastCount = useRef(0);
  useLayoutEffect(() => {
    const el = list.current;
    const added = lines.length - lastCount.current;
    lastCount.current = lines.length;
    if (!el || added === 0) return;
    if (atBottom.current) el.scrollTop = el.scrollHeight;
    else if (added > 0) setUnseen((n) => n + added);
  }, [lines]);
  const onScroll = () => {
    const el = list.current;
    if (!el) return;
    atBottom.current = el.scrollHeight - el.scrollTop - el.clientHeight < 48;
    if (atBottom.current) setUnseen(0);
  };
  const toBottom = () => {
    const el = list.current;
    if (el) el.scrollTo({ top: el.scrollHeight, behavior: window.matchMedia("(prefers-reduced-motion: reduce)").matches ? "auto" : "smooth" });
    atBottom.current = true;
    setUnseen(0);
  };

  const sendFrame = (v: unknown) => ws.current?.readyState === WebSocket.OPEN && ws.current.send(JSON.stringify(v));
  const send = () => {
    const msg = text.trim();
    if (!msg || !ws.current || ws.current.readyState !== WebSocket.OPEN) return;
    ws.current.send(JSON.stringify({ type: "chat", text: msg, nonce: crypto.randomUUID(), reply_to: replyTo?.id }));
    setText("");
    setReplyTo(null);
    setNotice("");
    setEmoji(false);
    atBottom.current = true;
  };
  const react = (key: string) => sendFrame({ type: "react", key });
  const stage = role === "HOST" || role === "COHOST";
  // Moderators pin and delete like the stage, and get the moderation menu.
  const mod = stage || role === "MODERATOR";

  // Who is chatting (the lane keeps no viewer roster, GL-ADR-041): authors of the recent lines.
  const chatters = useMemo(() => {
    const seen = new Map<string, { id: string; role?: string; at: string }>();
    for (let i = lines.length - 1; i >= 0; i--) {
      const l = lines[i];
      if (!seen.has(l.user_id)) seen.set(l.user_id, { id: l.user_id, role: l.role, at: l.at });
    }
    return [...seen.values()];
  }, [lines]);
  const myNames = useMemo(() => {
    const p = names[me];
    return [p?.handle, p?.displayName].filter((x): x is string => Boolean(x));
  }, [names, me]);
  const handles = useMemo(() => Object.values(names).map((p) => p.handle).filter(Boolean), [names]);
  const query = mentionQuery(text);
  const suggestions = query === null ? [] : chatters.map((c) => names[c.id]).filter((p): p is ProfileRef => Boolean(p && p.handle?.toLowerCase().startsWith(query.toLowerCase()))).slice(0, 5);
  const mention = (handle: string) => {
    setText((v) => {
      const q = mentionQuery(v);
      return q === null ? `${v}${v && !v.endsWith(" ") ? " " : ""}@${handle} ` : `${v.slice(0, v.length - q.length - 1)}@${handle} `;
    });
    input.current?.focus();
  };
  const nameOf = (id: string) => names[id]?.displayName ?? "…";

  return (
    <section aria-label={t("live.chat.title")} className={cn("relative flex min-h-80 flex-col overflow-hidden rounded-2xl border border-glitch-border bg-glitch-surface", className)} data-testid="live-chat">
      <header className="flex items-center justify-between gap-2 border-b border-glitch-border/70 px-3 py-2">
        <h2 className="text-sm font-semibold text-glitch-text">{t("live.chat.title")}</h2>
        <div className="flex items-center gap-1">
          <span className="inline-flex items-center gap-1 text-xs text-glitch-muted" aria-live="polite" data-testid="live-viewers">
            <Users className="size-3.5" aria-hidden /> {t("live.viewers", { count: viewers, n: fmt.number(viewers) })}
          </span>
          <button
            type="button"
            onClick={() => setPeople((x) => !x)}
            aria-pressed={people}
            aria-label={t("live.chat.people", { n: chatters.length })}
            title={t("live.chat.people", { n: chatters.length })}
            className={cn("ml-1 grid size-7 place-items-center rounded-lg text-glitch-muted outline-none hover:bg-glitch-surface-2 hover:text-glitch-text focus-visible:ring-2 focus-visible:ring-glitch-accent", people && "bg-glitch-surface-2 text-glitch-text")}
            data-testid="chat-people-toggle"
          >
            <Users className="size-4" aria-hidden />
          </button>
        </div>
      </header>

      {pinned ? (
        <div className="flex items-start gap-2 border-b border-glitch-border/70 bg-amber-400/5 px-3 py-2" data-testid="chat-pinned">
          <Pin className="mt-0.5 size-3.5 shrink-0 text-amber-300" aria-hidden />
          <p className="min-w-0 flex-1 text-xs leading-snug">
            <span className="font-semibold text-amber-200">{nameOf(pinned.user_id)}</span> <span className="text-glitch-text">{pinned.text}</span>
          </p>
          {stage ? (
            <button
              type="button"
              onClick={() => sendFrame({ type: "unpin" })}
              aria-label={t("live.chat.unpin")}
              title={t("live.chat.unpin")}
              className="grid size-6 shrink-0 place-items-center rounded text-glitch-muted outline-none hover:text-glitch-text focus-visible:ring-2 focus-visible:ring-glitch-accent"
              data-testid="chat-unpin"
            >
              <PinOff className="size-3.5" aria-hidden />
            </button>
          ) : null}
        </div>
      ) : null}

      <div className="pointer-events-none absolute inset-x-0 bottom-24 h-40 overflow-hidden" aria-hidden>
        {bursts.map((b) => (
          <span key={b.id} className="absolute bottom-0 text-xl motion-safe:animate-[live-float_1.6s_ease-out_forwards]" style={{ left: `${b.left}%` }}>
            {b.emoji}
          </span>
        ))}
      </div>

      <div className="relative min-h-0 flex-1">
        <ol ref={list} onScroll={onScroll} className="scroll-quiet absolute inset-0 space-y-1 overflow-y-auto px-2 py-2 text-sm" aria-live="polite" aria-relevant="additions" data-testid="live-chat-lines">
          {lines.length === 0 ? <li className="px-1 text-xs text-glitch-muted">{online ? t("live.chat.empty") : t("live.chat.offline")}</li> : null}
          {lines.map((l) => {
            const p = names[l.user_id];
            if (l.gift) {
              const g = giftBySku[l.gift.sku];
              const fx = l.gift.effect ? effects.data?.[refKey(l.gift.effect)] : undefined;
              const legendary = fx?.rarity === "LEGENDARY";
              return (
                <li
                  key={l.id}
                  className={cn("flex items-center gap-2 rounded-xl bg-glitch-surface-2/70 px-2 py-1.5 ring-1", legendary ? "bg-amber-400/10 ring-amber-300/60" : TIER_RING[l.gift.tier ?? "SMALL"] ?? "ring-white/10")}
                  style={{ contentVisibility: "auto", containIntrinsicSize: "auto 56px" }}
                  data-testid="chat-gift"
                >
                  <GiftThumb effect={fx} playing={false} className="size-10 shrink-0" />
                  <span className="min-w-0 flex-1 leading-tight">
                    <span className="block truncate text-xs font-semibold text-glitch-text">{p?.displayName ?? "…"}</span>
                    <span className={cn("block truncate text-xs", legendary ? "text-amber-200" : "text-glitch-muted")}>
                      {t("live.chat.giftSent", { gift: pick(g?.name) || l.gift.sku })}
                    </span>
                  </span>
                  <span className={cn("shrink-0 font-display text-base font-bold tabular-nums", legendary ? "text-amber-200" : "text-glitch-text")}>×{l.gift.quantity}</span>
                </li>
              );
            }
            const mine = l.user_id === me;
            const mentionsMe = !mine && mentionsOf(l.text, myNames);
            return (
              <li
                key={l.id}
                className={cn("group/line relative flex gap-2 rounded-lg px-1 py-1", mentionsMe && "bg-glitch-accent/10 ring-1 ring-glitch-accent/30")}
                style={{ contentVisibility: "auto", containIntrinsicSize: "auto 44px" }}
                data-testid="chat-line"
                data-mentions-me={mentionsMe ? "true" : undefined}
              >
                <DecoratedAvatar userId={l.user_id} size={24} animate="hover" className="mt-0.5">
                  <UserAvatar name={p?.displayName ?? "?"} dicebearSeed={p?.avatarSeed ?? null} size="xs" />
                </DecoratedAvatar>
                <div className="min-w-0 flex-1">
                  {l.reply ? (
                    <p className="mb-0.5 flex items-center gap-1 truncate text-[11px] text-glitch-muted" data-testid="chat-reply-quote">
                      <CornerDownRight className="size-3 shrink-0" aria-hidden />
                      <span className="font-medium">{nameOf(l.reply.user_id)}</span>
                      <span className="truncate">{l.reply.text}</span>
                    </p>
                  ) : null}
                  <div className="flex flex-wrap items-center gap-1">
                    <Nameplate userId={l.user_id} animate="hover" className="px-1">
                      <span className={cn("text-xs font-semibold", l.role === "HOST" ? "text-glitch-danger" : "text-glitch-accent")}>{p?.displayName ?? "…"}</span>
                    </Nameplate>
                    <RoleBadge role={l.role} />
                    {mine ? <span className="rounded bg-glitch-surface-2 px-1 py-px text-[9px] leading-3 text-glitch-muted">{t("live.chat.you")}</span> : null}
                  </div>
                  <p className="break-words text-glitch-text">
                    {splitMentions(l.text, handles).map((part, k) =>
                      part.mention ? (
                        <span key={k} className="rounded bg-glitch-accent/15 px-0.5 font-medium text-glitch-accent">
                          {part.text}
                        </span>
                      ) : (
                        <span key={k}>{part.text}</span>
                      ),
                    )}
                  </p>
                </div>
                <span className="absolute top-0.5 right-0.5 hidden gap-0.5 rounded-md bg-glitch-surface-2 p-0.5 ring-1 ring-glitch-border group-focus-within/line:flex group-hover/line:flex">
                  {canChat ? (
                    <button
                      type="button"
                      onClick={() => {
                        setReplyTo(l);
                        input.current?.focus();
                      }}
                      aria-label={t("live.chat.reply", { name: p?.displayName ?? "…" })}
                      title={t("live.chat.reply", { name: p?.displayName ?? "…" })}
                      className="grid size-6 place-items-center rounded text-glitch-muted outline-none hover:text-glitch-text focus-visible:ring-2 focus-visible:ring-glitch-accent"
                      data-testid="chat-reply"
                    >
                      <Reply className="size-3.5" aria-hidden />
                    </button>
                  ) : null}
                  {mod && !l.gift ? (
                    <button
                      type="button"
                      onClick={() => sendFrame({ type: "pin", id: l.id })}
                      aria-label={t("live.chat.pin")}
                      title={t("live.chat.pin")}
                      className="grid size-6 place-items-center rounded text-glitch-muted outline-none hover:text-amber-300 focus-visible:ring-2 focus-visible:ring-glitch-accent"
                      data-testid="chat-pin"
                    >
                      <Pin className="size-3.5" aria-hidden />
                    </button>
                  ) : null}
                  {mod && !l.gift && l.user_id !== hostId && l.user_id !== me ? (
                    <LineModMenu
                      broadcastId={broadcastId}
                      line={l}
                      name={p?.displayName ?? "…"}
                      host={role === "HOST"}
                      onDelete={() => sendFrame({ type: "delete", id: l.id })}
                    />
                  ) : null}
                </span>
              </li>
            );
          })}
        </ol>
        {unseen > 0 ? (
          <button
            type="button"
            onClick={toBottom}
            className="absolute bottom-2 left-1/2 z-10 inline-flex -translate-x-1/2 items-center gap-1 rounded-full bg-glitch-accent px-3 py-1 text-xs font-semibold text-white shadow-lg outline-none focus-visible:ring-2 focus-visible:ring-white"
            data-testid="chat-new"
          >
            <ArrowDown className="size-3.5" aria-hidden /> {t("live.chat.newMessages", { n: Math.min(unseen, 99) })}
          </button>
        ) : null}

        {people ? (
          <div className="absolute inset-0 z-20 flex flex-col bg-glitch-surface" data-testid="chat-people">
            <div className="flex items-center justify-between border-b border-glitch-border/70 px-3 py-2">
              <p className="text-xs font-semibold text-glitch-text">{t("live.chat.people", { n: chatters.length })}</p>
              <button type="button" onClick={() => setPeople(false)} aria-label={t("live.chat.closePeople")} className="grid size-6 place-items-center rounded text-glitch-muted outline-none hover:text-glitch-text focus-visible:ring-2 focus-visible:ring-glitch-accent">
                <X className="size-3.5" aria-hidden />
              </button>
            </div>
            <p className="px-3 pt-2 text-[11px] text-glitch-muted">{t("live.chat.peopleHint")}</p>
            <ul className="scroll-quiet min-h-0 flex-1 space-y-0.5 overflow-y-auto p-2">
              {chatters.map((c) => {
                const p = names[c.id];
                return (
                  <li key={c.id} className="flex items-center gap-2 rounded-lg px-1.5 py-1 hover:bg-glitch-surface-2">
                    <DecoratedAvatar userId={c.id} size={28} animate="hover">
                      <UserAvatar name={p?.displayName ?? "?"} dicebearSeed={p?.avatarSeed ?? null} size="sm" />
                    </DecoratedAvatar>
                    <span className="min-w-0 flex-1 truncate text-sm text-glitch-text">{p?.displayName ?? "…"}</span>
                    <RoleBadge role={c.role} />
                    {p?.handle && canChat && c.id !== me ? (
                      <button
                        type="button"
                        onClick={() => {
                          mention(p.handle);
                          setPeople(false);
                        }}
                        className="rounded px-1.5 py-0.5 text-[11px] text-glitch-accent outline-none hover:bg-glitch-accent/10 focus-visible:ring-2 focus-visible:ring-glitch-accent"
                      >
                        @{t("live.chat.mention")}
                      </button>
                    ) : null}
                  </li>
                );
              })}
            </ul>
          </div>
        ) : null}
      </div>

      <div className="space-y-2 border-t border-glitch-border/70 p-2">
        <div className="flex items-center gap-1">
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
        {notice ? (
          <p className="text-[11px] text-glitch-danger" role="status">
            {notice}
          </p>
        ) : null}
        {replyTo ? (
          <div className="flex items-center gap-2 rounded-lg bg-glitch-surface-2 px-2 py-1 text-xs" data-testid="chat-replying">
            <CornerDownRight className="size-3.5 shrink-0 text-glitch-muted" aria-hidden />
            <span className="min-w-0 flex-1 truncate">
              <span className="font-semibold text-glitch-text">{nameOf(replyTo.user_id)}</span> <span className="text-glitch-muted">{replyTo.text}</span>
            </span>
            <button type="button" onClick={() => setReplyTo(null)} aria-label={t("live.chat.cancelReply")} className="grid size-5 place-items-center rounded text-glitch-muted hover:text-glitch-text">
              <X className="size-3.5" aria-hidden />
            </button>
          </div>
        ) : null}
        {suggestions.length > 0 ? (
          <ul className="rounded-lg bg-glitch-surface-2 p-1 ring-1 ring-glitch-border" role="listbox" aria-label={t("live.chat.mention")} data-testid="chat-mentions">
            {suggestions.map((p) => (
              <li key={p.handle}>
                <button type="button" onClick={() => mention(p.handle)} className="flex w-full items-center gap-2 rounded px-2 py-1 text-left text-xs hover:bg-glitch-surface">
                  <UserAvatar name={p.displayName} dicebearSeed={p.avatarSeed ?? null} size="xs" />
                  <span className="text-glitch-text">{p.displayName}</span>
                  <span className="text-glitch-muted">@{p.handle}</span>
                </button>
              </li>
            ))}
          </ul>
        ) : null}
        {emoji ? (
          <div className="grid grid-cols-8 gap-0.5 rounded-lg bg-glitch-surface-2 p-1 ring-1 ring-glitch-border" role="group" aria-label={t("live.chat.emoji")} data-testid="chat-emoji">
            {CHAT_EMOJI.map((e) => (
              <button
                key={e}
                type="button"
                onClick={() => {
                  setText((v) => (v + e).slice(0, 300));
                  input.current?.focus();
                }}
                className="grid size-8 place-items-center rounded text-lg outline-none hover:bg-glitch-surface focus-visible:ring-2 focus-visible:ring-glitch-accent"
              >
                {e}
              </button>
            ))}
          </div>
        ) : null}
        <form
          className="flex gap-1.5"
          onSubmit={(e) => {
            e.preventDefault();
            send();
          }}
        >
          <button
            type="button"
            onClick={() => setEmoji((x) => !x)}
            aria-pressed={emoji}
            aria-label={t("live.chat.emoji")}
            title={t("live.chat.emoji")}
            disabled={!canChat || !online}
            className="grid size-9 shrink-0 place-items-center rounded-lg text-glitch-muted outline-none hover:bg-glitch-surface-2 hover:text-glitch-text focus-visible:ring-2 focus-visible:ring-glitch-accent disabled:opacity-50"
            data-testid="chat-emoji-toggle"
          >
            <Smile className="size-4" aria-hidden />
          </button>
          <Input
            ref={input}
            value={text}
            maxLength={300}
            disabled={!canChat || !online}
            aria-label={t("live.chat.placeholder")}
            placeholder={canChat ? t("live.chat.placeholder") : t("live.chat.notAllowed")}
            onChange={(e) => setText(e.target.value)}
            onKeyDown={(e) => {
              if (e.key === "Escape") {
                setReplyTo(null);
                setEmoji(false);
              }
            }}
            data-testid="chat-input"
          />
          <Button type="submit" size="icon" disabled={!canChat || !online || !text.trim()} aria-label={t("live.chat.send")} className={cn(!canChat && "opacity-50")}>
            <Send aria-hidden />
          </Button>
        </form>
      </div>
    </section>
  );
}


const TIMEOUTS = [60, 600, 3600] as const;

/** The moderation menu of one chat line (stage and moderators). */
function LineModMenu({ broadcastId, line, name, host, onDelete }: { broadcastId: string; line: ChatLine; name: string; host: boolean; onDelete: () => void }) {
  const t = useT();
  const fmt = useFormat();
  const act = useModerate(broadcastId);
  const panel = useModeration(broadcastId, host);
  const setMod = useSetModerator(broadcastId);
  const isMod = panel.data?.moderators.includes(line.user_id) ?? line.role === "MODERATOR";
  const run = (body: ModerateBody, ok: string) =>
    act.mutate({ ...body, user_id: line.user_id }, { onSuccess: () => toast.success(ok), onError: () => toast.error(t("live.chat.moderateFailed")) });
  const span = (s: number) => (s < 3600 ? `${s / 60} min` : `${s / 3600} h`);
  const item = "gap-2";
  return (
    <DropdownMenu>
      <DropdownMenuTrigger
        render={
          <button
            type="button"
            aria-label={t("live.chat.modMenu", { name })}
            title={t("live.chat.modMenu", { name })}
            className="grid size-6 place-items-center rounded text-glitch-muted outline-none hover:text-glitch-text focus-visible:ring-2 focus-visible:ring-glitch-accent"
            data-testid="chat-mod-menu"
          />
        }
      >
        <MoreHorizontal className="size-3.5" aria-hidden />
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end" className="w-56">
        <DropdownMenuItem className={item} onClick={() => { onDelete(); toast.success(t("live.chat.deleted")); }} data-testid="chat-delete">
          <Trash2 className="size-4" aria-hidden /> {t("live.chat.deleteMessage")}
        </DropdownMenuItem>
        <DropdownMenuSeparator />
        {TIMEOUTS.map((s) => (
          <DropdownMenuItem
            key={s}
            className={item}
            onClick={() => run({ action: "TIMEOUT_CHAT", duration_seconds: s }, t("live.chat.timedOut", { name, time: fmt.date(new Date(Date.now() + s * 1000), { timeStyle: "short" }) }))}
            data-testid={`chat-timeout-${s}`}
          >
            <Clock className="size-4" aria-hidden /> {t("live.chat.timeoutFor", { time: span(s) })}
          </DropdownMenuItem>
        ))}
        <DropdownMenuItem className={item} onClick={() => run({ action: "BAN_CHAT" }, t("live.chat.banned"))} data-testid="chat-ban">
          <MessageSquareOff className="size-4" aria-hidden /> {t("live.chat.banChat", { name })}
        </DropdownMenuItem>
        <DropdownMenuItem className={cn(item, "text-glitch-danger")} onClick={() => run({ action: "BAN_WATCH" }, t("live.chat.removed"))} data-testid="remove-viewer">
          <UserX className="size-4" aria-hidden /> {t("live.chat.removeViewer", { name })}
        </DropdownMenuItem>
        {host ? (
          <>
            <DropdownMenuSeparator />
            <DropdownMenuItem
              className={item}
              onClick={() =>
                setMod.mutate(
                  { user_id: line.user_id, active: !isMod },
                  {
                    onSuccess: () => toast.success(t(isMod ? "live.chat.modRemoved" : "live.chat.modAdded", { name })),
                    onError: () => toast.error(t("live.chat.moderateFailed")),
                  },
                )
              }
              data-testid="chat-make-mod"
            >
              {isMod ? <ShieldOff className="size-4" aria-hidden /> : <Shield className="size-4" aria-hidden />}
              {t(isMod ? "live.chat.removeMod" : "live.chat.makeMod")}
            </DropdownMenuItem>
          </>
        ) : null}
      </DropdownMenuContent>
    </DropdownMenu>
  );
}
