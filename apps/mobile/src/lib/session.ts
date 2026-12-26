/**
 * The BFF session (contracts/mobile-session.md): an opaque encrypted JWE the
 * app never decodes. Kept in SecureStore (Android Keystore), never logged.
 * Auth state lives in a small zustand store so screens re-render only on
 * sign-in / sign-out, not on every refresh.
 */
import * as SecureStore from "expo-secure-store";
import { create } from "zustand";

export type SessionUser = { id: string; handle: string; onboarding_completed: boolean };

export type StoredSession = {
  session: string;
  /** Access-token expiry, ms epoch. */
  expiresAt: number;
  user: SessionUser;
};

/** Shape the BFF returns from /api/mobile/session*. */
export type SessionResponse = {
  ok: true;
  session: string;
  expires_at: number;
  user: SessionUser;
};

const KEY = "glitch.session.v1";

type AuthState = {
  status: "loading" | "signed-out" | "signed-in";
  user: SessionUser | null;
};

export const useAuth = create<AuthState>(() => ({ status: "loading", user: null }));

let current: StoredSession | null = null;

export function currentSession(): StoredSession | null {
  return current;
}

export function fromResponse(r: SessionResponse): StoredSession {
  return { session: r.session, expiresAt: r.expires_at, user: r.user };
}

/** Reads the stored session once at start-up. */
export async function loadSession(): Promise<StoredSession | null> {
  try {
    const raw = await SecureStore.getItemAsync(KEY);
    const parsed = raw ? (JSON.parse(raw) as StoredSession) : null;
    current = parsed && typeof parsed.session === "string" && parsed.user ? parsed : null;
  } catch {
    current = null;
  }
  useAuth.setState({ status: current ? "signed-in" : "signed-out", user: current?.user ?? null });
  return current;
}

export async function saveSession(s: StoredSession): Promise<void> {
  const prev = current;
  // The session token's onboarding flag can lag behind Identity (it is set at
  // sign-in); once this phone knows onboarding is done, it stays done.
  if (prev && prev.user.id === s.user.id && prev.user.onboarding_completed && !s.user.onboarding_completed) {
    s = { ...s, user: { ...s.user, onboarding_completed: true } };
  }
  current = s;
  await SecureStore.setItemAsync(KEY, JSON.stringify(s));
  const shown = useAuth.getState().user;
  if (!prev || shown?.id !== s.user.id || shown.onboarding_completed !== s.user.onboarding_completed || shown.handle !== s.user.handle) {
    useAuth.setState({ status: "signed-in", user: s.user });
  }
}

/** Onboarding finished (here or on the web): keep the handle Identity now has. */
export async function markOnboarded(handle?: string): Promise<void> {
  if (!current) return;
  await saveSession({ ...current, user: { ...current.user, onboarding_completed: true, handle: handle ?? current.user.handle } });
}

export async function clearSession(): Promise<void> {
  current = null;
  await SecureStore.deleteItemAsync(KEY).catch(() => undefined);
  useAuth.setState({ status: "signed-out", user: null });
}
