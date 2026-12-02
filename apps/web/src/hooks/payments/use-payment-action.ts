"use client";

import { useCallback, useMemo, useRef } from "react";

import { intentKey, outcomeOf, retireKey, sessionKeyStore } from "@/lib/payments/idempotency";

/**
 * Idempotency key of one money action (GL-ADR-058), kept per scope in
 * sessionStorage: `key(params)` returns the same key while the parameters
 * stay the same (a retry after a lost answer replays the first attempt);
 * `settle(err)` retires it after a final answer (success or a refusal) and
 * keeps it when the outcome is unknown (network error, timeout, 5xx).
 */
export function usePaymentKey(scope: string) {
  return useMemo(
    () => ({
      key: (params: string) => intentKey(sessionKeyStore(), scope, params),
      settle: (err: unknown) => {
        if (outcomeOf(err) === "final") retireKey(sessionKeyStore(), scope);
      },
      retire: () => retireKey(sessionKeyStore(), scope),
    }),
    [scope],
  );
}

/**
 * A synchronous click lock for a pay button: a second click in the same
 * tick (before React re-renders the button as disabled) is dropped. Use with
 * the mutation's isPending for the visible loading state.
 *
 *   const guard = useClickLock();
 *   <Button loading={pay.isPending} onClick={() => guard(() => pay.mutateAsync())}>
 */
export function useClickLock() {
  const locked = useRef(false);
  return useCallback((run: () => Promise<unknown> | unknown) => {
    if (locked.current) return;
    locked.current = true;
    Promise.resolve()
      .then(run)
      .catch(() => {
        /* the mutation's onError shows it */
      })
      .finally(() => {
        locked.current = false;
      });
  }, []);
}
