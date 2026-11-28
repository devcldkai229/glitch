/** TanStack Query keys for BFF aggregates (one entry per aggregate). */
export const bffKeys = {
  shell: ["bff", "shell"] as const,
  profile: ["bff", "profile"] as const,
  home: ["bff", "home"] as const,
  discover: ["bff", "discover"] as const,
  topic: (key: string) => ["bff", "topic", key] as const,
  billing: (scope: "USER" | "COMMUNITY", id?: string) => ["bff", "billing", scope, id ?? ""] as const,
  notifications: (filter: "all" | "unread") => ["notification", "list", filter] as const,
  notificationPrefs: (communityId?: string) => ["notification", "prefs", communityId ?? ""] as const,
};
