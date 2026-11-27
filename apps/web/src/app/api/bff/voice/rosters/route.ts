import { privateJson } from "@/lib/bff/session";
import { upstreamJson } from "@/lib/bff/upstream";
import { rosterProfiles, voiceError, voiceGuard } from "@/lib/bff/voice-route";

const UUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;

type RostersDto = { items: Array<{ channel_id: string; participants: Array<{ user_id: string }> }> };

/**
 * POST /api/bff/voice/rosters {channel_ids:[≤100]}
 * Sidebar snapshot of who is in each voice room (Media only returns rooms the
 * caller can see) plus their profiles. After this the sidebar lives on
 * realtime `voice.state` deltas; no polling.
 */
export async function POST(req: Request): Promise<Response> {
  const g = await voiceGuard(req, 8 * 1024);
  if ("response" in g) return g.response;
  const raw = (g.body as { channel_ids?: unknown })?.channel_ids;
  if (!Array.isArray(raw) || raw.length > 100 || !raw.every((v) => typeof v === "string" && UUID.test(v))) {
    return privateJson({ error: "invalid_input", message: "channel_ids must be ≤100 UUIDs" }, 400);
  }
  if (raw.length === 0) return privateJson({ items: [], profiles: {} });
  let out: RostersDto;
  try {
    out = await upstreamJson<RostersDto>("media", "/v1/voice/rosters", {
      method: "POST",
      token: g.token,
      body: { channel_ids: raw },
      timeoutMs: 5_000,
    });
  } catch (err) {
    return voiceError(err);
  }
  const profiles = await rosterProfiles(out.items.map((i) => i.participants));
  return privateJson({ ...out, profiles });
}
