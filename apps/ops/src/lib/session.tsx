"use client";

import { useQuery } from "@tanstack/react-query";
import { createContext, useContext, useEffect, type ReactNode } from "react";

import { call, idleFor, markActive, post, toLogin, type ApiError } from "./api";
import { Center, ErrorState, Loading } from "@/components/ui";

export type Me = {
  staff_id: string;
  display_name: string;
  email_masked: string;
  roles: string[];
  permissions: { id: string; tier: number; needs_approval: boolean }[];
  approves: string[];
  audit_scope: string[];
  reason_codes: string[];
  mfa_at: number;
};
export type Session = { env: string; expires_at: number; me: Me };

const Ctx = createContext<Session | null>(null);

export const IDLE_MS = 30 * 60_000;

export function useSession(): Session {
  const s = useContext(Ctx);
  if (!s) throw new Error("useSession outside SessionProvider");
  return s;
}

export function usePerms() {
  const { me } = useSession();
  return {
    me,
    can: (id: string) => me.permissions.some((p) => p.id === id),
    any: (ids: readonly string[]) => me.permissions.some((p) => ids.includes(p.id)),
    perm: (id: string) => me.permissions.find((p) => p.id === id),
  };
}

export async function signOut(reason: string) {
  await post("/api/auth/logout", {}).catch(() => {});
  toLogin(reason);
}

export function SessionProvider({ children }: { children: ReactNode }) {
  const q = useQuery<Session, ApiError>({ queryKey: ["session"], queryFn: async () => (await call<Session>("/api/session")).body, staleTime: 60_000 });

  useEffect(() => {
    const events = ["pointerdown", "keydown", "wheel", "touchstart"] as const;
    for (const e of events) window.addEventListener(e, markActive, { passive: true });
    const t = setInterval(() => {
      if (idleFor() > IDLE_MS) void signOut("idle");
    }, 15_000);
    return () => {
      clearInterval(t);
      for (const e of events) window.removeEventListener(e, markActive);
    };
  }, []);

  if (q.data) return <Ctx.Provider value={q.data}>{children}</Ctx.Provider>;
  return <Center>{q.error && q.error.status !== 401 ? <ErrorState error={q.error} retry={() => void q.refetch()} /> : <Loading />}</Center>;
}
