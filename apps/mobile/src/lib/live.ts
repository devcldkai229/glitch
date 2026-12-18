/**
 * Live on the phone (GL-ADR-040/041/042/045): the broadcast detail, the live
 * lane socket (chat, viewers, reactions, gift frames), the Coin wallet and
 * gift sending. Same routes and frames as the web (hooks/live/*,
 * components/live/live-chat.tsx). Coins are spent here, never bought: top-ups
 * stay on the web (owner decision 2026-12-18).
 */
import { useMutation, useQuery } from "@tanstack/react-query";
import { mergeLines, type ChatLine } from "@glitch/client/live/chat";
import { isGiftFrame, refKey, type DailyGrant, type Gift, type GiftEffect, type GiftFrame, type GiftReceipt, type GiftRef, type Wallet } from "@glitch/client/live/flares";
import * as Crypto from "expo-crypto";
import { useCallback, useEffect, useRef, useState } from "react";
import { AppState } from "react-native";
import { api } from "./api";
import { queryClient } from "./query";

export type Broadcast = {
  id: string;
  host_user_id: string;
  title: string;
  orientation: "LANDSCAPE" | "PORTRAIT";
  gifts_enabled: boolean;
  state: string;
  role: "HOST" | "COHOST" | "INVITED" | "";
  viewers: number;
};
export type ProfileRef = { displayName: string; handle: string; avatarSeed?: string | null };
export type BroadcastDetail = { broadcast: Broadcast; profiles: Record<string, ProfileRef> };
type LiveTicket = { ticket: string; expires_at: string; can_chat: boolean; ws_url: string };

const COMMERCE = "/api/gw/commerce/v1";

export const liveKeys = {
  one: (id: string) => ["live", "one", id] as const,
  wallet: ["flares", "wallet"] as const,
  gifts: ["flares", "gifts"] as const,
  effects: (refs: string) => ["flares", "effects", refs] as const,
  names: (ids: string) => ["live", "profiles", ids] as const,
};

export function useBroadcast(id: string) {
  return useQuery({
    queryKey: liveKeys.one(id),
    queryFn: () => api<BroadcastDetail>("GET", `/api/bff/live/broadcasts/${encodeURIComponent(id)}`),
    staleTime: 15_000,
  });
}

export function useWallet(enabled = true) {
  return useQuery({ queryKey: liveKeys.wallet, enabled, staleTime: 15_000, queryFn: () => api<Wallet>("GET", `${COMMERCE}/wallet`) });
}

export function useGifts(enabled = true) {
  return useQuery({ queryKey: liveKeys.gifts, enabled, staleTime: 5 * 60_000, queryFn: () => api<{ items: Gift[] }>("GET", `${COMMERCE}/gifts`) });
}

/** Pinned gift effects (immutable revisions), asked in chunks of 10 refs like the web. */
export function useGiftEffects(refs: GiftRef[]) {
  const keys = [...new Set(refs.map(refKey))].sort().slice(0, 50).join(",");
  return useQuery({
    queryKey: liveKeys.effects(keys),
    enabled: keys.length > 0,
    staleTime: Infinity,
    gcTime: 30 * 60_000,
    queryFn: async () => {
      const all = keys.split(",");
      const chunks: string[] = [];
      for (let i = 0; i < all.length; i += 10) chunks.push(all.slice(i, i + 10).join(","));
      const parts = await Promise.all(
        chunks.map((c) => api<{ items: GiftEffect[] }>("GET", "/api/gw/cosmetics/v1/gift-effects", { query: { refs: c } })),
      );
      return Object.fromEntries(parts.flatMap((r) => r.items.map((e) => [refKey(e), e]))) as Record<string, GiftEffect>;
    },
  });
}

export function useClaimDaily() {
  return useMutation({
    mutationFn: () => api<DailyGrant>("POST", `${COMMERCE}/wallet/daily-grant`),
    onSuccess: (g) => {
      queryClient.setQueryData<Wallet>(liveKeys.wallet, (w) => (w ? { ...w, balance: g.balance, claimed_today: g.granted > 0 || g.already_claimed } : w));
      void queryClient.invalidateQueries({ queryKey: liveKeys.wallet });
    },
  });
}

/**
 * Sends a gift. The caller keeps one Idempotency-Key per intent and reuses
 * it on retry (payments/idempotency), so a lost answer never charges twice.
 */
export function useSendGift(broadcastId: string) {
  return useMutation({
    mutationFn: (v: { gift: Gift; quantity: number; key: string; voucher: boolean }) =>
      api<GiftReceipt>("POST", `${COMMERCE}/broadcasts/${encodeURIComponent(broadcastId)}/gifts`, {
        headers: { "Idempotency-Key": v.key },
        body: { gift_id: v.gift.id, quantity: v.quantity, use_voucher: v.voucher },
      }),
    onSuccess: (r, v) => {
      queryClient.setQueryData<Wallet>(liveKeys.wallet, (w) => (w && typeof r.balance === "number" ? { ...w, balance: r.balance } : w));
      if (v.voucher) void queryClient.invalidateQueries({ queryKey: liveKeys.wallet });
    },
    onError: () => void queryClient.invalidateQueries({ queryKey: liveKeys.wallet }),
  });
}

/** In-memory key store for payment intents (the app process is the "session"). */
const keySlots = new Map<string, string>();
export const memoryKeyStore = {
  getItem: (k: string) => keySlots.get(k) ?? null,
  setItem: (k: string, v: string) => void keySlots.set(k, v),
  removeItem: (k: string) => void keySlots.delete(k),
};

/* ---- Live lane ------------------------------------------------------------ */

type LaneFrame = { type: string; [k: string]: unknown };
export type ArrivedGift = GiftFrame & { arrived: number };
export type ReactionBurst = { id: number; emoji: string; left: number };

export const LIVE_REACTIONS = { heart: "❤️", fire: "🔥", clap: "👏", laugh: "😂", wow: "😮" } as const;
export type ReactionKey = keyof typeof LIVE_REACTIONS;

export type LaneState = {
  online: boolean;
  canChat: boolean;
  viewers: number;
  lines: ChatLine[];
  gifts: ArrivedGift[];
  bursts: ReactionBurst[];
  notice: string | null;
  ended: boolean;
  removed: boolean;
  /** The caller's lane role from hello: HOST, COHOST, MODERATOR or "". */
  role: string;
};

const INITIAL: LaneState = { online: false, canChat: false, viewers: 0, lines: [], gifts: [], bursts: [], notice: null, ended: false, removed: false, role: "" };

/**
 * The live lane while the screen is open and the app is in front: a fresh
 * Broadcast ticket per connection, reconnect with backoff (1 s → 15 s),
 * closed in the background. Never reconnects after "removed".
 */
export function useLiveLane(broadcastId: string) {
  const [state, setState] = useState<LaneState>(INITIAL);
  const ws = useRef<WebSocket | null>(null);

  useEffect(() => {
    let closed = false;
    let removed = false;
    let backoff = 1_000;
    let timer: ReturnType<typeof setTimeout> | null = null;
    let burstId = 0;

    const handle = (f: LaneFrame) => {
      switch (f.type) {
        case "hello": {
          const hist = Array.isArray(f.history) ? (f.history as ChatLine[]) : [];
          setState((s) => ({ ...s, canChat: Boolean(f.can_chat), viewers: Number(f.viewers) || 0, role: typeof f.role === "string" ? f.role : "", lines: mergeLines(s.lines, hist) }));
          break;
        }
        case "viewers":
          setState((s) => ({ ...s, viewers: Number(f.n) || 0 }));
          break;
        case "chat":
          setState((s) => ({ ...s, lines: mergeLines(s.lines, [f as unknown as ChatLine]) }));
          break;
        case "deleted":
          setState((s) => ({ ...s, lines: s.lines.filter((l) => l.id !== f.id) }));
          break;
        case "reactions": {
          const counts = (f.counts ?? {}) as Record<string, number>;
          const add: ReactionBurst[] = [];
          for (const [k, n] of Object.entries(counts)) {
            const emoji = LIVE_REACTIONS[k as ReactionKey];
            for (let i = 0; i < Math.min(n, 6) && emoji; i++) add.push({ id: ++burstId, emoji, left: 10 + Math.random() * 80 });
          }
          if (add.length) setState((s) => ({ ...s, bursts: [...s.bursts.slice(-24), ...add] }));
          break;
        }
        case "gift":
          if (isGiftFrame(f)) {
            const g = f as GiftFrame;
            const line: ChatLine = {
              id: g.gift_send_id,
              user_id: g.sender_id,
              text: "",
              at: g.at,
              gift: { sku: g.sku, quantity: g.quantity, tier: g.tier, effect: g.effect },
            };
            setState((s) =>
              s.gifts.some((x) => x.gift_send_id === g.gift_send_id)
                ? s
                : { ...s, lines: mergeLines(s.lines, [line]), gifts: [...s.gifts.slice(-4), { ...g, arrived: Date.now() }] },
            );
          }
          break;
        case "moderation":
          if (f.action === "SLOW_MODE") setState((s) => ({ ...s, notice: null }));
          break;
        case "error":
          setState((s) => ({ ...s, notice: typeof f.code === "string" ? f.code : "error" }));
          break;
        case "ended":
          setState((s) => ({ ...s, ended: true }));
          break;
        case "removed":
          removed = true;
          setState((s) => ({ ...s, removed: true }));
          break;
      }
    };

    const connect = async () => {
      if (closed || removed || AppState.currentState !== "active") return;
      try {
        const tk = await api<LiveTicket>("POST", `/api/gw/broadcast/v1/broadcasts/${encodeURIComponent(broadcastId)}/ticket`);
        if (closed) return;
        const sock = new WebSocket(`${tk.ws_url}${tk.ws_url.includes("?") ? "&" : "?"}ticket=${encodeURIComponent(tk.ticket)}`);
        ws.current = sock;
        sock.onopen = () => {
          backoff = 1_000;
          setState((s) => ({ ...s, online: true, canChat: tk.can_chat }));
        };
        sock.onmessage = (ev) => {
          let f: LaneFrame;
          try {
            f = JSON.parse(String(ev.data)) as LaneFrame;
          } catch {
            return;
          }
          if (f.type === "batch" && Array.isArray(f.frames)) (f.frames as LaneFrame[]).forEach(handle);
          else handle(f);
        };
        sock.onclose = () => {
          if (ws.current === sock) ws.current = null;
          setState((s) => ({ ...s, online: false }));
          schedule();
        };
      } catch {
        schedule();
      }
    };
    const schedule = () => {
      if (closed || removed || AppState.currentState !== "active") return;
      if (timer) clearTimeout(timer);
      timer = setTimeout(() => void connect(), backoff);
      backoff = Math.min(backoff * 2, 15_000);
    };

    const sub = AppState.addEventListener("change", (st) => {
      if (st === "active") {
        backoff = 1_000;
        if (!ws.current) void connect();
      } else {
        if (timer) clearTimeout(timer);
        ws.current?.close();
      }
    });
    void connect();
    return () => {
      closed = true;
      sub.remove();
      if (timer) clearTimeout(timer);
      ws.current?.close();
      ws.current = null;
    };
  }, [broadcastId]);

  // Reaction bubbles float away; gifts leave the overlay after their effect (max 20 s).
  useEffect(() => {
    if (!state.bursts.length) return;
    const id = setTimeout(() => setState((s) => ({ ...s, bursts: s.bursts.slice(Math.min(s.bursts.length, 6)) })), 1_600);
    return () => clearTimeout(id);
  }, [state.bursts]);

  const sendFrame = useCallback((v: unknown) => {
    const s = ws.current;
    if (s?.readyState !== WebSocket.OPEN) return false;
    s.send(JSON.stringify(v));
    return true;
  }, []);
  const sendChat = useCallback((text: string) => sendFrame({ type: "chat", text, nonce: Crypto.randomUUID() }), [sendFrame]);
  const react = useCallback((key: ReactionKey) => sendFrame({ type: "react", key }), [sendFrame]);
  /** Stage and moderators delete a chat line (the lane checks the role). */
  const remove = useCallback((id: string) => sendFrame({ type: "delete", id }), [sendFrame]);
  const dropGift = useCallback((id: string) => setState((s) => ({ ...s, gifts: s.gifts.filter((g) => g.gift_send_id !== id) })), []);
  const clearNotice = useCallback(() => setState((s) => ({ ...s, notice: null })), []);

  return { ...state, sendChat, react, remove, dropGift, clearNotice };
}

/** Display names of lane authors, resolved 50 at a time and cached. */
export function useLiveNames(ids: string[]) {
  const key = [...new Set(ids.filter(Boolean))].sort().slice(-50).join(",");
  return useQuery({
    queryKey: liveKeys.names(key),
    enabled: key.length > 0,
    staleTime: 5 * 60_000,
    placeholderData: (prev) => prev,
    queryFn: () => api<{ profiles: Record<string, ProfileRef> }>("GET", "/api/bff/live/profiles", { query: { ids: key } }).then((r) => r.profiles),
  });
}
