import { z } from "zod";

import {
  displayNameSchema,
  normalizeUsername,
  usernameSchema,
} from "@/lib/validations/onboarding";

export const BIO_MAX = 280;

export const bioSchema = z
  .string()
  .max(BIO_MAX, `Keep it under ${BIO_MAX} characters`);

export const profileEditSchema = z.object({
  displayName: displayNameSchema,
  handle: usernameSchema,
  bio: bioSchema,
  locale: z.enum(["en", "vi"]),
  timezone: z.string().min(1),
  visibility: z.enum(["PUBLIC", "PRIVATE", "UNLISTED"]),
});

export type ProfileEditValues = z.infer<typeof profileEditSchema>;

export function normalizeHandle(raw: string): string {
  return normalizeUsername(raw);
}

export function validateHandleFormat(raw: string): string | null {
  const normalized = normalizeHandle(raw);
  const result = usernameSchema.safeParse(normalized);
  if (!result.success) {
    return result.error.issues[0]?.message ?? "Invalid username";
  }
  return null;
}

export function validateBio(raw: string): string | null {
  const result = bioSchema.safeParse(raw);
  if (!result.success) {
    return result.error.issues[0]?.message ?? "Invalid bio";
  }
  return null;
}

const MONTHS_LONG = [
  "January",
  "February",
  "March",
  "April",
  "May",
  "June",
  "July",
  "August",
  "September",
  "October",
  "November",
  "December",
] as const;

const MONTHS_SHORT = [
  "Jan",
  "Feb",
  "Mar",
  "Apr",
  "May",
  "Jun",
  "Jul",
  "Aug",
  "Sep",
  "Oct",
  "Nov",
  "Dec",
] as const;

/** Deterministic UTC formatting — avoids SSR/client locale hydration drift. */
export function formatMemberSince(iso: string): string {
  const d = new Date(iso);
  return `${MONTHS_LONG[d.getUTCMonth()]} ${d.getUTCFullYear()}`;
}

export function formatShortDate(iso: string): string {
  const d = new Date(iso);
  return `${MONTHS_SHORT[d.getUTCMonth()]} ${d.getUTCDate()}, ${d.getUTCFullYear()}`;
}

export function visibilityLabel(v: string): string {
  switch (v) {
    case "PUBLIC":
      return "Public";
    case "PRIVATE":
      return "Private";
    case "UNLISTED":
      return "Unlisted";
    default:
      return v;
  }
}
