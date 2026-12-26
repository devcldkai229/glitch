/**
 * Form checks shared by the account screens. They mirror the web
 * (lib/validations/auth.ts) and Identity (userprofile.NormalizeHandle);
 * the server checks again. Pure, so node --test runs it.
 */

/** i18n key of the first problem with a new password, or null when it is fine. */
export function passwordProblem(pw: string): string | null {
  if (pw.length < 12) return "account.errors.passwordLength";
  if (!/[a-z]/.test(pw)) return "account.errors.passwordLower";
  if (!/[A-Z]/.test(pw)) return "account.errors.passwordUpper";
  if (!/[0-9]/.test(pw)) return "account.errors.passwordNumber";
  return null;
}

export function emailOk(email: string): boolean {
  return /^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(email.trim()) && email.trim().length <= 254;
}

/** 3-32 letters, digits or underscores (Identity lowercases it). */
export function handleOk(handle: string): boolean {
  return /^[\p{L}\p{N}_]{3,32}$/u.test(handle.trim());
}

/** Six-digit email codes; spaces pasted from the email are dropped. */
export function cleanCode(code: string): string {
  return code.replace(/\s+/g, "");
}

/** An invite code from a pasted link (`…/invite/<code>`) or the bare code. */
export function inviteCode(input: string): string | null {
  const s = input.trim();
  const m = /\/(?:invite|i)\/([A-Za-z0-9_-]{4,64})\/?$/.exec(s);
  const code = m ? m[1]! : s;
  return /^[A-Za-z0-9_-]{4,64}$/.test(code) ? code : null;
}
