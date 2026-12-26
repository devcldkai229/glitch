/**
 * Leaderboard push (GL-ADR-055): one shared WebSocket to the live lane's
 * `/live/board` while any leaderboard is on screen. Frames are hints only
 * (`{"type":"board"}`); the page refetches its data through the BFF, so the
 * socket carries no ranks, ids or amounts and needs no ticket. Reconnects
 * with capped, jittered backoff; closes when the last listener leaves.
 */

type Listener = () => void;

const DEFAULT_URL = "ws://127.0.0.1:8095/live/board";

let socket: WebSocket | null = null;
let connected = false;
let retry = 0;
let timer: ReturnType<typeof setTimeout> | null = null;
const hints = new Set<Listener>();
const status = new Set<Listener>();

function url(): string {
  return process.env.NEXT_PUBLIC_LIVE_BOARD_WS_URL || DEFAULT_URL;
}

function setConnected(v: boolean) {
  if (connected === v) return;
  connected = v;
  for (const l of status) l();
}

function open() {
  if (socket || hints.size === 0 || typeof WebSocket === "undefined") return;
  let ws: WebSocket;
  try {
    ws = new WebSocket(url());
  } catch {
    schedule();
    return;
  }
  socket = ws;
  ws.onopen = () => {
    retry = 0;
    setConnected(true);
  };
  ws.onmessage = (e) => {
    if (typeof e.data !== "string" || !e.data.includes('"board"')) return;
    for (const l of hints) l();
  };
  ws.onclose = () => {
    if (socket === ws) socket = null;
    setConnected(false);
    schedule();
  };
  ws.onerror = () => ws.close();
}

function schedule() {
  if (timer || hints.size === 0) return;
  const base = Math.min(30_000, 1_000 * 2 ** Math.min(retry, 5));
  retry++;
  timer = setTimeout(() => {
    timer = null;
    open();
  }, base / 2 + Math.random() * (base / 2));
}

function shutdown() {
  if (timer) clearTimeout(timer);
  timer = null;
  retry = 0;
  const ws = socket;
  socket = null;
  if (ws) {
    ws.onclose = null;
    ws.close();
  }
  setConnected(false);
}

/** Calls `onHint` on every leaderboard change; returns the unsubscribe. */
export function subscribeBoard(onHint: Listener): () => void {
  hints.add(onHint);
  open();
  return () => {
    hints.delete(onHint);
    if (hints.size === 0) shutdown();
  };
}

/** For useSyncExternalStore: whether the push socket is open. */
export function subscribeBoardStatus(l: Listener): () => void {
  status.add(l);
  return () => status.delete(l);
}

export function boardConnected(): boolean {
  return connected;
}
