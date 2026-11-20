import { z } from "zod";

export const displayNameSchema = z
  .string()
  .trim()
  .min(1, "validation.displayRequired")
  .max(48, "validation.displayMax");

export const usernameSchema = z
  .string()
  .trim()
  .min(3, "validation.usernameMin")
  .max(32, "validation.usernameMax")
  .regex(
    /^[a-zA-Z0-9_]+$/,
    "validation.usernameChars",
  );

export const identityStepSchema = z.object({
  displayName: displayNameSchema,
  username: usernameSchema,
});

export type IdentityStepValues = z.infer<typeof identityStepSchema>;

export function normalizeUsername(raw: string): string {
  return raw.trim().toLowerCase().replace(/[^a-z0-9_]/g, "");
}
