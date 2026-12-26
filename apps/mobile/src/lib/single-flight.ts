/**
 * Runs at most one call of `fn` at a time: callers that arrive while a call
 * is running share its promise. Used for the session refresh, so twenty
 * requests that all see a 401 cause one refresh (contracts/mobile-session.md).
 * Leaf module (node --test).
 */
export function singleFlight<T>(fn: () => Promise<T>): () => Promise<T> {
  let running: Promise<T> | null = null;
  return () => {
    if (!running) {
      running = fn().finally(() => {
        running = null;
      });
    }
    return running;
  };
}
