/** Pure lookups over a workspace bundle (tree from Community, messages from Messaging). */

import type {
  CommunityWorkspaceBundle,
  SampleMessage,
  SampleThreadReply,
  WorkspaceMember,
} from "@/data/community/types";
import { mainTimelineMessages } from "@/lib/community/messaging-normalize";

/** A bundle with nothing in it, filled by hydrateFromApi and Messaging. */
export function emptyWorkspaceBundle(communityId: string): CommunityWorkspaceBundle {
  return { communityId, categories: [], channels: [], members: [], messages: [], threadReplies: [] };
}

export function threadRepliesFor(bundle: CommunityWorkspaceBundle, parentMessageId: string): SampleThreadReply[] {
  return bundle.threadReplies
    .filter((t) => t.parentMessageId === parentMessageId)
    .sort((a, b) => a.createdAt.localeCompare(b.createdAt));
}

export function memberById(bundle: CommunityWorkspaceBundle, id: string): WorkspaceMember | undefined {
  return bundle.members.find((m) => m.id === id);
}

export function messagesForChannel(bundle: CommunityWorkspaceBundle, channelId: string): SampleMessage[] {
  return mainTimelineMessages(bundle.messages, channelId);
}
