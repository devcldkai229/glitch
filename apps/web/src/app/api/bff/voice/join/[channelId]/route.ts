import { privateJson } from "@/lib/bff/session";
import { upstreamJson } from "@/lib/bff/upstream";
import { rosterProfiles, voiceError, voiceGuard } from "@/lib/bff/voice-route";

const UUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;

type JoinDto = { roster: Array<{ user_id: string }>; [k: string]: unknown };

/**
 * POST /api/bff/voice/join/{channelId} {idempotency_key, display_name?}
 * Media Control join (GL-ADR-032) plus the room's profiles, so the stage
 * renders names on the first paint. The participant token is per-user and
 * short-lived: never cached.
 */
export async function POST(req: Request, ctx: { params: Promise<{ channelId: string }> }): Promise<Response> {
  const g = await voiceGuard(req, 2 * 1024);
  if ("response" in g) return g.response;
  const { channelId } = await ctx.params;
  if (!UUID.test(channelId)) return privateJson({ error: "invalid_input", message: "Invalid channel" }, 400);
  const b = (g.body ?? {}) as { idempotency_key?: unknown; display_name?: unknown };
  if (typeof b.idempotency_key !== "string" || !UUID.test(b.idempotency_key)) {
    return privateJson({ error: "invalid_input", message: "idempotency_key must be a UUID" }, 400);
  }
  const displayName = typeof b.display_name === "string" ? b.display_name.slice(0, 64) : "";
  let out: JoinDto;
  try {
    out = await upstreamJson<JoinDto>("media", `/v1/voice/channels/${channelId}/join`, {
      method: "POST",
      token: g.token,
      body: { idempotency_key: b.idempotency_key, display_name: displayName },
      timeoutMs: 8_000,
    });
  } catch (err) {
    return voiceError(err);
  }
  const profiles = await rosterProfiles([out.roster ?? []]);
  return privateJson({ ...out, profiles });
}
