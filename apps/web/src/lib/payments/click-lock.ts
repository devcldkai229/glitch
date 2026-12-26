/**
 * A synchronous lock for pay buttons (GL-ADR-058): while one run is in
 * flight, further calls are dropped — including a second click in the same
 * tick, before React re-renders the button as disabled. The lock releases
 * when the run settles (resolved or rejected). Pure, so node --test covers it.
 */
export function createClickLock() {
  let locked = false;
  return {
    /** Runs fn unless a run is in flight; returns whether it ran. */
    run(fn: () => Promise<unknown> | unknown): boolean {
      if (locked) return false;
      locked = true;
      Promise.resolve()
        .then(fn)
        .catch(() => {
          /* the caller's mutation shows the error */
        })
        .finally(() => {
          locked = false;
        });
      return true;
    },
    get locked() {
      return locked;
    },
  };
}
