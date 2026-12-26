/** Upstreams of the ops BFF. Every base URL comes from here, never from a request. */
const env = (name: string, fallback: string) => (process.env[name]?.trim() || fallback).replace(/\/+$/, "");

type Upstream = { url: string; ops: boolean };
const up = (name: string, port: number, ops = true): Upstream => ({ url: env(`${name}_INTERNAL_URL`, `http://127.0.0.1:${port}`), ops });

/** ops: the service answers /ops/v1; the others are only probed for health. */
export const SERVICES: Record<string, Upstream> = {
  identity: up("IDENTITY", 8081),
  community: up("COMMUNITY", 8082),
  messaging: up("MESSAGING", 8083),
  subscription: up("SUBSCRIPTION", 8086),
  media: up("MEDIA", 8087),
  cosmetics: up("COSMETICS", 8091),
  publishing: up("PUBLISHING", 8092),
  broadcast: up("BROADCAST", 8093),
  commerce: up("COMMERCE", 8094),
  payment: up("PAYMENT", 8096),
  search: up("SEARCH", 8090),
  qa: up("QA", 8088),
  catchup: up("CATCHUP", 8089),
  interpreter: up("INTERPRETER", 8097),
  "voice-memory": up("VOICE_MEMORY", 8098),
  lens: up("LENS", 8100),
  moderation: up("MODERATION", 8101),
  "gateway-auth": up("GATEWAY_AUTH", 8080, false),
  realtime: up("REALTIME", 8084, false),
  notification: up("NOTIFICATION", 8085, false),
};

/** LOCAL, DEV or PROD: the environment strip. */
export const opsEnv = () => env("OPS_ENV", "LOCAL").toUpperCase();

/** The key only this BFF holds; empty means the console cannot sign anyone in. */
export const bffKey = () => process.env.OPS_BFF_KEY?.trim() ?? "";

/** X-Forwarded-For is the browser's word unless a proxy we run appends to it. */
export const trustProxy = () => process.env.OPS_TRUST_PROXY === "1";
