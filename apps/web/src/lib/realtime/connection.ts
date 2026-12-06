"use client";

/**
 * One Realtime WebSocket per tab (realtime-api-plan protocol v1).
 *
 * - Ticket from the BFF (POST /api/realtime/ticket), so the browser never
 *   holds the access token; the ticket is single-use and lives 30s.
 * - Subscriptions are reference counted: several components can follow the
 *   same channel; the socket sends `sub`/`unsub` only on the first/last.
 * - Reconnect with full-jitter backoff; 4401 refreshes the session first.
 * - `reauth_required` (a minute before the token expires): refresh the
 *   session, fetch a fresh ticket and send `reauth`, so the socket survives
 *   token renewal without a reconnect.
 * - `typing(channelId)` announces typing (throttled to one frame per 3s).
 * - Frames are handed to `onFrame`; the provider turns them into cache work.
 */

import { backoffMs, closeAction, retryAfterMs, type ServerFrame } from "@/lib/realtime/routing";
import { renewSession } from "@/lib/bff/renew-session";

export type ConnectionState = "idle" | "connecting" | "open" | "reconnecting" | "offline";

type Listener = (s: ConnectionState) => void;

type Options = {
  onFrame: (f: ServerFrame) => void;
  /** Called on 4401 before reconnecting (e.g. NextAuth getSession()). */
  refreshSession: () => Promise<unknown>;
  /** Fallback when the ticket response has no ws_url. */
  defaultUrl?: string;
};

const MAX_IDS_PER_FRAME = 100;

export class RealtimeConnection {
  private ws: WebSocket | null = null;
  private state: ConnectionState = "idle";
  private listeners = new Set<Listener>();
  private channels = new Map<string, number>();
  private communities = new Map<string, number>();
  private attempt = 0;
  private timer: ReturnType<typeof setTimeout> | null = null;
  private ping: ReturnType<typeof setInterval> | null = null;
  private stopped = true;
  private refCounter = 0;
  private typedAt = new Map<string, number>();

  constructor(private readonly opts: Options) {}

  get current(): ConnectionState {
    return this.state;
  }

  onState(l: Listener): () => void {
    this.listeners.add(l);
    l(this.state);
    return () => this.listeners.delete(l);
  }

  start() {
    if (!this.stopped) return;
    this.stopped = false;
    window.addEventListener("online", this.handleOnline);
    window.addEventListener("offline", this.handleOffline);
    void this.connect();
  }

  stop() {
    this.stopped = true;
    window.removeEventListener("online", this.handleOnline);
    window.removeEventListener("offline", this.handleOffline);
    this.clearTimers();
    this.ws?.close(1000, "bye");
    this.ws = null;
    this.setState("idle");
  }

  /** Follow a channel's stream; returns the release function. */
  followChannel(id: string): () => void {
    return this.follow(this.channels, "channel_ids", id);
  }

  /** Follow a community's stream (tree, members, revocation). */
  followCommunity(id: string): () => void {
    return this.follow(this.communities, "community_ids", id);
  }

  private follow(map: Map<string, number>, field: "channel_ids" | "community_ids", id: string): () => void {
    const n = map.get(id) ?? 0;
    map.set(id, n + 1);
    if (n === 0) this.send("sub", { [field]: [id] });
    let released = false;
    return () => {
      if (released) return;
      released = true;
      const left = (map.get(id) ?? 1) - 1;
      if (left <= 0) {
        map.delete(id);
        this.send("unsub", { [field]: [id] });
      } else {
        map.set(id, left);
      }
    };
  }

  /** Tell the channel this user is typing (server throttles too). */
  typing(channelId: string) {
    const now = Date.now();
    if (now - (this.typedAt.get(channelId) ?? 0) < 3_000) return;
    this.typedAt.set(channelId, now);
    this.send("typing", { channel_id: channelId });
  }

  /** Drop ids the server revoked (it already unsubscribed them). */
  forget(channelIds: string[], communityIds: string[]) {
    channelIds.forEach((id) => this.channels.delete(id));
    communityIds.forEach((id) => this.communities.delete(id));
  }

  private handleOnline = () => {
    if (this.state === "offline") {
      this.attempt = 0;
      void this.connect();
    }
  };

  private handleOffline = () => {
    this.clearTimers();
    this.ws?.close(4000, "offline");
    this.setState("offline");
  };

  private setState(s: ConnectionState) {
    if (s === this.state) return;
    this.state = s;
    this.listeners.forEach((l) => l(s));
  }

  private send(op: string, d: unknown) {
    if (this.ws?.readyState !== WebSocket.OPEN) return; // resubscribed on open
    this.ws.send(JSON.stringify({ op, d, ref: String(++this.refCounter) }));
  }

  private resubscribe() {
    const chunks = (ids: string[]) => {
      const out: string[][] = [];
      for (let i = 0; i < ids.length; i += MAX_IDS_PER_FRAME) out.push(ids.slice(i, i + MAX_IDS_PER_FRAME));
      return out;
    };
    for (const ids of chunks([...this.communities.keys()])) this.send("sub", { community_ids: ids });
    for (const ids of chunks([...this.channels.keys()])) this.send("sub", { channel_ids: ids });
  }

  private clearTimers() {
    if (this.timer) clearTimeout(this.timer);
    if (this.ping) clearInterval(this.ping);
    this.timer = null;
    this.ping = null;
  }

  private async connect() {
    if (this.stopped) return;
    if (typeof navigator !== "undefined" && navigator.onLine === false) {
      this.setState("offline");
      return;
    }
    this.setState(this.attempt === 0 ? "connecting" : "reconnecting");
    let url: string;
    try {
      const t = await this.fetchTicket();
      if (t === "signed-out") {
        this.stopped = true;
        this.setState("idle");
        return;
      }
      const base = t.wsUrl || this.opts.defaultUrl;
      if (!base) throw new Error("no realtime url");
      url = `${base}${base.includes("?") ? "&" : "?"}ticket=${encodeURIComponent(t.ticket)}`;
    } catch {
      this.scheduleReconnect();
      return;
    }
    if (this.stopped) return;
    const ws = new WebSocket(url);
    this.ws = ws;
    ws.onmessage = (e) => {
      let frame: ServerFrame;
      try {
        frame = JSON.parse(typeof e.data === "string" ? e.data : "") as ServerFrame;
      } catch {
        return;
      }
      if (frame.op === "hello") {
        this.attempt = 0;
        this.setState("open");
        const hb = Number((frame.d as { heartbeat_ms?: number } | undefined)?.heartbeat_ms) || 30_000;
        if (this.ping) clearInterval(this.ping);
        this.ping = setInterval(() => this.send("ping", {}), hb);
        this.resubscribe();
      }
      if (frame.op === "reauth_required") void this.reauth();
      if (frame.op === "reconnect") {
        const after = Number((frame.d as { after_ms?: number } | undefined)?.after_ms) || 0;
        ws.close(4000, "server asked to reconnect");
        this.clearTimers();
        this.timer = setTimeout(() => void this.connect(), after);
      }
      this.opts.onFrame(frame);
    };
    ws.onclose = (e) => {
      if (this.ws !== ws) return;
      this.ws = null;
      if (this.ping) clearInterval(this.ping);
      this.ping = null;
      if (this.stopped || this.state === "offline" || e.code === 4000) return;
      const action = closeAction(e.code);
      if (action === "stop") {
        this.setState("idle");
        return;
      }
      if (action === "refresh-session") {
        this.setState("reconnecting");
        void this.opts.refreshSession().finally(() => void this.connect());
        return;
      }
      this.scheduleReconnect(retryAfterMs(e.code, e.reason));
    };
  }

  private async fetchTicket(): Promise<{ ticket: string; wsUrl: string | null } | "signed-out"> {
    const send = () => fetch("/api/realtime/ticket", { method: "POST", credentials: "same-origin", cache: "no-store" });
    let res = await send();
    // An expired access token: renew the session cookie once, then retry.
    if (res.status === 401 && (await renewSession())) res = await send();
    if (res.status === 401) return "signed-out";
    if (!res.ok) throw new Error(`ticket ${res.status}`);
    return (await res.json()) as { ticket: string; wsUrl: string | null };
  }

  /** Renew the socket's authorization in place (no reconnect, no resubscribe). */
  private async reauth() {
    try {
      await this.opts.refreshSession();
      const t = await this.fetchTicket();
      if (t !== "signed-out") this.send("reauth", { ticket: t.ticket });
    } catch {
      // The server closes with 4401 at expiry; the reconnect path takes over.
    }
  }

  private scheduleReconnect(minDelayMs = 0) {
    if (this.stopped) return;
    this.setState("reconnecting");
    // A 4429 (node over its admission rate) sets a floor; jitter stays on top.
    const delay = minDelayMs + backoffMs(this.attempt++);
    if (this.timer) clearTimeout(this.timer);
    this.timer = setTimeout(() => void this.connect(), delay);
  }
}
