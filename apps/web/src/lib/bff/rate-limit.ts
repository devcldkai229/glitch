/**
 * Token-bucket rate limiting for the BFF (cache penetration layer 1), on the
 * Redis cache cluster so every Next.js instance shares one budget. Server
 * only. Fails open when Redis is unavailable: the services still validate
 * and authorize every request; this layer only sheds abusive bursts.
 */

import { Cluster, Redis } from "ioredis";

export type Bucket = { capacity: number; refillPerSec: number };

/** Budgets: anonymous auth endpoints are tight, signed-in traffic generous. */
export const BUCKETS = {
  publicIp: { capacity: 20, refillPerSec: 20 / 60 }, // 20/min burst, 20/min sustained
  user: { capacity: 120, refillPerSec: 10 }, // 120 burst, 600/min sustained
  // Designer Studio asset uploads: their own budget so a large import never
  // starves the rest of the app (and vice versa). The importer paces itself
  // below this (≈4/s) and honours Retry-After.
  designerUpload: { capacity: 30, refillPerSec: 5 },
  // One budget shared by every anonymous caller: caps email-sending auth
  // routes (sign-up, resend, forgot password) even across rotating IPs.
  publicGlobal: { capacity: 300, refillPerSec: 300 / 60 },
} satisfies Record<string, Bucket>;

// KEYS[1] bucket; ARGV: capacity, refill/s, now ms. Returns {allowed, retryAfterMs}.
const SCRIPT = `
local cap = tonumber(ARGV[1]); local rate = tonumber(ARGV[2]); local now = tonumber(ARGV[3])
local b = redis.call('HMGET', KEYS[1], 't', 'ts')
local tokens = tonumber(b[1]); local ts = tonumber(b[2])
if tokens == nil then tokens = cap; ts = now end
tokens = math.min(cap, tokens + (now - ts) / 1000 * rate)
local allowed = 0; local retry = 0
if tokens >= 1 then tokens = tokens - 1; allowed = 1 else retry = math.ceil((1 - tokens) / rate * 1000) end
redis.call('HSET', KEYS[1], 't', tokens, 'ts', now)
redis.call('PEXPIRE', KEYS[1], math.ceil(cap / rate * 1000) + 1000)
return {allowed, retry}`;

type Client = Redis | Cluster;
let client: Client | null | undefined;

function addrs(): string[] {
  return (process.env.CACHE_REDIS_ADDRS ?? "").split(",").map((s) => s.trim()).filter(Boolean);
}

function getClient(): Client | null {
  if (client !== undefined) return client;
  const list = addrs();
  if (list.length === 0) return (client = null);
  const nodes = list.map((a) => {
    const [host, port] = a.split(":");
    return { host, port: Number(port) };
  });
  const remap = process.env.CACHE_REDIS_HOST_REMAP === "1";
  const opts = { lazyConnect: false, maxRetriesPerRequest: 1, connectTimeout: 1000, commandTimeout: 150, enableOfflineQueue: false };
  client =
    nodes.length > 1
      ? new Cluster(nodes, {
          redisOptions: opts,
          enableOfflineQueue: false,
          // Compose nodes announce container names; host-run Next maps them to 127.0.0.1.
          natMap: remap
            ? (key: string) => {
                const [host, port] = key.split(":");
                return host.startsWith("glitch-redis-cache-") ? { host: "127.0.0.1", port: Number(port) } : null;
              }
            : undefined,
        })
      : new Redis({ ...opts, host: nodes[0].host, port: nodes[0].port });
  client.on("error", () => {
    /* fail open; ioredis reconnects */
  });
  return client;
}

/**
 * The shared BFF cache Redis (null when CACHE_REDIS_ADDRS is unset). Used by
 * short-lived one-time values such as mobile sign-in codes, which fail closed
 * when Redis is down (unlike the limiter, which fails open).
 */
export function bffRedis(): Client | null {
  return getClient();
}

/** Pure bucket math (shared with tests): returns [allowed, retryAfterMs, tokensLeft]. */
export function takeToken(state: { tokens: number; ts: number } | null, b: Bucket, now: number): [boolean, number, number] {
  let tokens = state ? Math.min(b.capacity, state.tokens + ((now - state.ts) / 1000) * b.refillPerSec) : b.capacity;
  if (tokens >= 1) {
    tokens -= 1;
    return [true, 0, tokens];
  }
  return [false, Math.ceil(((1 - tokens) / b.refillPerSec) * 1000), tokens];
}

/** Charges one token; null = allowed (or limiter unavailable), else retry-after seconds. */
export async function rateLimit(key: string, b: Bucket): Promise<number | null> {
  const c = getClient();
  if (!c) return null;
  try {
    // Hash tag keeps the bucket's hash fields in one cluster slot.
    const res = (await c.eval(SCRIPT, 1, `rl:bff:{${key}}`, b.capacity, b.refillPerSec, Date.now())) as [number, number];
    return res[0] === 1 ? null : Math.max(1, Math.ceil(res[1] / 1000));
  } catch {
    return null;
  }
}

/**
 * Client IP for anonymous budgets. The left part of X-Forwarded-For is client
 * controlled, so the address is taken `hops` entries from the right: the one
 * appended by the outermost trusted proxy (Traefik → 1, the default; set
 * BFF_TRUSTED_PROXY_HOPS for a CDN/ALB in front).
 */
export function clientIp(headers: Headers, hops = trustedHops()): string {
  const xff = headers.get("x-forwarded-for");
  if (xff) {
    const parts = xff.split(",").map((s) => s.trim()).filter(Boolean);
    const ip = parts[Math.max(0, parts.length - hops)];
    if (ip) return ip.slice(0, 64);
  }
  return (headers.get("x-real-ip") ?? "direct").slice(0, 64);
}

function trustedHops(): number {
  const n = Number(process.env.BFF_TRUSTED_PROXY_HOPS ?? "1");
  return Number.isInteger(n) && n >= 1 && n <= 5 ? n : 1;
}

/** Anonymous budget: per IP, then the shared global bucket. */
export async function rateLimitAnonymous(headers: Headers): Promise<number | null> {
  return (await rateLimit(`ip:${clientIp(headers)}`, BUCKETS.publicIp)) ?? (await rateLimit("anon:global", BUCKETS.publicGlobal));
}
