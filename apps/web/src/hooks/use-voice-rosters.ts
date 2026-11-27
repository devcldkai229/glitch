"use client";

import { useEffect, useRef } from "react";

import { bffFetch } from "@/lib/bff/client";
import type { ProfileRef } from "@/lib/community/mappers";
import type { VoiceParticipantWire } from "@/lib/voice/roster";
import { useRealtimeFollow, useRealtimeState } from "@/providers/realtime-provider";
import { useVoiceStore } from "@/stores/voice-store";

type RostersDto = {
  items: { channel_id: string; participants: VoiceParticipantWire[] }[];
  profiles?: Record<string, ProfileRef>;
};

const MAX = 100;

/**
 * Who is in each voice channel of a community sidebar: one snapshot when the
 * set of channels changes or Realtime reconnects, then live `voice.state`
 * deltas on `rt:ch:{id}`. A participant whose profile is unknown (joined
 * after the snapshot) triggers one debounced snapshot of that room, which
 * carries the profile; nothing polls.
 */
export function useVoiceRosters(channelIds: string[]) {
  const ids = channelIds.slice(0, MAX);
  const key = [...ids].sort().join(",");
  const rt = useRealtimeState();
  useRealtimeFollow(ids);

  const applyRoster = useVoiceStore((s) => s.applyRoster);
  const mergeProfiles = useVoiceStore((s) => s.mergeProfiles);
  const open = rt === "open";

  // Warm the SDK while the user looks at voice channels: joining then waits
  // only for the admission and the RTC handshake, not for a download.
  useEffect(() => {
    if (!key) return;
    const id = window.setTimeout(() => void import("livekit-client").catch(() => {}), 1_500);
    return () => window.clearTimeout(id);
  }, [key]);

  useEffect(() => {
    if (!key || !open) return;
    const list = key.split(",");
    const ctrl = new AbortController();
    bffFetch<RostersDto>("/api/bff/voice/rosters", { method: "POST", body: { channel_ids: list }, signal: ctrl.signal })
      .then((res) => {
        mergeProfiles(res.profiles);
        applyRoster(list, res.items);
      })
      .catch(() => {
        /* the sidebar stays as it was; the next reconnect retries */
      });
    return () => ctrl.abort();
  }, [key, open, applyRoster, mergeProfiles]);

  // Late joiners without a profile: refresh only their rooms, at most every 2s.
  const missing = useVoiceStore((s) => {
    if (!key) return "";
    const out: string[] = [];
    for (const id of key.split(",")) {
      const room = s.rosters[id];
      if (room && Object.keys(room).some((u) => !s.profiles[u])) out.push(id);
    }
    return out.join(",");
  });
  const lastFetch = useRef(0);
  useEffect(() => {
    if (!missing || !open) return;
    const wait = Math.max(50, 2_000 - (Date.now() - lastFetch.current));
    const timer = setTimeout(() => {
      lastFetch.current = Date.now();
      const list = missing.split(",");
      bffFetch<RostersDto>("/api/bff/voice/rosters", { method: "POST", body: { channel_ids: list } })
        .then((res) => {
          mergeProfiles(res.profiles);
          // Mark ids that Identity could not resolve so they do not refetch forever.
          const s = useVoiceStore.getState();
          const unknown: Record<string, ProfileRef> = {};
          for (const it of res.items) {
            for (const p of it.participants) {
              if (!s.profiles[p.user_id]) unknown[p.user_id] = { displayName: "…", handle: "" };
            }
          }
          mergeProfiles(unknown);
          applyRoster(list, res.items);
        })
        .catch(() => {});
    }, wait);
    return () => clearTimeout(timer);
  }, [missing, open, applyRoster, mergeProfiles]);
}
