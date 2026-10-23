# GLITCH — Redesign Home as a Living Community Activity Hub

Act as a **Principal Product Designer, Creative Director, Senior Interaction Designer, and Senior Next.js Frontend Engineer**.

Your task is to radically redesign the existing GLITCH authenticated Home page into a beautiful, immersive, content-rich **Community Activity Hub**.

The current implementation is too flat, generic, monochromatic and repetitive.

I have provided a screenshot of a Discord community as an important visual reference.

**Study the reference carefully. Focus on its visual richness, community identity, color hierarchy, announcements, media attachments, reactions, unread indicators and sense of activity.**

Do not copy Discord's exact interface.

Create something distinctively GLITCH.

## 1. Product direction — Community Activity Home, NOT Social Network Feed

This is a critical architecture decision.

GLITCH remains a community-first collaboration platform.

Its Home page should be a curated view of what is happening in the communities the user belongs to or is allowed to discover.

The primary content sources are:

- Community announcements.
- Channel discussions.
- Thread highlights.
- Rich message attachments.
- Message reactions.
- Mentions and recent activity.
- Community discovery.
- Recent conversations.

**Do not introduce a separate social posting system.**

Do not design around:

- Facebook-style independent user posts.
- Instagram-style creator accounts.
- Global follower feeds.
- TikTok-style video feeds.
- Arbitrary public reposting of private messages.
- A new Content Service.

The design should be feasible using existing or planned GLITCH Community, Messaging, Notification and Discovery capabilities.

A new microservice is NOT required for this UI task.

---

## 2. Strict frontend-only scope

Use realistic, deterministic local sample data.

Do NOT:

- Call real APIs.
- Create mock HTTP endpoints.
- Fetch Cognito, Community or Messaging APIs.
- Open WebSocket connections.
- Implement a Feed Service.
- Modify backend services.
- Modify PostgreSQL or database migrations.
- Modify Terraform, S3, SQS or SNS.
- Modify authentication flows.
- Create fake authenticated sessions.

Preserve the existing protected route structure.

Sample data should be used only for the visual demonstration and local UI interactions.

If an activity depends on a feature that is not implemented yet, label it as illustrative or keep it as a frontend-only preview.

---

## 3. Mandatory design workflow

Before writing code:

1. Inspect the existing GLITCH Home implementation.
2. Examine the supplied Discord screenshot closely.
3. Review the existing GLITCH landing page and onboarding visual language.
4. Read the project's installed `make-ui-not-ai` design skill or the closest equivalent frontend-design skill.
5. Inspect the frontend design tokens, Tailwind configuration, typography, reusable components and animation libraries.
6. Identify which elements are valuable enough to retain.
7. Produce a clear creative direction before implementation.

Do not produce another generic AI-generated dashboard.

Avoid repetitive card grids, huge empty areas, tiny text and arbitrary gradients.

---

# 4. Creative concept: GLITCH / Living Communities

### Core idea

**Every community has a story. Home brings those stories to life.**

The Home page should feel like opening a beautifully curated window into the user's communities.

Each community has:

- Its own visual identity.
- Its own tone.
- Its own colors.
- Its own discussions.
- Its own interesting moments.

The overall GLITCH design system unifies these differences.

Create a sense of activity through visual storytelling, meaningful content and purposeful interactions.

The screen should feel vibrant without becoming noisy.

### Desired emotional qualities

- Premium.
- Expressive.
- Social.
- Energetic.
- Welcoming.
- Modern.
- Visually rich.
- Distinctly community-driven.

The Home should be pleasant to use for hours, not just visually striking for five seconds.

---

# 5. Color and art direction

The current GLITCH Home uses too much near-black and gray with very little visual differentiation.

Preserve the dark-first design system, but introduce controlled color through content.

### Base palette

- Deep charcoal / near-black.
- Slightly elevated graphite surfaces.
- Off-white primary text.
- Readable neutral secondary text.
- Restrained GLITCH brand accent.

### Community-specific color accents

Allow sample communities to have their own visual themes.

Examples:

**The Workshop**
- Deep blue / steel.
- Technical, creative, precise.

**Pixel Arcade**
- Vibrant violet / electric magenta.
- Playful, imaginative, gaming-oriented.

**Model Lab**
- Emerald / teal.
- Scientific, experimental, intelligent.

**Design Commons**
- Warm coral / amber.
- Creative, editorial, artistic.

These should be subtle accents, not four unrelated application themes.

Use color for:

- Community branding.
- Featured highlights.
- Unread indicators.
- Channel/category chips.
- Special announcements.
- Selected navigation.
- Reaction states.

Do not paint every card with a glowing gradient.

### Key visual rule

**Let the content provide most of the color.**

The application shell should remain calm so that announcements, images, community artwork and attachments become the focal points.

---

# 6. Redesign the desktop composition

Do not retain the current narrow feed with excessive empty space.

Create a more immersive, wide application layout.

### Global navigation

Keep a compact GLITCH navigation rail on the far left.

Improve:

- Active item indicators.
- Hover/focus states.
- Community icons.
- Unread badges.
- Tooltip behavior.
- Visual spacing.

Do not clone Discord's exact server rail.

### Main content

The main area should have strong visual hierarchy.

Use a flexible central content column around 760–900px where screen space allows.

Avoid excessively narrow content on large desktops.

### Right contextual sidebar

Keep a compact right column around 280–320px when appropriate.

Its content should be useful, not decorative.

Suggested modules:

- Continue Conversations.
- What's New.
- Communities Worth Exploring.

Do not permanently show a giant empty preview panel.

Use a drawer or modal when opening a specific community preview.

### First viewport

The first screen should contain:

- Compact Home header.
- Clear activity navigation.
- One visually strong featured community highlight.
- At least a glimpse of additional recent activity.

Users should immediately see interesting community content.

Do not waste the first viewport on a giant greeting.

---

# 7. Header — What's Happening in Your World

Replace the generic dashboard-style welcome.

Recommended header:

Eyebrow:
**YOUR COMMUNITIES, IN MOTION**

Headline:
**See what's happening.**

Supporting copy:
**The conversations, ideas, and moments worth catching up on.**

Keep this compact and expressive.

Provide a small contextual greeting where appropriate, but do not make a welcome message the main visual event.

### Activity tabs

Use:

- **Highlights**
- **My Communities**
- **Discover**

Remove the previous "Following" tab unless GLITCH actually supports following users.

The three tabs must display different locally defined content.

### Filters

Optionally add a compact filter for:
- All
- Technology
- Gaming
- Artificial Intelligence

Do not duplicate the exact same navigation options in several rows.

---

# 8. Main signature element — Featured Community Spotlight

This is the most important redesign element.

Create a distinctive, large, beautifully composed **Featured Community Highlight**.

Inspired by the visual impact of announcements and rich content in the Discord screenshot.

### Suggested example

Community:
**Pixel Arcade**

Channel:
`#game-announcements`

Eyebrow:
**COMMUNITY SPOTLIGHT**

Headline:
**The next playtest is almost here.**

Content:
**Our indie team is opening its latest build for community feedback. Take a look at what we've been making.**

### Visual design

- Large cinematic cover image.
- Community badge/icon integrated with the cover.
- Tasteful colored accent from the community theme.
- Readable editorial typography.
- Channel reference.
- Announcement marker.
- Small illustrative reaction summary.
- Clear action: **View discussion →**

Use rich imagery that corresponds to the community.

Do not use a flat gradient rectangle with a letter in the middle.

The component should feel closer to a featured editorial story than a dashboard card.

### Variation

The featured highlight could alternatively come from:

- A major community announcement.
- A heavily discussed public/authorized thread.
- A project demonstration.
- A game update.
- A new community showcase.

Do not imply that every channel message becomes a public highlight.

---

# 9. Activity Stream — Make it feel alive

Under the featured highlight, create an engaging stream of different types of community activity.

Do not repeat the same rectangular card component.

Use at least four distinct presentation types.

## A. Announcement Highlight

Example:

**The Workshop · #announcements**

**We're opening the next community build session.**

Show:
- Author/community identity.
- Announcement badge.
- Short text.
- Date.
- Optional attachment.
- Reactions.
- Open channel action.

Visual language:
Subtle tinted surface or accent strip.

Do not use an enormous solid colored block.

## B. Rich Discussion Highlight

Example:

**Model Lab · #ai-research**

**What actually makes an AI benchmark useful?**

Show:
- Discussion title or meaningful first-message excerpt.
- Small participant avatars.
- A concise quoted reply.
- Reply count.
- Recent activity.
- View thread action.

Make this more text-oriented than the featured spotlight.

## C. Image Attachment Activity

Example:

**Design Commons · #showcase**

**A new interface concept from the community.**

Show:
- One large beautiful image or a carefully composed two-image preview.
- Author.
- Channel.
- Brief explanation.
- Reactions.
- Open discussion.

Images must have meaningful content.

Do not create giant empty image areas.

## D. Compact Activity Item

Example:

**The Workshop · #build-in-public**

**Maya shared an updated prototype and received new feedback.**

Show:
- Avatar.
- Activity description.
- Timestamp.
- Small contextual channel label.

This item should be compact and visually lighter.

## E. Community Discovery Interlude

Occasionally insert an attractive community recommendation.

It must feel integrated into the feed.

Do not make a separate full-sized recommendation section after every highlight.

Use:
- Community cover.
- Brief description.
- Topic compatibility.
- Explore action.

### Visual rhythm

A good sequence might be:

1. Featured announcement with a large image.
2. Compact discussion item.
3. Rich project showcase.
4. Community discovery interlude.
5. Text-focused thread highlight.
6. Another announcement.

The feed should feel varied but coherent.

---

# 10. Rich message presentation

Study the Discord screenshot's information richness.

A GLITCH highlight should be capable of visually representing:

- Author avatar.
- Display name.
- Community.
- Source channel.
- Timestamp.
- Message text.
- Rich inline link styling.
- Large image attachments.
- Multiple image attachments.
- Reactions.
- Reply count.
- Mention or announcement context.
- Unread state.

Use sample data to demonstrate these compositions.

However, do not turn Home into a full chat interface.

Home is a curated overview.

Clicking "Open discussion" should eventually lead to the original authorized channel/thread.

For the current UI-only implementation, use a local detail preview.

Never invent an API or bypass access controls.

---

# 11. Community branding

Every sample community should have a recognizable identity.

Use:

- Appropriate community cover imagery.
- Custom color accent.
- Readable display name.
- Distinct avatar/icon.
- Topic classification.
- Clear channel context.

Avoid using only single-letter avatars.

A single-letter icon may be a fallback, but should not define the entire experience.

### Important asset rule

The previous GLITCH implementations suffered from broken image URLs.

Do not repeat that problem.

Prefer verified local image assets in the Next.js public directory.

Do not hotlink unstable third-party image URLs.

Use licensed images or original visual artwork.

Keep a centralized image manifest.

Verify every referenced asset exists.

Preserve stable image dimensions and aspect ratios.

If an asset is unavailable, use a deliberate, visually polished fallback without claiming it is the intended photo.

---

# 12. Right Sidebar Redesign

Make the sidebar compact, colorful where meaningful, and useful.

## Continue Conversations

Display 2–3 recent conversations.

Each row includes:
- Community icon.
- Channel.
- Recent context.
- Timestamp.
- Optional unread badge.

## What's New

Show a small count of relevant unread community activity.

Use a clear visual indicator similar in purpose to Discord's unread highlights, but create a distinct GLITCH treatment.

Do not invent real-time synchronization.

Use fixture state.

## Communities Worth Exploring

Show 2–3 communities with beautiful miniature banners.

Compact text.

Strong visual hierarchy.

No giant blank card.

The sidebar must not repeat all content from the main feed.

---

# 13. Signature motion and interactions

The redesigned Home should have distinctive but practical micro-interactions.

### A. Community Spotlight transition

When switching the selected spotlight in a local carousel:

- Smooth image transition.
- Subtle masked reveal.
- Community accent color transition.
- Gentle text fade/slide.

Do not autoplay rapidly.

Provide explicit navigation controls if multiple highlights exist.

### B. Community color response

When hovering a community highlight:

- A subtle edge accent or ambient tint appears.
- The image gains a little depth.
- Action affordance becomes clearer.

Do not make the entire page flash different colors.

### C. Rich media reveal

Images may respond with a small scale or depth effect on hover.

Clicking an image opens an accessible lightbox.

Use restrained spring motion.

### D. Unread indicator

An unread highlight may use a tasteful animated entrance.

Do not pulse continuously.

### E. Reaction interaction

Clicking an illustrative reaction updates local UI state.

Use a short, tactile feedback animation.

No fake server persistence.

### F. Activity preview

Clicking an announcement or discussion opens a contextual drawer with:

- Expanded text.
- Attachments.
- Reaction summary.
- Source channel information.

Do not attempt to implement the full Messaging Service in frontend state.

### Motion principles

- Fast.
- Smooth.
- Responsive.
- Deliberate.
- Minimal when repeated frequently.

Avoid heavy WebGL, constant particles, huge glowing backgrounds or excessive scroll effects.

Respect reduced-motion settings.

---

# 14. Content and copywriting

Content must sound like authentic community conversations.

Avoid marketing-sounding fake posts.

Use short, believable fictional examples.

Suggested community themes:

**The Workshop**
Programming, open source and building projects.

**Pixel Arcade**
Gaming, indie games and playtesting.

**Model Lab**
Artificial intelligence and experimentation.

**Design Commons**
Design, photography and creative work.

**Open Source Circle**
Developer collaboration.

Example activity content:

- A group testing a new interface prototype.
- A community playtest announcement.
- A thoughtful discussion about AI benchmarks.
- A design showcase with before/after imagery.
- A development milestone.
- A new collaboration invitation.

Avoid repeating "We built a prototype" in every second item.

Do not invent real activity metrics.

Any sample counts must be clearly illustrative in the fixture-driven preview.

No lorem ipsum.

---

# 15. Data model — Reuse existing domains

Define a typed local activity model.

Suggested conceptual types:

```ts
type CommunityActivity =
  | AnnouncementActivity
  | DiscussionHighlightActivity
  | AttachmentActivity
  | RecentConversationActivity
  | CommunityDiscoveryActivity;
```

Each activity should include, where appropriate:

- Stable ID.
- Activity type.
- Community ID.
- Source channel ID.
- Optional thread/message references.
- Visibility/access metadata.
- Author identity.
- Timestamp.
- Content summary.
- Verified local media references.
- Reaction summary.
- Unread metadata.

Keep sample data separate from UI components.

Do not build a separate Social Post entity.

Do not model social follows, reposts or generic creator timelines.

Use fixture data to demonstrate how Community and Messaging could eventually supply the activity summaries.

## Security considerations for future integration

Never include:

- Private DMs in global discovery.
- Private channel messages without membership/ACL checks.
- Content from banned or blocked sources without proper filtering.
- Deleted content in stale activity previews.

Future APIs must enforce these rules server-side.

Frontend fixture filtering is not a substitute for authorization.

---

# 16. Component structure

Use the existing GLITCH frontend architecture.

Suggested components:

- `CommunityActivityHome`
- `ActivityHeader`
- `ActivityTabs`
- `FeaturedCommunitySpotlight`
- `AnnouncementHighlight`
- `DiscussionHighlight`
- `AttachmentHighlight`
- `CompactActivityItem`
- `CommunityDiscoveryInterlude`
- `ContinueConversations`
- `CommunityBrandBadge`
- `ActivityDetailDrawer`
- `CommunityMediaLightbox`

Only create components where the responsibility is meaningful.

Do not create excessive abstractions.

Preserve the existing shared App Shell.

Do not change Register, Verify Email, Login or Onboarding.

---

# 17. Responsive design

### Desktop

Use the available width well.

- Compact navigation rail.
- Wide main activity canvas.
- Useful contextual sidebar.

### Laptop

Allow the main feed to retain enough room for readable text and media.

Do not shrink it to an uncomfortable width to preserve the right sidebar.

### Tablet

Collapse the contextual sidebar when needed.

Retain the featured spotlight's visual impact.

### Mobile

- Full-width activity feed.
- Compact tab navigation.
- Featured image with appropriate aspect ratio.
- Comfortable touch targets.
- Efficient media loading.
- Accessible drawer/lightbox interactions.
- No horizontal overflow.
- No giant empty spaces.

The mobile version should feel like a real community application, not a compressed desktop dashboard.

---

# 18. Performance and visual stability

Use Next.js image optimization where appropriate.

Requirements:

- Static dimensions/aspect ratios for media.
- Lazy-load offscreen imagery.
- Prioritize only above-the-fold assets where justified.
- No unnecessary simultaneous heavy animations.
- No layout shifts while loading images.
- No N+1 image or component loading patterns.
- Stable component keys.
- No runtime third-party image hotlink dependency.
- Appropriate fallback media.

The first viewport must remain visually compelling even before every offscreen asset finishes loading.

---

# 19. Mandatory visual verification

Inspect actual rendered screenshots.

Required viewports:

- 1440 × 900
- 1024 × 768
- 768 × 1024
- 390 × 844

Review:

1. Does the featured content stand out immediately?
2. Does each community have its own recognizable identity?
3. Is the overall color palette rich but controlled?
4. Are images meaningful and working?
5. Are announcements visually distinct?
6. Are discussions readable?
7. Does the layout use desktop space properly?
8. Is there sufficient variation among activity items?
9. Does the Home feel active rather than static?
10. Do animations improve the experience?
11. Does the right sidebar add real context?
12. Does mobile retain the same product identity?

If the result still looks like a repetitive black-and-gray card feed, it fails.

If every activity has the same card layout, it fails.

If images are missing, it fails.

If the screen looks like an exact Discord clone, it fails.

If the Home looks like a generic social network with no community context, it fails.

Do not stop after the code compiles. Perform visual refinements based on actual rendered results.

---

# 20. Acceptance criteria

The redesign is successful when:

- Home feels like a rich, living community environment.
- The community-first identity remains clear.
- A large visual community spotlight anchors the page.
- Announcements, discussions, attachments and activity use distinct layouts.
- Community-specific imagery and colors add visual identity.
- Reactions, previews and highlights have polished interactions.
- The main content area is wide and visually engaging.
- The right sidebar is useful and compact.
- Every image reference works.
- All content comes from local deterministic fixtures.
- No Social Post system is introduced.
- No backend/API work is performed.
- Existing authentication and onboarding remain unchanged.
- Desktop/mobile screenshots demonstrate real visual improvement.

At the end, respond in Vietnamese with:

- Design direction.
- Components redesigned.
- Visual effects implemented.
- Sample activity types.
- Verified image assets.
- Files modified.
- Tests completed.
- Screenshots reviewed.
- Future API integration requirements.

**The goal is to give GLITCH the visual richness and community atmosphere seen in mature platforms like Discord, while creating an original, beautiful, modern Home centered on meaningful community activity.**

Make it feel like a place where something interesting is always happening — without requiring a new social-network backend.