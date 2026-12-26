/**
 * One Realtime WebSocket for the app (realtime-api-plan protocol v1), ported
 * from apps/web/src/lib/realtime/connection.ts with the routing rules shared
 * through @glitch/client/realtime/routing.
 *
 * Mobile differences:
 * - The socket closes when the app goes to the background and reconnects on
 *   return (AppState), so a phone in a pocket holds no socket and no radio.
 *   Pushes cover the background.
 * - Frames are not applied one by one: the handler collects work and the
 *   owner flushes it once per animation frame (see realtime-sync.ts).
 */
import { AppState, type AppStateStatus } from "react-native";
import { backoffMs, closeAction, retryAfterMs, type ServerFrame } from "@glitch/client/realtime/routing";
import { ApiError, refreshSession } from "./api";
import { realtimeTicket } from "./bff";

export type ConnectionState = "idle" | "connecting" | "open" | "reconnecting" | "background";

const MAX_IDS_PER_FRAME = 100;

export class RealtimeConnection {
  private ws: WebSocket | null = null;
  private state: ConnectionState = "idle";
  private listeners = new Set<(s: ConnectionState) => void>();
  private channels = new Map<string, number>();
  private communities = new Map<string, number>();
  private attempt = 0;
  private timer: ReturnType<typeof setTimeout> | null = null;
  private ping: ReturnType<typeof setInterval> | null = null;
  private stopped = true;
  private refCounter = 0;
  private typedAt = new Map<string, number>();
  private appState: AppStateStatus = (AppState.currentState ?? "active") as AppStateStatus;
  private appSub: { remove: () => void } | null = null;

  constructor(private readonly onFrame: (f: ServerFrame) => void) {}

  get current(): ConnectionState {
    return this.state;
  }

  onState(l: (s: ConnectionState) => void): () => void {
    this.listeners.add(l);
    l(this.state);
    return () => {
      this.listeners.delete(l);
    };
  }

  start() {
    if (!this.stopped) return;
    this.stopped = false;
    this.appSub = AppState.addEventListener("change", this.handleAppState);
    if (this.appState === "active") void this.connect();
    else this.setState("background");
  }

  stop() {
    this.stopped = true;
    this.appSub?.remove();
    this.appSub = null;
    this.clearTimers();
    this.ws?.close(1000, "bye");
    this.ws = null;
    this.channels.clear();
    this.communities.clear();
    this.setState("idle");
  }

  followChannel(id: string): () => void {
    return this.follow(this.channels, "channel_ids", id);
  }

  followCommunity(id: string): () => void {
    return this.follow(this.communities, "community_ids", id);
  }

  isFollowingChannel(id: string): boolean {
    return this.channels.has(id);
  }

  typing(channelId: string) {
    const now = Date.now();
    if (now - (this.typedAt.get(channelId) ?? 0) < 3_000) return;
    this.typedAt.set(channelId, now);
    this.send("typing", { channel_id: channelId });
  }

  forget(channelIds: string[], communityIds: string[]) {
    channelIds.forEach((id) => this.channels.delete(id));
    communityIds.forEach((id) => this.communities.delete(id));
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

  private handleAppState = (next: AppStateStatus) => {
    const prev = this.appState;
    this.appState = next;
    if (this.stopped) return;
    if (next === "active" && prev !== "active") {
      this.attempt = 0;
      void this.connect();
    } else if (next !== "active" && prev === "active") {
      this.clearTimers();
      const ws = this.ws;
      this.ws = null;
      ws?.close(4000, "background");
      this.setState("background");
    }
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
    if (this.stopped || this.appState !== "active") return;
    if (this.ws && this.ws.readyState <= WebSocket.OPEN) return;
    this.setState(this.attempt === 0 ? "connecting" : "reconnecting");
    let url: string;
    try {
      const t = await realtimeTicket();
      if (!t.wsUrl) throw new Error("no realtime url");
      url = `${t.wsUrl}${t.wsUrl.includes("?") ? "&" : "?"}ticket=${encodeURIComponent(t.ticket)}`;
    } catch (err) {
      if (err instanceof ApiError && err.status === 401) {
        this.stop(); // signed out; the auth gate takes over
        return;
      }
      this.scheduleReconnect();
      return;
    }
    if (this.stopped || this.appState !== "active") return;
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
        this.ws = null;
        ws.close(4000, "server asked to reconnect");
        this.clearTimers();
        this.timer = setTimeout(() => void this.connect(), after);
      }
      this.onFrame(frame);
    };
    ws.onclose = (e) => {
      if (this.ws !== ws) return;
      this.ws = null;
      if (this.ping) clearInterval(this.ping);
      this.ping = null;
      if (this.stopped || this.appState !== "active" || e.code === 4000) return;
      const action = closeAction(e.code);
      if (action === "stop") {
        this.setState("idle");
        return;
      }
      if (action === "refresh-session") {
        this.setState("reconnecting");
        void refreshSession().finally(() => void this.connect());
        return;
      }
      this.scheduleReconnect(retryAfterMs(e.code, e.reason ?? ""));
    };
  }

  private async reauth() {
    try {
      await refreshSession();
      const t = await realtimeTicket();
      this.send("reauth", { ticket: t.ticket });
    } catch {
      // The server closes with 4401 at expiry; the reconnect path takes over.
    }
  }

  private scheduleReconnect(minDelayMs = 0) {
    if (this.stopped) return;
    this.setState("reconnecting");
    const delay = minDelayMs + backoffMs(this.attempt++);
    if (this.timer) clearTimeout(this.timer);
    this.timer = setTimeout(() => void this.connect(), delay);
  }
}
