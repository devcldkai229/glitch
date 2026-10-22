import { z } from "zod";

export const displayNameSchema = z
  .string()
  .trim()
  .min(1, "Display name is required")
  .max(48, "Keep it under 48 characters");

export const usernameSchema = z
  .string()
  .trim()
  .min(3, "At least 3 characters")
  .max(32, "Keep it under 32 characters")
  .regex(
    /^[a-zA-Z0-9_]+$/,
    "Only letters, numbers, and underscores",
  );

export const identityStepSchema = z.object({
  displayName: displayNameSchema,
  username: usernameSchema,
});

export type IdentityStepValues = z.infer<typeof identityStepSchema>;

export function normalizeUsername(raw: string): string {
  return raw.trim().toLowerCase().replace(/[^a-z0-9_]/g, "");
}
