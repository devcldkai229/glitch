/** AI Moderation (AI-1) wire types and calls through the BFF gateway (`/api/gw/moderation`). */

import { bffFetch } from "@/lib/bff/client";

export type ModerationMode = "OFF" | "FLAG" | "AUTO_HIDE";
export type ModerationStage = "RULE" | "CLASSIFIER" | "MODEL";

export type ModerationSettingsWire = {
  community_id: string;
  mode: ModerationMode;
  categories: string[];
  available_categories: string[];
  blocked_words: string[];
  blocked_domains: string[];
  updated_at: string | null;
  version: number;
  /** False: only the word and link rules run (no AI consent). */
  ai_enabled: boolean;
  last_30_days: { flagged: number; hidden: number; upheld: number; overturned: number; waiting: number };
};

export type ModerationFindingWire = { stage: ModerationStage; category: string; score: number; action: "FLAG" | "HIDE" };

const base = (communityId: string) => `/api/gw/moderation/v1/communities/${encodeURIComponent(communityId)}/moderation`;

export function getModerationSettings(communityId: string) {
  return bffFetch<ModerationSettingsWire>(base(communityId));
}

export function putModerationSettings(
  communityId: string,
  body: Pick<ModerationSettingsWire, "mode" | "categories" | "blocked_words" | "blocked_domains">,
  version: number,
) {
  return bffFetch<ModerationSettingsWire>(base(communityId), { method: "PUT", body, headers: { "If-Match": `"${version}"` } });
}

/** What the saved settings would do with this text; nothing is stored. */
export function tryModeration(communityId: string, text: string) {
  return bffFetch<{ finding: ModerationFindingWire | null }>(`${base(communityId)}/try`, { method: "POST", body: { text } });
}
