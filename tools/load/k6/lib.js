// Shared helpers for the GLITCH Live k6 scripts (local, through Traefik).
import { SharedArray } from "k6/data";

const DIR = __ENV.LOAD_DIR || "E:/glitch-tools/load";
export const tokens = new SharedArray("tokens", () => JSON.parse(open(`${DIR}/tokens.json`)));
export const rooms = new SharedArray("rooms", () => JSON.parse(open(`${DIR}/rooms.json`)));
export const EDGE = __ENV.EDGE || "http://127.0.0.1";

/** Request params for a Traefik host (api.localhost, hls.localhost, ...). */
export function params(host, token, name, extra = {}) {
  const headers = { Host: host, "Content-Type": "application/json", ...(extra.headers || {}) };
  if (token) headers.Authorization = `Bearer ${token}`;
  return { headers, tags: { name }, timeout: extra.timeout || "15s" };
}

export const pick = (arr, i) => arr[i % arr.length];

/** http://hls.localhost/live/x/index.m3u8 -> { host, path } */
export function split(url) {
  const m = /^(?:https?|wss?):\/\/([^/]+)(\/.*)?$/.exec(url);
  return { host: m[1], path: m[2] || "/" };
}
