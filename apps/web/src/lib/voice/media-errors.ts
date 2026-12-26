/**
 * Classifies getUserMedia / getDisplayMedia failures (GL-ADR-032) so the UI
 * can say what is actually wrong and what fixes it. Pure (node --test).
 */

export type MediaFailure =
  /** The user or the browser blocked access (site permission). */
  | "denied"
  /** Another app holds the device (Windows: Zoom, OBS, another browser…). */
  | "busy"
  /** No such device (none plugged in, or the saved one was removed). */
  | "none"
  /** The page is not a secure context (HTTP on a LAN IP): no capture API at all. */
  | "insecure"
  /** The user closed the screen picker without choosing: not an error. */
  | "cancelled"
  | "unknown";

type ErrLike = { name?: unknown; message?: unknown } | null | undefined;

/**
 * @param err the thrown value
 * @param kind "display" for getDisplayMedia: a NotAllowedError there usually
 *   means the user cancelled the picker, not that permission is blocked.
 * @param env feature probe (defaults to the real browser globals)
 */
export function classifyMediaError(
  err: unknown,
  kind: "mic" | "camera" | "display" = "mic",
  env: { secure: boolean; hasMediaDevices: boolean } = probeEnv(),
): MediaFailure {
  if (!env.secure || !env.hasMediaDevices) return "insecure";
  const e = err as ErrLike;
  const name = typeof e?.name === "string" ? e.name : "";
  switch (name) {
    case "NotAllowedError":
    case "PermissionDeniedError":
      return kind === "display" ? "cancelled" : "denied";
    case "SecurityError":
      return "denied";
    case "AbortError":
      return kind === "display" ? "cancelled" : "busy";
    case "NotReadableError":
    case "TrackStartError":
      return "busy";
    case "NotFoundError":
    case "DevicesNotFoundError":
    case "OverconstrainedError":
    case "ConstraintNotSatisfiedError":
      return "none";
  }
  return "unknown";
}

/** OverconstrainedError usually means a saved deviceId is gone: retry with the default. */
export function isMissingSavedDevice(err: unknown): boolean {
  const name = (err as ErrLike)?.name;
  return name === "OverconstrainedError" || name === "ConstraintNotSatisfiedError" || name === "NotFoundError";
}

export function probeEnv(): { secure: boolean; hasMediaDevices: boolean } {
  const g = globalThis as { isSecureContext?: boolean; navigator?: { mediaDevices?: unknown } };
  return {
    secure: g.isSecureContext !== false,
    hasMediaDevices: Boolean(g.navigator?.mediaDevices),
  };
}
