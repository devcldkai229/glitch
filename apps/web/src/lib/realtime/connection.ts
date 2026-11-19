"use client";

/**
 * One Realtime WebSocket per tab (realtime-api-plan protocol v1).
 *
 * - Ticket from the BFF (POST /api/realtime/ticket), so the browser never
 *   holds the access token; the ticket is single-use and lives 30s.
 * - Subscriptions are reference counted: several components can follow the
 *   same channel; the socket sends `sub`/`unsub` only on the first/last.
 * - Reconnect with full-jitter backoff; 4401 refreshes the session first.
 * - Frames are handed to `onFrame`; the provider turns them into cache work.
 */

import { backoffMs, closeAction, type ServerFrame } from "@/lib/realtime/routing";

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
      const res = await fetch("/api/realtime/ticket", { method: "POST", credentials: "same-origin", cache: "no-store" });
      if (res.status === 401) {
        this.stopped = true;
        this.setState("idle");
        return;
      }
      if (!res.ok) throw new Error(`ticket ${res.status}`);
      const body = (await res.json()) as { ticket: string; wsUrl: string | null };
      const base = body.wsUrl || this.opts.defaultUrl;
      if (!base) throw new Error("no realtime url");
      url = `${base}${base.includes("?") ? "&" : "?"}ticket=${encodeURIComponent(body.ticket)}`;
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
      this.scheduleReconnect();
    };
  }

  private scheduleReconnect() {
    if (this.stopped) return;
    this.setState("reconnecting");
    const delay = backoffMs(this.attempt++);
    if (this.timer) clearTimeout(this.timer);
    this.timer = setTimeout(() => void this.connect(), delay);
  }
}
