import type {
  CategoryNode,
  ChannelNode,
  CommunityWorkspaceBundle,
} from "../../data/community/types";

export type VisibleCategory = {
  category: CategoryNode | null;
  channels: ChannelNode[];
};

export type ChannelVisibilityFn = (channel: ChannelNode) => boolean;

export function visibleChannels(
  bundle: CommunityWorkspaceBundle,
  canView: ChannelVisibilityFn,
): ChannelNode[] {
  return bundle.channels
    .filter((c) => canView(c))
    .sort((a, b) => a.position - b.position || a.name.localeCompare(b.name));
}

export function buildVisibleTree(
  bundle: CommunityWorkspaceBundle,
  canView: ChannelVisibilityFn,
): VisibleCategory[] {
  const channels = visibleChannels(bundle, canView);
  const cats = [...bundle.categories]
    .filter((c) => !c.archived)
    .sort((a, b) => a.position - b.position);

  const grouped: VisibleCategory[] = cats.map((category) => ({
    category,
    channels: channels.filter((ch) => ch.categoryId === category.id),
  }));

  const uncategorized = channels.filter((ch) => ch.categoryId === null);
  if (uncategorized.length > 0) {
    grouped.push({ category: null, channels: uncategorized });
  }

  return grouped.filter((g) => g.channels.length > 0);
}

export function findChannel(
  bundle: CommunityWorkspaceBundle,
  channelId: string,
  canView: ChannelVisibilityFn,
): ChannelNode | undefined {
  const ch = bundle.channels.find((c) => c.id === channelId);
  if (!ch || !canView(ch)) return undefined;
  return ch;
}

export function findBySlug(
  bundle: CommunityWorkspaceBundle,
  slug: string,
  canView: ChannelVisibilityFn,
): ChannelNode | undefined {
  const ch = bundle.channels.find((c) => c.slug === slug && c.state !== "DELETED");
  if (!ch || !canView(ch)) return undefined;
  return ch;
}

export function overviewEntryPoints(
  bundle: CommunityWorkspaceBundle,
  canView: ChannelVisibilityFn,
): { general?: ChannelNode; announcements?: ChannelNode } {
  const visible = visibleChannels(bundle, canView).filter(
    (c) => c.state === "ACTIVE",
  );
  return {
    general: visible.find((c) => c.slug === "general"),
    announcements: visible.find((c) => c.slug === "announcements"),
  };
}

export function nextPosition(items: { position: number }[]): number {
  if (items.length === 0) return 1024;
  return Math.max(...items.map((i) => i.position)) + 1024;
}
