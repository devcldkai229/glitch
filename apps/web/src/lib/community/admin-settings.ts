/**
 * Community settings draft helpers — CE04 presentation only.
 * Slug helpers mirrored from slug.ts so node:test can load this module
 * without extensionless ESM resolution.
 */

import type {
  CommunityAdminMeta,
  CommunitySettingsDraft,
} from "@/data/community/types";

const SLUG_RE = /^[a-z0-9]+(?:-[a-z0-9]+)*$/;

function normalizeSlug(raw: string): string {
  return raw
    .trim()
    .toLowerCase()
    .replace(/[\s_]+/g, "-")
    .replace(/[^a-z0-9-]/g, "")
    .replace(/-+/g, "-")
    .replace(/^-|-$/g, "")
    .slice(0, 48);
}

function isValidSlug(slug: string): boolean {
  return slug.length >= 2 && slug.length <= 48 && SLUG_RE.test(slug);
}

export function draftFromMeta(meta: CommunityAdminMeta): CommunitySettingsDraft {
  return {
    name: meta.name,
    slug: meta.slug,
    description: meta.description,
    visibility: meta.visibility,
    joinPolicy: meta.joinPolicy,
    rules: [...meta.rules],
    coverImage: meta.coverImage,
    iconImage: meta.iconImage,
    primaryLanguage: meta.primaryLanguage,
    baseVersion: meta.version,
  };
}

export function isSettingsDirty(
  draft: CommunitySettingsDraft,
  meta: CommunityAdminMeta,
): boolean {
  return (
    draft.name !== meta.name ||
    draft.slug !== meta.slug ||
    draft.description !== meta.description ||
    draft.visibility !== meta.visibility ||
    draft.joinPolicy !== meta.joinPolicy ||
    draft.coverImage !== meta.coverImage ||
    (draft.iconImage ?? "") !== (meta.iconImage ?? "") ||
    draft.primaryLanguage !== meta.primaryLanguage ||
    draft.rules.length !== meta.rules.length ||
    draft.rules.some((r, i) => r !== meta.rules[i])
  );
}

export function isStaleVersion(
  draft: CommunitySettingsDraft,
  meta: CommunityAdminMeta,
): boolean {
  return draft.baseVersion !== meta.version;
}

export type SettingsValidation = {
  ok: boolean;
  nameError?: string;
  slugError?: string;
};

export function validateSettingsDraft(
  draft: CommunitySettingsDraft,
): SettingsValidation {
  const name = draft.name.trim();
  if (name.length < 2) {
    return { ok: false, nameError: "Name must be at least 2 characters." };
  }
  if (name.length > 80) {
    return { ok: false, nameError: "Name must be at most 80 characters." };
  }
  const slug = normalizeSlug(draft.slug);
  if (!isValidSlug(slug)) {
    return {
      ok: false,
      slugError: "Slug must be 2–48 chars, lowercase letters, numbers, hyphens.",
    };
  }
  return { ok: true };
}

export function applyDraftToMeta(
  meta: CommunityAdminMeta,
  draft: CommunitySettingsDraft,
): CommunityAdminMeta {
  return {
    ...meta,
    name: draft.name.trim(),
    slug: normalizeSlug(draft.slug),
    description: draft.description.trim(),
    visibility: draft.visibility,
    joinPolicy: draft.joinPolicy,
    rules: draft.rules.map((r) => r.trim()).filter(Boolean),
    coverImage: draft.coverImage,
    iconImage: draft.iconImage,
    version: meta.version + 1,
  };
}
