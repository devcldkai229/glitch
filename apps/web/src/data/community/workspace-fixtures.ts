/**
 * CE02 workspace trees / members / sample messages.
 * Tied to CE01 COMMUNITY_WORLDS ids — refresh resets via workspace store.
 */

import type {
  CategoryNode,
  ChannelNode,
  CommunityWorkspaceBundle,
  SampleMessage,
  SampleThreadReply,
  WorkspaceMember,
} from "./types";
import {
  mainTimelineMessages,
  normalizeWorkspaceBundle,
} from "@/lib/community/messaging-normalize";

function cat(
  communityId: string,
  id: string,
  name: string,
  position: number,
  extras?: Partial<CategoryNode>,
): CategoryNode {
  return { id, communityId, name, position, ...extras };
}

function ch(
  partial: Omit<ChannelNode, "slowmodeSeconds" | "nsfw" | "retentionDays" | "version" | "unread" | "state" | "visibility" | "topic"> &
    Partial<
      Pick<
        ChannelNode,
        | "slowmodeSeconds"
        | "nsfw"
        | "retentionDays"
        | "version"
        | "unread"
        | "state"
        | "visibility"
        | "topic"
      >
    >,
): ChannelNode {
  return {
    topic: "",
    slowmodeSeconds: 0,
    nsfw: false,
    retentionDays: null,
    state: "ACTIVE",
    visibility: "INHERIT",
    unread: false,
    version: 1,
    ...partial,
  };
}

const SHARED_MEMBERS: Omit<WorkspaceMember, "communityId">[] = [
  { id: "wm-nova", displayName: "Nova Chen", handle: "novachen", roleLabel: "You", lettermark: "N" },
  { id: "wm-maya", displayName: "Maya Ortiz", handle: "maya", roleLabel: "Member", lettermark: "M" },
  { id: "wm-iris", displayName: "Iris Park", handle: "iris", roleLabel: "Moderator", lettermark: "I" },
  { id: "wm-noah", displayName: "Noah Kim", handle: "noah", roleLabel: "Member", lettermark: "K" },
  { id: "wm-sam", displayName: "Sam Rivera", handle: "sam", roleLabel: "Member", lettermark: "S" },
];

function membersFor(communityId: string): WorkspaceMember[] {
  return SHARED_MEMBERS.map((m) => ({ ...m, communityId }));
}

const signalLab: CommunityWorkspaceBundle = {
  communityId: "cw-signal-lab",
  categories: [
    cat("cw-signal-lab", "cat-sl-welcome", "Welcome", 1024),
    cat("cw-signal-lab", "cat-sl-dev", "Development", 2048),
    cat("cw-signal-lab", "cat-sl-discuss", "Discussions", 3072),
  ],
  channels: [
    ch({
      id: "ch-sl-general",
      communityId: "cw-signal-lab",
      categoryId: "cat-sl-welcome",
      name: "general",
      slug: "general",
      channelType: "TEXT",
      topic: "Day-to-day builder chat",
      position: 1024,
      unread: true,
    }),
    ch({
      id: "ch-sl-announce",
      communityId: "cw-signal-lab",
      categoryId: "cat-sl-welcome",
      name: "announcements",
      slug: "announcements",
      channelType: "ANNOUNCEMENT",
      topic: "Releases and scheduled talks",
      position: 2048,
    }),
    ch({
      id: "ch-sl-bip",
      communityId: "cw-signal-lab",
      categoryId: "cat-sl-dev",
      name: "build-in-public",
      slug: "build-in-public",
      channelType: "TEXT",
      topic: "Ship notes and screenshots",
      position: 1024,
      unread: true,
    }),
    ch({
      id: "ch-sl-review",
      communityId: "cw-signal-lab",
      categoryId: "cat-sl-dev",
      name: "code-review",
      slug: "code-review",
      channelType: "TEXT",
      topic: "Ask for a thoughtful pass",
      position: 2048,
    }),
    ch({
      id: "ch-sl-ops",
      communityId: "cw-signal-lab",
      categoryId: "cat-sl-dev",
      name: "ops-notes",
      slug: "ops-notes",
      channelType: "TEXT",
      topic: "Observability & incidents",
      position: 3072,
      visibility: "PRIVATE",
    }),
    ch({
      id: "ch-sl-ideas",
      communityId: "cw-signal-lab",
      categoryId: "cat-sl-discuss",
      name: "ideas",
      slug: "ideas",
      channelType: "TEXT",
      topic: "Quiet channel — sparse history for empty-adjacent UX",
      position: 1024,
      slowmodeSeconds: 15,
    }),
    ch({
      id: "ch-sl-archive-log",
      communityId: "cw-signal-lab",
      categoryId: "cat-sl-discuss",
      name: "legacy-standup",
      slug: "legacy-standup",
      channelType: "TEXT",
      position: 2048,
      state: "ARCHIVED",
      topic: "Archived — read only",
    }),
    ch({
      id: "ch-sl-live",
      communityId: "cw-signal-lab",
      categoryId: "cat-sl-discuss",
      name: "office-hours",
      slug: "office-hours",
      channelType: "LIVE",
      topic: "Scheduled live sessions (preview shell)",
      position: 3072,
    }),
  ],
  members: membersFor("cw-signal-lab"),
  messages: [
    // --- announcements ---
    {
      id: "msg-sl-a1",
      channelId: "ch-sl-announce",
      authorId: "wm-iris",
      body: "Introducing Signal Lab Sessions",
      createdAt: "2026-10-20T09:00:00.000Z",
      reactions: [
        { emoji: "🔥", count: 42 },
        { emoji: "📌", count: 18 },
        { emoji: "👍", count: 67 },
      ],
      attachments: [
        {
          id: "att-sl-a1-hero",
          kind: "image",
          src: "/topics/tech.cloud-devops.webp",
          alt: "Editorial photo of a focused engineering workstation",
        },
        {
          id: "att-sl-a1-link",
          kind: "link_preview",
          url: "https://example.glitch.local/sessions",
          title: "Signal Lab Sessions — syllabus",
          description:
            "Four workshops on APIs, indexes, observability, and frontend architecture.",
          domain: "docs.signal-lab.local",
          imageSrc: "/topics/tech.programming.webp",
        },
      ],
      blocks: [
        { type: "heading", text: "Introducing Signal Lab Sessions" },
        {
          type: "paragraph",
          text: "Our next series of community sessions is focused on building reliable systems together — from database performance to modern frontend architecture.",
        },
        { type: "heading", text: "What we're exploring" },
        {
          type: "list",
          items: [
            "Designing better API contracts",
            "Understanding database indexes",
            "Building observable services",
            "Sharing real-world engineering lessons",
          ],
        },
      ],
      pinned: true,
      threadReplyCount: 4,
    },
    {
      id: "msg-sl-a2",
      channelId: "ch-sl-announce",
      authorId: "wm-iris",
      body: "The next build challenge is here.",
      createdAt: "2026-10-24T15:30:00.000Z",
      reactions: [
        { emoji: "🚀", count: 31 },
        { emoji: "💡", count: 12 },
      ],
      attachments: [
        {
          id: "att-sl-a2",
          kind: "image",
          src: "/topics/building.products.webp",
          alt: "Prototype boards and product sketches on a desk",
        },
      ],
      blocks: [
        { type: "heading", text: "The next build challenge is here." },
        {
          type: "paragraph",
          text: "Show what you're working on, share an unfinished idea, or help someone improve their project. Drop WIP in #build-in-public — critique is optional, curiosity is required.",
        },
      ],
      threadReplyCount: 2,
    },
    {
      id: "msg-sl-a3",
      channelId: "ch-sl-announce",
      authorId: "wm-iris",
      body: "Reminder: office-hours this Thursday moves to 17:00 UTC. Bring one question about your current slice.",
      createdAt: "2026-10-26T08:00:00.000Z",
      reactions: [{ emoji: "📅", count: 9 }],
      attachments: [],
      pinned: true,
    },
    // --- general ---
    {
      id: "msg-sl-g0",
      channelId: "ch-sl-general",
      authorId: "wm-sam",
      body: "Morning — shipping the channel rail polish today. If anything feels cramped on laptop widths, ping me.",
      createdAt: "2026-10-25T09:12:00.000Z",
      reactions: [{ emoji: "👋", count: 5 }],
      attachments: [],
    },
    {
      id: "msg-sl-g1",
      channelId: "ch-sl-general",
      authorId: "wm-maya",
      body: "Just landed a milestone: community list keyset paging is under 40ms p95 locally. Next up — discover filters.",
      createdAt: "2026-10-26T13:05:00.000Z",
      reactions: [
        { emoji: "🎉", count: 11 },
        { emoji: "👀", count: 4 },
      ],
      attachments: [],
    },
    {
      id: "msg-sl-g2",
      channelId: "ch-sl-general",
      authorId: "wm-noah",
      body: "@maya nice — are you still seeing that partial index miss on PRIVATE visibility?",
      createdAt: "2026-10-26T13:18:00.000Z",
      reactions: [],
      attachments: [],
      mentions: ["maya"],
    },
    {
      id: "msg-sl-g3",
      channelId: "ch-sl-general",
      authorId: "wm-maya",
      body: "Yep — PRIVATE rows were still in the old index. This fixed it:",
      createdAt: "2026-10-26T13:22:00.000Z",
      reactions: [{ emoji: "✅", count: 8 }],
      attachments: [
        {
          id: "att-sl-g3-code",
          kind: "code",
          language: "sql",
          code: "CREATE INDEX CONCURRENTLY idx_communities_discover\n  ON communities (visibility, created_at DESC)\n  WHERE visibility = 'PUBLIC' AND deleted_at IS NULL;",
        },
      ],
    },
    {
      id: "msg-sl-g4",
      channelId: "ch-sl-general",
      authorId: "wm-iris",
      body: "Worth documenting in the API plan — keyset + partial index pairing.",
      createdAt: "2026-10-26T13:28:00.000Z",
      reactions: [{ emoji: "📝", count: 3 }],
      attachments: [],
    },
    {
      id: "msg-sl-g5",
      channelId: "ch-sl-general",
      authorId: "wm-sam",
      body: "Dropped a denser settings hub mock — hierarchy feedback welcome.",
      createdAt: "2026-10-26T16:40:00.000Z",
      reactions: [
        { emoji: "🎨", count: 14 },
        { emoji: "❤️", count: 6 },
      ],
      attachments: [
        {
          id: "att-sl-g5a",
          kind: "image",
          src: "/topics/design.uiux.webp",
          alt: "Settings hub UI mock — dense list",
        },
        {
          id: "att-sl-g5b",
          kind: "image",
          src: "/topics/design.graphic.webp",
          alt: "Alternate settings layout with stronger type",
        },
      ],
      threadReplyCount: 5,
      isUnreadBoundary: true,
    },
    {
      id: "msg-sl-g6",
      channelId: "ch-sl-general",
      authorId: "wm-noah",
      body: "Love the type scale. Can we keep message body at 15–16px? Tiny captions kill long reading sessions.",
      createdAt: "2026-10-26T16:55:00.000Z",
      reactions: [{ emoji: "👍", count: 7 }],
      attachments: [],
    },
    {
      id: "msg-sl-g7",
      channelId: "ch-sl-general",
      authorId: "wm-maya",
      body: "Reference write-up on keyset pagination patterns if anyone wants the deep dive:",
      createdAt: "2026-10-26T17:10:00.000Z",
      reactions: [{ emoji: "🔗", count: 4 }],
      attachments: [
        {
          id: "att-sl-g7-link",
          kind: "link_preview",
          url: "https://example.glitch.local/keyset",
          title: "Keyset pagination without OFFSET pain",
          description:
            "Stable cursors, partial indexes, and why OFFSET falls over at scale.",
          domain: "engineering.notes.local",
          imageSrc: "/topics/tech.opensource.webp",
        },
      ],
    },
    {
      id: "msg-sl-g8",
      channelId: "ch-sl-general",
      authorId: "wm-iris",
      body: "Office hours Thursday — bring one open question from your current slice.",
      createdAt: "2026-10-26T18:02:00.000Z",
      reactions: [{ emoji: "🗓️", count: 5 }],
      attachments: [],
    },
    {
      id: "msg-sl-g9",
      channelId: "ch-sl-general",
      authorId: "wm-sam",
      body: "Also uploaded the motion notes PDF for the hover toolbar (local asset).",
      createdAt: "2026-10-26T18:20:00.000Z",
      reactions: [],
      attachments: [
        {
          id: "att-sl-g9-file",
          kind: "file",
          filename: "hover-toolbar-motion-notes.pdf",
          sizeLabel: "240 KB",
        },
      ],
    },
    {
      id: "msg-sl-g10",
      channelId: "ch-sl-general",
      authorId: "wm-iris",
      body: "Scan demo: this image is quarantined in the fixture — members should not see it; mods see a SIMULATED badge.",
      createdAt: "2026-10-26T18:35:00.000Z",
      reactions: [],
      attachments: [
        {
          id: "att-sl-g10-q",
          kind: "image",
          src: "/topics/tech.gadgets.webp",
          alt: "Quarantined fixture image",
          scanState: "QUARANTINED",
        },
        {
          id: "att-sl-g10-ok",
          kind: "file",
          filename: "scan-policy-notes.txt",
          sizeLabel: "12 KB",
          scanState: "CLEAN",
        },
      ],
    },
    {
      id: "msg-sl-g11",
      channelId: "ch-sl-general",
      authorId: "wm-maya",
      body: "Edited once for revision viewer demos.",
      createdAt: "2026-10-26T18:40:00.000Z",
      reactions: [{ emoji: "📝", count: 2 }],
      attachments: [],
      editedAt: "2026-10-26T18:45:00.000Z",
      contentRevision: 2,
      version: 2,
      revisions: [
        {
          revision: 1,
          body: "Draft wording before the edit (kept for mod revisions).",
          editedAt: "2026-10-26T18:45:00.000Z",
        },
      ],
    },
    {
      id: "msg-sl-g12",
      channelId: "ch-sl-general",
      authorId: "wm-noah",
      body: "",
      createdAt: "2026-10-26T18:50:00.000Z",
      reactions: [],
      attachments: [],
      status: "DELETED",
      deletedAt: "2026-10-26T18:52:00.000Z",
      version: 2,
    },
    // --- ideas (quiet) ---
    {
      id: "msg-sl-i1",
      channelId: "ch-sl-ideas",
      authorId: "wm-sam",
      body: "Parking lot: keyboard jump-to-seq when Messaging history API exists.",
      createdAt: "2026-10-22T10:00:00.000Z",
      reactions: [{ emoji: "💡", count: 3 }],
      attachments: [],
    },
    // --- archive ---
    {
      id: "msg-sl-arch1",
      channelId: "ch-sl-archive-log",
      authorId: "wm-iris",
      body: "Final standup archive note — channel is read-only now.",
      createdAt: "2026-09-01T09:00:00.000Z",
      reactions: [],
      attachments: [],
      pinned: true,
    },
    // --- build-in-public ---
    {
      id: "msg-sl-b1",
      channelId: "ch-sl-bip",
      authorId: "wm-sam",
      body: "Day 12 — channel viewport finally has room to breathe. Screenshot of the rail + message column.",
      createdAt: "2026-10-25T18:10:00.000Z",
      reactions: [
        { emoji: "🎨", count: 19 },
        { emoji: "🔥", count: 8 },
      ],
      attachments: [
        {
          id: "att-sl-b1a",
          kind: "image",
          src: "/topics/design.uiux.webp",
          alt: "Build-in-public screenshot of workspace rail",
        },
        {
          id: "att-sl-b1b",
          kind: "image",
          src: "/topics/tech.gadgets.webp",
          alt: "Hardware desk setup used for the session",
        },
      ],
      threadReplyCount: 5,
    },
    {
      id: "msg-sl-b2",
      channelId: "ch-sl-bip",
      authorId: "wm-maya",
      body: "The unread divider placement is chef's kiss. How does it behave after you visit the channel?",
      createdAt: "2026-10-25T18:22:00.000Z",
      reactions: [{ emoji: "💬", count: 3 }],
      attachments: [],
    },
    {
      id: "msg-sl-b3",
      channelId: "ch-sl-bip",
      authorId: "wm-sam",
      body: "Local fixture clears the unread flag on open — Messaging will own the real cursor later.",
      createdAt: "2026-10-25T18:28:00.000Z",
      reactions: [{ emoji: "👍", count: 6 }],
      attachments: [],
    },
    // --- code-review ---
    {
      id: "msg-sl-r1",
      channelId: "ch-sl-review",
      authorId: "wm-noah",
      body: "Mind a pass on this optimistic lock helper? Especially the conflict notice path.",
      createdAt: "2026-10-26T11:00:00.000Z",
      reactions: [{ emoji: "👀", count: 5 }],
      attachments: [
        {
          id: "att-sl-r1",
          kind: "code",
          language: "typescript",
          code: "export function assertFreshVersion(\n  expected: number,\n  actual: number,\n): void {\n  if (expected !== actual) {\n    throw new StaleVersionError(expected, actual);\n  }\n}",
        },
      ],
      threadReplyCount: 3,
    },
    {
      id: "msg-sl-r2",
      channelId: "ch-sl-review",
      authorId: "wm-iris",
      body: "Prefer returning a Result over throwing in the application layer — adapters can map to 409.",
      createdAt: "2026-10-26T11:14:00.000Z",
      reactions: [{ emoji: "✅", count: 4 }],
      attachments: [],
    },
    {
      id: "msg-sl-r3",
      channelId: "ch-sl-review",
      authorId: "wm-maya",
      body: "Agreed. Also name the error `VersionConflict` to match the API plan wording.",
      createdAt: "2026-10-26T11:20:00.000Z",
      reactions: [],
      attachments: [],
    },
    // --- ops private ---
    {
      id: "msg-sl-ops1",
      channelId: "ch-sl-ops",
      authorId: "wm-iris",
      body: "Private ops: incident #441 mitigated. Postmortem draft in the shared folder.",
      createdAt: "2026-10-24T11:00:00.000Z",
      reactions: [{ emoji: "🧯", count: 2 }],
      attachments: [],
    },
  ],
  threadReplies: [
    {
      id: "tr-sl-g5-1",
      parentMessageId: "msg-sl-g5",
      authorId: "wm-maya",
      body: "The section titles feel clearer — maybe tighten the hint line under each row?",
      createdAt: "2026-10-26T16:42:00.000Z",
      reactions: [{ emoji: "👍", count: 2 }],
    },
    {
      id: "tr-sl-g5-2",
      parentMessageId: "msg-sl-g5",
      authorId: "wm-noah",
      body: "Agree on hierarchy. Can we keep Danger Zone visually quieter until expanded?",
      createdAt: "2026-10-26T16:48:00.000Z",
      reactions: [],
    },
    {
      id: "tr-sl-g5-3",
      parentMessageId: "msg-sl-g5",
      authorId: "wm-sam",
      body: "Yep — collapsing Danger Zone by default is on the list.",
      createdAt: "2026-10-26T16:51:00.000Z",
      reactions: [{ emoji: "✅", count: 3 }],
    },
    {
      id: "tr-sl-g5-4",
      parentMessageId: "msg-sl-g5",
      authorId: "wm-iris",
      body: "Ship it for Owner persona first; Members shouldn't see Advanced at all.",
      createdAt: "2026-10-26T16:58:00.000Z",
      reactions: [],
    },
    {
      id: "tr-sl-g5-5",
      parentMessageId: "msg-sl-g5",
      authorId: "wm-maya",
      body: "Perfect — that matches the permission gates we already have.",
      createdAt: "2026-10-26T17:01:00.000Z",
      reactions: [{ emoji: "🙌", count: 2 }],
    },
    {
      id: "tr-sl-a1-1",
      parentMessageId: "msg-sl-a1",
      authorId: "wm-maya",
      body: "Will Sessions be recorded for async folks?",
      createdAt: "2026-10-20T09:20:00.000Z",
      reactions: [],
    },
    {
      id: "tr-sl-a1-2",
      parentMessageId: "msg-sl-a1",
      authorId: "wm-iris",
      body: "Yes — notes + recording link land in #announcements within 24h.",
      createdAt: "2026-10-20T09:35:00.000Z",
      reactions: [{ emoji: "🎉", count: 5 }],
    },
    {
      id: "tr-sl-a1-3",
      parentMessageId: "msg-sl-a1",
      authorId: "wm-noah",
      body: "Index deep-dive session is the one I need most.",
      createdAt: "2026-10-20T10:02:00.000Z",
      reactions: [{ emoji: "📈", count: 3 }],
    },
    {
      id: "tr-sl-a1-4",
      parentMessageId: "msg-sl-a1",
      authorId: "wm-sam",
      body: "I'll prep a frontend architecture prompt for week 4.",
      createdAt: "2026-10-20T10:40:00.000Z",
      reactions: [],
    },
    {
      id: "tr-sl-b1-1",
      parentMessageId: "msg-sl-b1",
      authorId: "wm-iris",
      body: "Spacing on the selected channel rail looks intentional now.",
      createdAt: "2026-10-25T18:15:00.000Z",
      reactions: [{ emoji: "✨", count: 2 }],
    },
    {
      id: "tr-sl-b1-2",
      parentMessageId: "msg-sl-b1",
      authorId: "wm-noah",
      body: "Can you bump unread dots a touch for accessibility?",
      createdAt: "2026-10-25T18:18:00.000Z",
      reactions: [],
    },
    {
      id: "tr-sl-r1-1",
      parentMessageId: "msg-sl-r1",
      authorId: "wm-iris",
      body: "Returning Result keeps HTTP mapping honest in the adapter.",
      createdAt: "2026-10-26T11:08:00.000Z",
      reactions: [],
    },
    {
      id: "tr-sl-r1-2",
      parentMessageId: "msg-sl-r1",
      authorId: "wm-maya",
      body: "Also add a unit for expected < actual (clock skew nonsense).",
      createdAt: "2026-10-26T11:11:00.000Z",
      reactions: [{ emoji: "🧪", count: 2 }],
    },
    {
      id: "tr-sl-r1-3",
      parentMessageId: "msg-sl-r1",
      authorId: "wm-noah",
      body: "On it — thanks both.",
      createdAt: "2026-10-26T11:16:00.000Z",
      reactions: [],
    },
  ] satisfies SampleThreadReply[],
};

const pixelForge: CommunityWorkspaceBundle = {
  communityId: "cw-pixel-forge",
  categories: [
    cat("cw-pixel-forge", "cat-pf-lobby", "Lobby", 1024),
    cat("cw-pixel-forge", "cat-pf-dev", "Dev cave", 2048),
  ],
  channels: [
    ch({
      id: "ch-pf-general",
      communityId: "cw-pixel-forge",
      categoryId: "cat-pf-lobby",
      name: "general",
      slug: "general",
      channelType: "TEXT",
      topic: "Hello, makers",
      position: 1024,
      unread: true,
    }),
    ch({
      id: "ch-pf-announce",
      communityId: "cw-pixel-forge",
      categoryId: "cat-pf-lobby",
      name: "announcements",
      slug: "announcements",
      channelType: "ANNOUNCEMENT",
      topic: "Events & patch notes",
      position: 2048,
    }),
    ch({
      id: "ch-pf-playtest",
      communityId: "cw-pixel-forge",
      categoryId: "cat-pf-dev",
      name: "playtest",
      slug: "playtest",
      channelType: "TEXT",
      topic: "Build drops and feedback",
      position: 1024,
    }),
    ch({
      id: "ch-pf-art",
      communityId: "cw-pixel-forge",
      categoryId: "cat-pf-dev",
      name: "pixel-art",
      slug: "pixel-art",
      channelType: "TEXT",
      position: 2048,
    }),
    ch({
      id: "ch-pf-live",
      communityId: "cw-pixel-forge",
      categoryId: "cat-pf-lobby",
      name: "jam-stage",
      slug: "jam-stage",
      channelType: "LIVE",
      topic: "Weekend jam stage (idle shell)",
      position: 3072,
    }),
  ],
  members: membersFor("cw-pixel-forge"),
  messages: [
    {
      id: "msg-pf-a1",
      channelId: "ch-pf-announce",
      authorId: "wm-noah",
      body: "Playtest weekend is live",
      createdAt: "2026-10-22T16:00:00.000Z",
      reactions: [
        { emoji: "🎮", count: 48 },
        { emoji: "🔥", count: 22 },
      ],
      attachments: [
        {
          id: "att-pf-1",
          kind: "image",
          src: "/topics/gaming.indie.webp",
          alt: "Vibrant indie game artwork for playtest weekend",
        },
        {
          id: "att-pf-1b",
          kind: "image",
          src: "/topics/gaming.pc.webp",
          alt: "PC gaming setup ready for co-op sessions",
        },
      ],
      blocks: [
        { type: "heading", text: "Playtest weekend is live" },
        {
          type: "paragraph",
          text: "Build 0.4.2 drops Friday 19:00. Spoilers stay in #playtest — general chat stays spoiler-light.",
        },
        {
          type: "list",
          items: [
            "Dash feels snappier",
            "New co-op lobby UI",
            "Known: camera drift on split-screen",
          ],
        },
      ],
      pinned: true,
      threadReplyCount: 3,
    },
    {
      id: "msg-pf-g1",
      channelId: "ch-pf-general",
      authorId: "wm-maya",
      body: "Patch notes discussion: dash feels snappier but camera still drifts on co-op.",
      createdAt: "2026-10-26T10:12:00.000Z",
      reactions: [{ emoji: "💬", count: 7 }],
      attachments: [],
      threadReplyCount: 2,
    },
    {
      id: "msg-pf-p1",
      channelId: "ch-pf-playtest",
      authorId: "wm-sam",
      body: "Lobby art pass for the weekend drop — colors intentionally loud.",
      createdAt: "2026-10-25T14:00:00.000Z",
      reactions: [
        { emoji: "🎨", count: 16 },
        { emoji: "😍", count: 9 },
      ],
      attachments: [
        {
          id: "att-pf-p1",
          kind: "image",
          src: "/topics/gaming.gamedev.webp",
          alt: "Playtest lobby concept art",
        },
      ],
    },
  ],
  threadReplies: [
    {
      id: "tr-pf-a1-1",
      parentMessageId: "msg-pf-a1",
      authorId: "wm-maya",
      body: "Can we get a Linux build this time?",
      createdAt: "2026-10-22T16:20:00.000Z",
      reactions: [{ emoji: "🐧", count: 4 }],
    },
    {
      id: "tr-pf-a1-2",
      parentMessageId: "msg-pf-a1",
      authorId: "wm-noah",
      body: "Working on it — experimental, expect rough edges.",
      createdAt: "2026-10-22T16:40:00.000Z",
      reactions: [],
    },
    {
      id: "tr-pf-a1-3",
      parentMessageId: "msg-pf-a1",
      authorId: "wm-sam",
      body: "I'll QA the lobby art on Steam Deck too.",
      createdAt: "2026-10-22T17:05:00.000Z",
      reactions: [{ emoji: "🫡", count: 2 }],
    },
  ],
};

const orbitAi: CommunityWorkspaceBundle = {
  communityId: "cw-orbit-ai",
  categories: [
    cat("cw-orbit-ai", "cat-oa-home", "Home", 1024),
    cat("cw-orbit-ai", "cat-oa-lab", "Lab bench", 2048),
  ],
  channels: [
    ch({
      id: "ch-oa-general",
      communityId: "cw-orbit-ai",
      categoryId: "cat-oa-home",
      name: "general",
      slug: "general",
      channelType: "TEXT",
      position: 1024,
    }),
    ch({
      id: "ch-oa-announce",
      communityId: "cw-orbit-ai",
      categoryId: "cat-oa-home",
      name: "announcements",
      slug: "announcements",
      channelType: "ANNOUNCEMENT",
      position: 2048,
    }),
    ch({
      id: "ch-oa-evals",
      communityId: "cw-orbit-ai",
      categoryId: "cat-oa-lab",
      name: "evals",
      slug: "evals",
      channelType: "TEXT",
      topic: "Benchmark notes",
      position: 1024,
      unread: true,
    }),
    ch({
      id: "ch-oa-safety",
      communityId: "cw-orbit-ai",
      categoryId: "cat-oa-lab",
      name: "safety",
      slug: "safety",
      channelType: "TEXT",
      visibility: "PRIVATE",
      position: 2048,
    }),
  ],
  members: membersFor("cw-orbit-ai"),
  messages: [
    {
      id: "msg-oa-a1",
      channelId: "ch-oa-announce",
      authorId: "wm-iris",
      body: "Monthly evals drop",
      createdAt: "2026-10-21T12:00:00.000Z",
      reactions: [
        { emoji: "🔬", count: 24 },
        { emoji: "📌", count: 8 },
      ],
      attachments: [
        {
          id: "att-oa-a1",
          kind: "image",
          src: "/topics/tech.ai.webp",
          alt: "Abstract research compute visualization",
        },
      ],
      blocks: [
        { type: "heading", text: "Monthly evals drop — Tuesday" },
        {
          type: "paragraph",
          text: "Disclose vendors in every benchmark thread. Publish temperature, context length, and seed whenever you share numbers.",
        },
      ],
      pinned: true,
    },
    {
      id: "msg-oa-e1",
      channelId: "ch-oa-evals",
      authorId: "wm-iris",
      body: "Experiment notes: temperature 0.2 flattened variance on the long-context suite.",
      createdAt: "2026-10-25T08:40:00.000Z",
      reactions: [{ emoji: "📊", count: 11 }],
      attachments: [
        {
          id: "att-oa-1",
          kind: "image",
          src: "/topics/learning.science.webp",
          alt: "Benchmark comparison chart mock",
        },
        {
          id: "att-oa-1b",
          kind: "code",
          language: "json",
          code: '{\n  "suite": "long-context",\n  "temperature": 0.2,\n  "p95_ms": 1820\n}',
        },
      ],
      threadReplyCount: 2,
      isUnreadBoundary: true,
    },
    {
      id: "msg-oa-e2",
      channelId: "ch-oa-evals",
      authorId: "wm-maya",
      body: "Curious if top-p 0.9 changes the flattening — I'll run a twin tonight.",
      createdAt: "2026-10-25T09:05:00.000Z",
      reactions: [{ emoji: "🧪", count: 4 }],
      attachments: [],
    },
  ],
  threadReplies: [
    {
      id: "tr-oa-e1-1",
      parentMessageId: "msg-oa-e1",
      authorId: "wm-noah",
      body: "Did you pin seed across runs?",
      createdAt: "2026-10-25T08:50:00.000Z",
      reactions: [],
    },
    {
      id: "tr-oa-e1-2",
      parentMessageId: "msg-oa-e1",
      authorId: "wm-iris",
      body: "Yes — seed 17 for the whole suite.",
      createdAt: "2026-10-25T08:55:00.000Z",
      reactions: [{ emoji: "👍", count: 2 }],
    },
  ],
};

const typeAtelier: CommunityWorkspaceBundle = {
  communityId: "cw-type-atelier",
  categories: [
    cat("cw-type-atelier", "cat-ta-studio", "Studio", 1024),
    cat("cw-type-atelier", "cat-ta-critique", "Critique", 2048),
  ],
  channels: [
    ch({
      id: "ch-ta-general",
      communityId: "cw-type-atelier",
      categoryId: "cat-ta-studio",
      name: "general",
      slug: "general",
      channelType: "TEXT",
      position: 1024,
    }),
    ch({
      id: "ch-ta-announce",
      communityId: "cw-type-atelier",
      categoryId: "cat-ta-studio",
      name: "announcements",
      slug: "announcements",
      channelType: "ANNOUNCEMENT",
      position: 2048,
    }),
    ch({
      id: "ch-ta-critique",
      communityId: "cw-type-atelier",
      categoryId: "cat-ta-critique",
      name: "critique",
      slug: "critique",
      channelType: "TEXT",
      topic: "Before/after welcome",
      position: 1024,
      unread: true,
    }),
    ch({
      id: "ch-ta-resources",
      communityId: "cw-type-atelier",
      categoryId: "cat-ta-critique",
      name: "resources",
      slug: "resources",
      channelType: "TEXT",
      position: 2048,
    }),
  ],
  members: membersFor("cw-type-atelier"),
  messages: [
    {
      id: "msg-ta-c1",
      channelId: "ch-ta-critique",
      authorId: "wm-sam",
      body: "Before/after on the settings density — looking for hierarchy feedback.",
      createdAt: "2026-10-26T19:05:00.000Z",
      reactions: [{ emoji: "✨", count: 14 }],
      attachments: [
        {
          id: "att-ta-1",
          kind: "image",
          src: "/topics/design.uiux.webp",
          alt: "Before layout",
        },
        {
          id: "att-ta-2",
          kind: "image",
          src: "/topics/design.digital-art.webp",
          alt: "After layout",
        },
      ],
      threadReplyCount: 2,
    },
  ],
  threadReplies: [
    {
      id: "tr-ta-c1-1",
      parentMessageId: "msg-ta-c1",
      authorId: "wm-maya",
      body: "After has clearer section rhythm — keep the before for contrast in the case study.",
      createdAt: "2026-10-26T19:20:00.000Z",
      reactions: [{ emoji: "👏", count: 3 }],
    },
    {
      id: "tr-ta-c1-2",
      parentMessageId: "msg-ta-c1",
      authorId: "wm-iris",
      body: "Watch contrast on muted captions over the after dark surface.",
      createdAt: "2026-10-26T19:28:00.000Z",
      reactions: [],
    },
  ],
};

function thinBundle(
  communityId: string,
  channelIds: { general: string; announce: string },
): CommunityWorkspaceBundle {
  return {
    communityId,
    categories: [cat(communityId, `cat-${communityId}-main`, "Channels", 1024)],
    channels: [
      ch({
        id: channelIds.general,
        communityId,
        categoryId: `cat-${communityId}-main`,
        name: "general",
        slug: "general",
        channelType: "TEXT",
        position: 1024,
      }),
      ch({
        id: channelIds.announce,
        communityId,
        categoryId: `cat-${communityId}-main`,
        name: "announcements",
        slug: "announcements",
        channelType: "ANNOUNCEMENT",
        position: 2048,
      }),
    ],
    members: membersFor(communityId),
    messages: [
      {
        id: `msg-${communityId}-g1`,
        channelId: channelIds.general,
        authorId: "wm-maya",
        body: "Welcome to the room — sample conversation for this community preview.",
        createdAt: "2026-10-20T12:00:00.000Z",
        reactions: [{ emoji: "👋", count: 3 }],
        attachments: [],
      },
    ],
    threadReplies: [],
  };
}

export const WORKSPACE_BUNDLES: CommunityWorkspaceBundle[] = [
  signalLab,
  pixelForge,
  orbitAi,
  typeAtelier,
  thinBundle("cw-night-radio", {
    general: "ch-nr-general",
    announce: "ch-nr-announce",
  }),
  thinBundle("cw-particle-club", {
    general: "ch-pc-general",
    announce: "ch-pc-announce",
  }),
  thinBundle("cw-makers-loft", {
    general: "ch-ml-general",
    announce: "ch-ml-announce",
  }),
  thinBundle("cw-vault-private", {
    general: "ch-vp-general",
    announce: "ch-vp-announce",
  }),
  {
    communityId: "cw-invite-garden",
    categories: [
      cat("cw-invite-garden", "cat-cw-invite-garden-main", "Channels", 1024),
    ],
    channels: [
      ch({
        id: "ch-ig-lobby",
        communityId: "cw-invite-garden",
        categoryId: "cat-cw-invite-garden-main",
        name: "lobby",
        slug: "lobby",
        channelType: "TEXT",
        position: 1024,
      }),
      ch({
        id: "ch-ig-announce",
        communityId: "cw-invite-garden",
        categoryId: "cat-cw-invite-garden-main",
        name: "announcements",
        slug: "announcements",
        channelType: "ANNOUNCEMENT",
        position: 2048,
      }),
    ],
    members: membersFor("cw-invite-garden"),
    messages: [],
    threadReplies: [],
  },
  thinBundle("cw-full-house", {
    general: "ch-fh-general",
    announce: "ch-fh-announce",
  }),
  thinBundle("cw-banned-outpost", {
    general: "ch-eo-general",
    announce: "ch-eo-announce",
  }),
];

export function initialWorkspaceBundle(
  communityId: string,
): CommunityWorkspaceBundle | undefined {
  const found = WORKSPACE_BUNDLES.find((b) => b.communityId === communityId);
  if (!found) return undefined;
  return normalizeWorkspaceBundle({
    communityId: found.communityId,
    categories: found.categories.map((c) => ({ ...c })),
    channels: found.channels.map((c) => ({ ...c })),
    members: found.members.map((m) => ({ ...m })),
    messages: found.messages.map((m) => ({
      ...m,
      reactions: m.reactions.map((r) => ({ ...r })),
      attachments: m.attachments.map((a) => ({ ...a })),
      blocks: m.blocks?.map((b) =>
        b.type === "list" ? { ...b, items: [...b.items] } : { ...b },
      ),
      mentions: m.mentions ? [...m.mentions] : undefined,
    })),
    threadReplies: (found.threadReplies ?? []).map((t) => ({
      ...t,
      reactions: t.reactions.map((r) => ({ ...r })),
    })),
  });
}

export function emptyWorkspaceBundle(communityId: string): CommunityWorkspaceBundle {
  return normalizeWorkspaceBundle({
    communityId,
    categories: [
      cat(communityId, `${communityId}-cat-welcome`, "Welcome", 1024),
    ],
    channels: [
      ch({
        id: `${communityId}-general`,
        communityId,
        categoryId: `${communityId}-cat-welcome`,
        name: "general",
        slug: "general",
        channelType: "TEXT",
        position: 1024,
        topic: "Start here",
      }),
      ch({
        id: `${communityId}-announce`,
        communityId,
        categoryId: `${communityId}-cat-welcome`,
        name: "announcements",
        slug: "announcements",
        channelType: "ANNOUNCEMENT",
        position: 2048,
      }),
    ],
    members: membersFor(communityId),
    messages: [],
    threadReplies: [],
  });
}

export function threadRepliesFor(
  bundle: CommunityWorkspaceBundle,
  parentMessageId: string,
): SampleThreadReply[] {
  return bundle.threadReplies
    .filter((t) => t.parentMessageId === parentMessageId)
    .sort((a, b) => a.createdAt.localeCompare(b.createdAt));
}

export function memberById(
  bundle: CommunityWorkspaceBundle,
  id: string,
): WorkspaceMember | undefined {
  return bundle.members.find((m) => m.id === id);
}

export function messagesForChannel(
  bundle: CommunityWorkspaceBundle,
  channelId: string,
): SampleMessage[] {
  return mainTimelineMessages(bundle.messages, channelId);
}
