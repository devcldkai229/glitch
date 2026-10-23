/**
 * Password login client contract.
 *
 * Not wired to the Go identity backend or Cognito yet — see contracts/auth-login.md.
 * Replace the body of `loginWithPassword` with a real HTTP/NextAuth call when integrating.
 * Do not invent mock success, tokens, cookies, or redirects here.
 */

export type LoginCredentials = {
  email: string;
  password: string;
};

export type LoginResult =
  | { ok: true }
  | { ok: false; reason: "not_connected" };

/**
 * Attempt email/password sign-in.
 * Currently returns not_connected without network I/O.
 */
export async function loginWithPassword(
  credentials: LoginCredentials,
): Promise<LoginResult> {
  void credentials;
  return { ok: false, reason: "not_connected" };
}
