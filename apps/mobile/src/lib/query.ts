/**
 * TanStack Query with the cache persisted to MMKV: on launch the last
 * communities, DMs and recent messages show at once, then refresh in the
 * background. Only small, list-like queries are persisted (see `persistable`).
 */
import { QueryClient } from "@tanstack/react-query";
import { createSyncStoragePersister } from "@tanstack/query-sync-storage-persister";
import { backoffMs } from "@glitch/client/realtime/routing";
import { storage } from "./storage";
import { ApiError } from "./api";

export const queryClient = new QueryClient({
  defaultOptions: {
    queries: {
      staleTime: 60_000,
      gcTime: 24 * 60 * 60_000,
      retry: (count, err) => !(err instanceof ApiError && err.status >= 400 && err.status < 500) && count < 2,
      // Random delay: a crowd that failed together must not retry together.
      retryDelay: (attempt) => 250 + backoffMs(attempt),
      refetchOnWindowFocus: false,
    },
  },
});

export const persister = createSyncStoragePersister({
  storage: {
    getItem: (k) => storage.getString(k) ?? null,
    setItem: (k, v) => storage.set(k, v),
    removeItem: (k) => {
      storage.remove(k);
    },
  },
  key: "glitch.query.v1",
  throttleTime: 2_000,
});

/** Persist the shell, DM inbox and workspaces; message history only for its first page. */
export function persistable(key: readonly unknown[]): boolean {
  const root = key[0];
  return root === "shell" || root === "dms" || root === "workspace" || root === "history";
}

export const qk = {
  shell: ["shell"] as const,
  workspace: (id: string) => ["workspace", id] as const,
  readStates: (communityId: string) => ["readStates", communityId] as const,
  history: (channelId: string) => ["history", channelId] as const,
  dms: ["dms"] as const,
  notifications: ["notifications"] as const,
};
