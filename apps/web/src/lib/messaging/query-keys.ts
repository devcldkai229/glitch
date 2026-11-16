/** TanStack Query keys for live Messaging (root "messaging"). */
export const messagingQueryKeys = {
  all: ["messaging"] as const,
  history: (channelId: string) => ["messaging", "history", channelId] as const,
  pins: (channelId: string) => ["messaging", "pins", channelId] as const,
  thread: (threadId: string) => ["messaging", "thread", threadId] as const,
};
