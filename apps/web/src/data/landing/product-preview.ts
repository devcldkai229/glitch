export type DemoChannel = {
  id: string;
  name: string;
  category: string;
  topic: string;
};

export type DemoMessage = {
  id: string;
  author: string;
  initials: string;
  time: string;
  body: string;
  threadReplies?: number;
  online?: boolean;
};

export const communityName = "The Workshop";

export const demoChannels: DemoChannel[] = [
  {
    id: "general",
    name: "general",
    category: "Lounge",
    topic: "Day-to-day updates from builders in the Workshop",
  },
  {
    id: "build-in-public",
    name: "build-in-public",
    category: "Build",
    topic: "Share prototypes, progress, and honest blockers",
  },
  {
    id: "ai-lab",
    name: "ai-lab",
    category: "Build",
    topic: "Experiments with models, prompts, and tooling",
  },
  {
    id: "game-room",
    name: "game-room",
    category: "Play",
    topic: "Sessions, reviews, and co-op nights",
  },
];

export const demoMessagesByChannel: Record<string, DemoMessage[]> = {
  general: [
    {
      id: "g1",
      author: "Maya Chen",
      initials: "MC",
      time: "09:14",
      body: "Morning — shipping the channel permissions polish today. Ping if you want eyes on the private-channel flow.",
      online: true,
    },
    {
      id: "g2",
      author: "Jordan Lee",
      initials: "JL",
      time: "09:22",
      body: "Can we keep #build-in-public as the default for prototype shares? The thread history there is gold.",
      online: true,
    },
    {
      id: "g3",
      author: "Sam Okonkwo",
      initials: "SO",
      time: "09:31",
      body: "Agreed. I’ll drop a short walkthrough after lunch so newcomers know where to post.",
      online: false,
    },
  ],
  "build-in-public": [
    {
      id: "b1",
      author: "Riley Park",
      initials: "RP",
      time: "10:02",
      body: "Prototype of the interest picker — three tiles, local selection only for now. Feedback welcome before we wire discovery.",
      threadReplies: 3,
      online: true,
    },
    {
      id: "b2",
      author: "Alex Rivera",
      initials: "AR",
      time: "10:11",
      body: "Love the restraint. Can we make the selected state feel more editorial and less like a badge?",
      online: true,
    },
    {
      id: "b3",
      author: "Riley Park",
      initials: "RP",
      time: "10:18",
      body: "Yes — I’ll try a soft border + accent underline instead of a filled chip.",
      online: true,
    },
  ],
  "ai-lab": [
    {
      id: "a1",
      author: "Nova Kim",
      initials: "NK",
      time: "11:40",
      body: "Sketching a context-aware search that keeps the surrounding thread visible. Still early — not shipping yet.",
      online: true,
    },
    {
      id: "a2",
      author: "Chris Adeyemi",
      initials: "CA",
      time: "11:52",
      body: "That framing matters. Let’s keep the copy honest: assistive, not autonomous.",
      online: false,
    },
  ],
  "game-room": [
    {
      id: "gr1",
      author: "Tess Nguyen",
      initials: "TN",
      time: "20:05",
      body: "Co-op night Friday — bringing a build that finally doesn’t crash on join. Who’s in?",
      online: true,
    },
    {
      id: "gr2",
      author: "Omar Haddad",
      initials: "OH",
      time: "20:12",
      body: "I’m in. Drop the build notes in a thread so we can compare performance after.",
      threadReplies: 2,
      online: true,
    },
  ],
};

export const demoThread = {
  parentId: "b1",
  title: "Thread · Interest picker prototype",
  replies: [
    {
      id: "t1",
      author: "Alex Rivera",
      initials: "AR",
      time: "10:11",
      body: "Selected state should feel like a page mark, not a notification.",
    },
    {
      id: "t2",
      author: "Maya Chen",
      initials: "MC",
      time: "10:14",
      body: "Also keep keyboard focus obvious — we’ll reuse this pattern in onboarding.",
    },
    {
      id: "t3",
      author: "Riley Park",
      initials: "RP",
      time: "10:18",
      body: "On it. Shipping a revision this afternoon.",
    },
  ],
};
