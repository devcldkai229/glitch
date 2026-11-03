GLITCH — EXPERIENCE 04 / MESSAGING, THREADS & CONTENT INTERACTION
Full Cursor implementation prompt • UI-only with typed local fixtures • 03 Nov 2026
Act as a Principal Product Designer, Senior Next.js/React Engineer, Interaction Architect, and Accessibility Specialist. IMPLEMENT a COMPLETE and visually exceptional GLITCH Messaging frontend experience. This is a continuation of GLITCH's existing Community Workspace and Identity-powered shell, NOT a new app and NOT a Discord skin.
0. Mandatory repository and specification audit BEFORE making edits
Read the actual repository and relevant current documents, in this priority:
1. messaging-api-plan.md (PROPOSED, 2026-11-02): §§0–3, §§5.1–5.6, §6; exact DTO, permissions, pagination, tombstones, threads, statuses, attachments.
2. community-api-plan.md: community/channel tree, permission bit constants, channel types TEXT/ANNOUNCEMENT/LIVE, role-aware UI.
3. nextjs-bff.md: existing Next.js App Router architecture. This project is UI-only today: DO NOT implement its network integration yet.
4. GLITCH Features/FR/NFR: FR-018, FR-021–034, FR-047–049; database Master Entity Dictionary §03 Messaging; updated ADRs.
5. Current app shell, community fixture provider, community overview/channel UI, routes, typography/tokens, icons, and Identity profile implementation. Check which features already exist. Extend them; never wholesale replace or duplicate them.
6. Find and read installed make-ui-not-ai (or closest genuinely installed design skill); report the actual skill used, not an invented one.
Before coding, write a short implementation map: existing routes/components, proposed extension points, UI-state inventory, and design direction. Resolve route conflicts by preserving established real routes; routes listed below are recommendations, not authority over actual repo.
1. Hard boundary / architecture
FRONTEND + deterministic, typed local fixture state ONLY. NO fetch, axios, network clients, BFF Route Handlers, MSW, fake HTTP, real WebSocket, S3 upload, backend/database migration, Terraform, Cognito, new authentication flows, production subscription usage, or modified server permissions. DO NOT accidentally replace an already working real Identity User Profile.
- Preserve existing global GLITCH rail, community-specific channel sidebar, community header, member panels, and home/discover navigation.
- Reuse current preview persona and community fixtures; one coherent fixture store across list/thread/reaction/pin/read states.
- Model future API DTO and presentation view-model separately; use an explicit future mapper interface, not real API code. Do not claim messages are delivered/stored remotely.
- Use locally generated stable IDs, deterministically seeded timestamps/avatars, persistent-in-navigation in-memory state. Page refresh resets the demo; clear non-production preview disclosure.
- Exact API plan is PROPOSED; do not mistake it for deployed contracts. Add NO new Go/SQL fields, enums or domain services.
2. Art direction: "Conversations worth staying for"
The visual goal: a place where serious community discussions feel alive, beautifully readable, and personal. Premium dark graphite shell, restrained GLITCH electric-blue/periwinkle navigation accent, community-specific visual identity, warm off-white text, refined type rhythm, soft boundary lines, human avatars, beautiful attached photography. Richer than a generic chat UI, but quieter and more efficient than an experimental landing page.
- Main channel viewport must feel wide and balanced. Compact content density with breathable message groups, compelling pinned announcements, selective image/media previews, coherent timestamps, lightweight typography hierarchy. Never fill blank areas with decorative KPI cards.
- Make the composer a signature interaction: calm and precise, distinct focus, excellent keyboard behavior; not a huge glowing glass input.
- Interaction primitives: shadcn Resizable, ScrollArea, Sidebar, Sheet, Dialog, Drawer, Popover, ContextMenu, Command, Tooltip, Avatar, Tabs, Skeleton, AlertDialog, Textarea.
- Explore Aceternity Animated Tabs, Link Preview, Expandable Cards, File Upload, subtle Card Spotlight only where it truly improves UX (media/feature preview). Do NOT use animated beams/particles, constant 3D tilt, parallax, or massive glassmorphism inside daily chat.
- Reuse established icon set, components, app CSS variables, spacing scale and motion. Do not copy screenshots or clone Discord layout pixel-for-pixel.
3. Required experience / route inventory — COMPLETE all, in existing Community workspace
A. Channel conversation • existing /communities/[idOrSlug]/channels/[channelId]
- Rich channel header: icon by type, title, topic, scoped controls for Search/jump-to-message, Pinned, Threads, channel info and member context. Respond to permission and archived/read-only states.
- Main message timeline grouped thoughtfully by day/author, with readable author avatar/name, timestamps, message kind, edited/deleted indicators, links rendered safely, reply preview, compact reaction chips, attachment thumbnails, context hover toolbar.
- Timeline virtual layout may be unnecessary for demo; still avoid re-rendering whole channel on small reactions. Preserve scroll on edit/react/thread drawer; scroll anchoring when older messages are prepended.
- Channel history: initial page, load older (before_seq), jump to message (around_seq), deep-link highlight, unread divider, back-to-latest, empty channel, unavailable channel, permissions denied.
- One-to-many avatar hydration in future uses Identity ResolveBatch, but local fixture records are already resolved. Do not create request waterfalls.
B. Composer: text + rich interaction
- Multiline Textarea, Enter send / Shift+Enter new line (configurable if existing convention), keyboard focus, disabled states, 4,000-character display/limit, markdown-safe preview, mention autocomplete for user/role and @everyone when allowed, emoji selection, attachment draft tray, reply-to bar, edit mode, cancellation and confirmation.
- On 'send' update local in-memory demo only; mark LOCAL PREVIEW (subtle and clear) rather than delivered-to-server. Show optimistic local pending/failed/retry scenarios as a demo simulation, with stable client_message_id across retry; no fake real network activity.
- Slowmode and muted restrictions preview with explanatory copy. ANNOUNCEMENT channels are author/restricted posting areas; only authorized persona sees composer. Archived/read-only channels show no active composer.
- Draft preservation per channel during navigation in local state; copy feedback and keyboard behavior correct.
C. Message context actions
- React/unreact, Reply, Open thread, Copy link, Copy text, Edit own message, Delete own message, Pin/unpin (privileged), View edit history (moderator), and Report (only if linked moderation feature exists; otherwise clearly nonfunctional preview).
- Confirm destructive action. Delete is TOMBSTONE: replace body with Message deleted, retain the item position and channel sequence. Editing increments local version and content_revision; demonstrate version conflict locally without claiming backend 409.
- Reaction chip count and me state stay consistent with reactions drawer; no duplicate count on double click; 20 emoji keys max if modeling exact documented cap.
D. Threads • side panel / responsive mobile drawer
- Open from root message, list channel threads, thread root context, reply_count, last reply, open/locked/archived visual states, local reply composer, lock/archive/reopen controls for authorized persona, and thread state feedback.
- Thread replies share parent's channel_seq in the API plan, but MAIN timeline excludes thread replies. Keep fixture model consistent: sequence ordering and gap backfill must recognize both root messages and replies. Don't invent a separate unrelated sequence domain.
- Thread sidebar preferred desktop; mobile use full-screen Sheet/Drawer. Deep links from reply preview/pinned/search (search backend NOT implemented).
E. Pins and message details
- Pinned messages as a compact drawer/panel, not giant hero cards; source author, excerpt/media, pinning actor/time when sample supports, jump-to-source, unpin permission.
- Around-message navigation and focused highlight; revisions viewer shown only to allowed moderator persona. Revisions respect deleted-content redaction.
F. Attachments and media
- Local-only drag-drop / file picker preview with filename, MIME, file size, progress simulation (never S3), validation and remove; max 10 attachments/message; size cap shown from a fixture entitlement (e.g., community attachment limit, not invented backend call).
- Photo viewer/lightbox with aspect ratio, keyboard escape, next/prev, accessible alt; link cards and file rows. Use curated local assets, no broken remote images.
- Simulate INITIATED → UPLOADED → PENDING → CLEAN and QUARANTINED/FAILED only in dedicated demo controls if needed. Label scanner simulation; DO NOT call it actual AV detection or let unauthorized personas see non-clean assets.
G. Read state, unread and channel navigation integration
- Unread badges and last read position in the existing channel tree; local last_read_seq monotonic, navigational read state consistent between channel viewport, sidebar, and Home/Community preview if those fixtures share provider.
- Unread count is APPROXIMATE (last_seq – last_read_seq may include thread replies/tombstones), badge 99+; mention count is separate Notification domain, never infer it as exact from unread.
- Command-based switcher, keyboard navigation, channel collapse and mobile Sheet must continue working.
H. Failure/edge-case view states
- No messages, loading-like skeleton, no access to a private channel (do not display its name), archived channel, muted member, slowmode, banned/restricted persona, deleted root, edited/version conflict, failed local send/retry, attachment too large, quarantined media, message removed while deep-linking.
- A local "connection preview" toggle may demonstrate reconnect, gap and backfill behavior without any WebSocket; label SIMULATED CONNECTION. Do not display false live presence or pretend remote participants are typing.
- TEXT is the full scope. ANNOUNCEMENT gets distinctive author/content treatment with restricted posting. LIVE retains only the existing Community/Media placeholder; do not invent functioning streaming.
4. Sample domain shape and exact alignment
Read real schemas before choosing TS types. Representation guidelines (do not create SQL):
- messages: id, community_id, channel_id, channel_seq (UI DTO seq), author_user_id (UI author_id), client_message_id, body_text, body_format, reply_to_message_id, thread_root_message_id, kind, status, content_revision, edited_at, deleted_at, moderation_state, created_at, version.
- threads: id, channel_id, root_message_id, name, state, reply_count, last_reply_seq.
- message_reactions, message_reaction_counts, message_attachments / uploaded_assets, message_pins, read_cursors.
- Server response DTO documented in plan: {id, channel_id, seq, author_id, kind, body|null, format, reply_to, thread, attachments, reactions:[{emoji,count,me}], edited_at, deleted, pinned, created_at, version}. UI fixtures can be richer but map clearly to these concepts.
- Permission vocabulary: VIEW_CHANNEL, READ_HISTORY, SEND_MESSAGES, SEND_IN_THREADS, CREATE_THREADS, ADD_REACTIONS, ATTACH_FILES, MENTION_EVERYONE, MANAGE_MESSAGES, MANAGE_THREADS.
- Cross-context user_id and channel_id logical references; Community owns ACL, Messaging owns persisted message order, Realtime only transports updates. Never treat UI permission flags as production authorization.
Provide 4–6 distinct community/channel story environments with realistic, consistent message samples (not lorem ipsum): e.g., Workshop engineering discussion, Pixel Arcade playtest announcement, Model Lab benchmark thread, Design Commons visual critique. Each community gets its own palette and imagery. Seed 1–2 busy channels, a quiet channel, a new channel, a private channel inaccessible to a restricted preview persona, and an archived channel. Avoid fake production stats.
5. Interactions and data architecture
- Introduce small, strongly typed fixture selectors/reducers in a feature-local CommunityMessagingPreviewProvider ONLY if existing shared Community provider cannot be extended. Prefer one source of truth, with stable IDs and foreign references.
- Every local action must affect all relevant surfaces coherently: edit/delete ↔ timeline/thread/pins; react ↔ aggregate chip/participant list; read ↔ sidebar; archive/permission ↔ disabled composer.
- Keep profile/avatar display joined via fixture view-model; no Identity network call in this task. Do not merge fixture type with production API types.
- Separate presentational components from reducers and from future network adapters. No setTimeout pretending to call an HTTP API; optional local scenario transitions can be user-triggered.
- Keep browser-only APIs in client components where necessary. Local File objects must be cleaned up (revoke object URLs).
6. Deliverables and non-negotiable quality bar
Implement every required page/panel/state with production-level fit-and-finish in the existing app; do not stop at a static screenshot. Real actions must visibly modify local state. Provide route map, component map, fixture model, design summary, key files changed, and known mock-only limitations.

Verify app lint, TypeScript and build using existing project commands. Check mobile 390×844 and 320px, tablet 768px, desktop 1440×900, keyboard, Escape/focus traps, reduced motion, overflow, contrast, image loading, accessibility semantics, empty/error/destructive states. Include screenshots or precise visual QA observations if tooling available; never claim to have checked a screen you did not inspect.

Explicit anti-patterns to reject: blank all-gray chat, giant hero above the messages, Discord clone, unreadable tiny type, random glow gradients, separate duplicated navigation, hover-only crucial actions, fake WebSocket success, fake server message persisted, always-show private channel, unread badge computed as exact unseen messages, demo data leaking into real User Profile.

SUCCESS = GLITCH's existing Community Workspace becomes a genuinely beautiful and coherent full-featured Messaging local preview, ready for later typed integration with the PROPOSED Messaging plan, without breaking production auth/profile or modifying backend.