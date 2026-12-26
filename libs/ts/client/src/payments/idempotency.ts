/**
 * Idempotency keys for money actions (GL-ADR-058). One key per *intent to
 * pay* — the same scope (what is bought) and parameters — kept in
 * sessionStorage so it survives a closed dialog or a remount:
 *
 *   - a retry after a network error, a timeout or a 5xx reuses the key, so
 *     the server answers the first attempt instead of charging again;
 *   - a final answer (paid, declined, refused by a rule) retires it, so the
 *     next try is a new payment;
 *   - other parameters (another package, another card) are another intent.
 *
 * Pure (storage injected), so node --test covers it.
 */

export type KeyStore = {
  getItem(slot: string): string | null;
  setItem(slot: string, value: string): void;
  removeItem(slot: string): void;
};

const PREFIX = "glitch:pay:";

/** RFC 4122 v4 UUID; works outside secure contexts (no randomUUID there). */
export function uuidV4(random?: (b: Uint8Array) => Uint8Array): string {
  if (!random && typeof crypto !== "undefined" && typeof crypto.randomUUID === "function") return crypto.randomUUID();
  const b: Uint8Array = random ? random(new Uint8Array(16)) : crypto.getRandomValues(new Uint8Array(16));
  b[6] = ((b[6] ?? 0) & 0x0f) | 0x40;
  b[8] = ((b[8] ?? 0) & 0x3f) | 0x80;
  const h = Array.from(b, (x) => x.toString(16).padStart(2, "0")).join("");
  return `${h.slice(0, 8)}-${h.slice(8, 12)}-${h.slice(12, 16)}-${h.slice(16, 20)}-${h.slice(20)}`;
}

/** The key of this intent: reused while the parameters stay the same. */
export function intentKey(store: KeyStore | null, scope: string, params: string, make: () => string = () => uuidV4()): string {
  const slot = PREFIX + scope;
  try {
    const raw = store?.getItem(slot);
    if (raw) {
      const prev = JSON.parse(raw) as { params?: string; id?: string };
      if (prev.params === params && typeof prev.id === "string") return prev.id;
    }
  } catch {
    /* unreadable storage: a fresh key */
  }
  const id = make();
  try {
    store?.setItem(slot, JSON.stringify({ params, id }));
  } catch {
    /* private mode: the key lives for this call only */
  }
  return id;
}

/** Retires the intent's key after a final answer. */
export function retireKey(store: KeyStore | null, scope: string): void {
  try {
    store?.removeItem(PREFIX + scope);
  } catch {
    /* ignore */
  }
}

/**
 * "retry" when the outcome is unknown (no answer, timeout, 408/425/429,
 * 5xx): keep the key so a retry replays. "final" otherwise.
 */
export function outcomeOf(err: unknown): "retry" | "final" {
  if (err === null || err === undefined) return "final";
  const status = typeof err === "object" && "status" in err ? Number((err as { status: unknown }).status) : NaN;
  if (Number.isNaN(status)) return "retry"; // fetch failed / aborted: the request may have landed
  return status >= 500 || status === 408 || status === 425 || status === 429 ? "retry" : "final";
}

/** sessionStorage when available (browser), else null. */
export function sessionKeyStore(): KeyStore | null {
  try {
    return typeof window !== "undefined" ? window.sessionStorage : null;
  } catch {
    return null;
  }
}
