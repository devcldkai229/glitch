/**
 * Going live from the phone (GL-ADR-040), same Broadcast Control routes as
 * the web studio (hooks/live/use-live.ts): create a DRAFT, take the stage
 * seat (a LiveKit publish token), publish camera + mic, start (If-Match the
 * broadcast version), end. Broadcast Control decides who may go live where;
 * the phone only offers the audiences the web offers for that origin.
 */
import { useQuery } from "@tanstack/react-query";
import { api } from "./api";
import { liveKeys, type ProfileRef } from "./live";

const GW = "/api/gw/broadcast/v1";
const enc = encodeURIComponent;

export type LiveOrigin = "PERSONAL" | "COMMUNITY" | "CHANNEL";
export type LiveAudience = "PUBLIC" | "FOLLOWERS" | "FRIENDS" | "MEMBERS" | "CHANNEL";

export type HostBroadcast = {
  id: string;
  host_user_id: string;
  origin_type: LiveOrigin;
  title: string;
  orientation: "LANDSCAPE" | "PORTRAIT";
  audience: LiveAudience;
  gifts_enabled: boolean;
  state: string;
  role: "HOST" | "COHOST" | "INVITED" | "";
  viewers: number;
  version: number;
  end_reason: string | null;
};
type HostDetail = { broadcast: HostBroadcast; profiles: Record<string, ProfileRef> };
export type StageSeat = { token: string; url: string; identity: string };

export type CreateBroadcastBody = {
  origin_type: LiveOrigin;
  community_id?: string;
  channel_id?: string;
  title: string;
  audience: LiveAudience;
  discoverable: boolean;
  orientation: "PORTRAIT";
  gifts_enabled: boolean;
};

/** Same rule as the web (lib/live/types.ts audiencesForLive). */
export function audiencesFor(origin: LiveOrigin): LiveAudience[] {
  if (origin === "COMMUNITY") return ["MEMBERS", "PUBLIC"];
  if (origin === "CHANNEL") return ["CHANNEL"];
  return ["PUBLIC", "FOLLOWERS", "FRIENDS"];
}

export const TERMINAL = new Set(["ENDED", "FAILED", "CANCELLED"]);
export const onAir = (s: string | undefined) => s === "LIVE" || s === "RECONNECTING";

export const liveHost = {
  create: (body: CreateBroadcastBody) => api<HostBroadcast>("POST", `${GW}/broadcasts`, { body }),
  stage: (id: string, displayName: string) => api<StageSeat>("POST", `${GW}/broadcasts/${enc(id)}/stage`, { body: { display_name: displayName } }),
  start: (b: Pick<HostBroadcast, "id" | "version">) =>
    // Broadcast reads If-Match as a bare number (no quotes), unlike Community.
    api<HostBroadcast>("POST", `${GW}/broadcasts/${enc(b.id)}/start`, { headers: { "If-Match": String(b.version) } }),
  end: (id: string) => api<HostBroadcast>("POST", `${GW}/broadcasts/${enc(id)}/end`, { body: {} }),
};

/** The broadcast as its host sees it; polled fast while it changes state. */
export function useHostBroadcast(id: string | undefined) {
  return useQuery({
    queryKey: liveKeys.one(id ?? "none"),
    enabled: Boolean(id),
    queryFn: () => api<HostDetail>("GET", `/api/bff/live/broadcasts/${enc(id!)}`),
    refetchInterval: (q) => {
      const s = q.state.data?.broadcast.state;
      if (s && TERMINAL.has(s)) return false;
      return s === "STARTING" || s === "ENDING" || s === "RECONNECTING" ? 2_000 : 10_000;
    },
  });
}
