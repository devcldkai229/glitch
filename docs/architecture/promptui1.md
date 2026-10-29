# GLITCH — Community Experience 01: Discovery, Creation, Preview & Joining

You are acting as a Principal Product Designer, Creative Director, Senior Next.js Engineer, and Interaction Design Specialist.

Design and implement the first major group of Community Service frontend experiences for GLITCH.

The design must feel like a premium, visually distinctive, community-first digital platform.

It must NOT look like:
- A generic AI-generated SaaS dashboard.
- A Discord UI clone.
- A basic directory of rectangular cards.
- An enterprise administration interface.
- A collection of unrelated Aceternity examples.

## 1. Mandatory source documents

Before writing code, carefully read the two project files:

1. `community-api-plan.md`
2. `nextjs-bff.md`

Search the repository for their actual locations.

Also inspect the existing GLITCH architecture, feature specification, design system and Community Service contracts.

These documents are the source of truth for the proposed experience.

IMPORTANT: `community-api-plan.md` is marked PROPOSED. Do not treat proposed API contracts or capabilities as already implemented.

Pay particular attention to Community API Plan sections:
- 3 — API conventions.
- 4.1 — Communities.
- 4.2 — Membership.
- 4.5 — Invites.
- 7 — Unresolved decisions.
- 8 — Implementation roadmap.

## 2. Frontend-only scope

For this iteration:

- Use deterministic, typed local sample data.
- Do not fetch real APIs.
- Do not create mock HTTP APIs.
- Do not use MSW.
- Do not connect to Community Service.
- Do not call Identity APIs from these new pages.
- Do not use WebSockets.
- Do not upload files to S3.
- Do not modify Go services.
- Do not modify Traefik, Cognito, Terraform or PostgreSQL.

The existing User Profile page already works with real APIs. Do NOT replace its functionality or introduce a competing sample profile implementation into existing routes.

Use one fictional preview identity only within Community demo fixtures.

Any local changes must be clearly presentation-only.

## 3. Required UI design skill

Find and read the installed `make-ui-not-ai` design skill, or the closest equivalent frontend design skill.

Use the skill to define:
- Art direction.
- Composition.
- Typography.
- Color.
- Information hierarchy.
- Interaction behavior.
- Responsive behavior.
- Visual verification.

Report which skill was actually used.

Study:
https://ui.shadcn.com/docs/components
https://ui.aceternity.com/components

Prefer shadcn/ui for accessible application primitives.

Use Aceternity selectively for expressive visuals.

Do not blindly install components or copy demos.

## 4. Creative direction — Communities as distinct worlds

Each GLITCH community should feel like its own world.

A Technology community should not look identical to a Gaming or Design community.

Build a visually rich, recognizable, dark-first browsing experience.

Example art direction:

- Deep neutral application canvas.
- Strong editorial typography.
- Rich community cover photography/illustration.
- Tasteful color accents tied to community identity.
- Refined layer depth.
- Clear join states.
- Subtle micro-interactions.
- Distinct card compositions.
- Comfortable content density.

The community imagery should provide most of the page's color.

Avoid generic purple gradients and massive glowing empty surfaces.

## 5. Required pages and experiences

Build all of the following frontend screens.

### PAGE A — Explore Communities

Suggested route:
`/discover/communities`

Use existing route conventions if different.

This is a premium community discovery page, not an admin list.

Content:

Header:
**Find your next corner of GLITCH.**

Supporting copy:
**Explore spaces built around the things you love.**

Include:
- Search communities.
- Topic/category browsing.
- Featured communities.
- Communities matching interests.
- Newly created public communities.
- Compact community previews.
- Join state and membership badges.
- Clear Create Community CTA.

Use fictional sample communities across Technology, Gaming, Artificial Intelligence, Design, Science, Music and Creative Projects.

Visual composition should have rhythm:
- One visually dominant featured community.
- Editorial community grid with varied sizes.
- A compact discovery list where appropriate.
- Distinctive cover imagery.
- No repeated identical feature cards everywhere.

The initial view should be visually exciting without feeling like a landing page.

The existing onboarding topic taxonomy should guide sample filtering.

Do not invent real popularity metrics or production rankings.

### PAGE B — Community Detail / Preview

Suggested route:
`/communities/[idOrSlug]`

When a user opens a community, show a visually strong profile for that community.

Required:
- Full-width cover/banner.
- Community icon.
- Name.
- Description.
- Topic labels where supported as presentation metadata.
- Visibility indicator.
- Join policy.
- Member count from fixtures.
- Community rules preview.
- Join / Request to Join / Invite Required action.
- Allowed public channel preview when applicable.

Use realistic examples with:
- PUBLIC community.
- PRIVATE community.
- OPEN join policy.
- APPROVAL join policy.
- INVITE_ONLY join policy.

Visibility and join policy are separate concepts.

Do not assume every public community is immediately joinable.

Do not expose private channel names or content to unauthorized sample personas.

Respect the future backend API semantics:
- Public preview does not imply private channel access.
- A guessable channel ID does not grant access.
- Forbidden private resources can resolve as not found.

Use a beautiful editorial header, not just a centered community card.

### PAGE C — Create Community Wizard

Suggested entry:
`Create Community` action.

Use a dedicated route or a large carefully designed dialog/sheet if it provides better usability.

This should be a premium creation experience with purposeful steps.

Recommended stages:

STEP 1 — Identity
- Community name.
- Slug.
- Description.
- Icon.
- Banner/cover preview.

STEP 2 — Access
- PUBLIC vs PRIVATE.
- OPEN / APPROVAL / INVITE_ONLY join policy.
- Clear explanation of the consequence of each selection.

STEP 3 — Review
- Beautiful community preview.
- Final settings summary.
- Create Community action.

Use local-only state.

Do not upload icon/banner to S3.

Use local file preview or verified built-in sample imagery.

The avatar/cover preview must behave independently of the real upload API.

Community creation in backend is expected to initialize:
- Community record.
- Default @everyone role.
- Owner membership.
- Default category.
- #general.
- #announcements.

Reflect these defaults in a PREVIEW summary, but do not claim database rows were created.

For the prototype, creating a community may add it to the in-memory fixture store with an obvious demo-only state.

No fabricated production persistence.

Check slug format locally, but do not claim a slug is globally available without backend validation.

### PAGE D — Join Community Interaction

The join experience must reflect the Community API Plan.

Modes:
- OPEN → locally transitions to ACTIVE membership.
- APPROVAL → locally transitions to PENDING request.
- INVITE_ONLY → cannot join directly.
- BANNED → cannot join.
- Community full → cannot join.
- Already ACTIVE → show Open Community.

Do not send any HTTP requests.

All states are sample-persona-driven.

Provide polished feedback:
- Clear states.
- No misleading success.
- Recoverable UI errors.
- Appropriate button labels.
- Smooth but restrained transitions.

Use shadcn Dialog, AlertDialog, Badge, Toast and Button patterns where appropriate.

### PAGE E — Invite Link Preview & Redemption

Suggested route:
`/invite/[code]`

Implement:
- Community identity.
- Cover.
- Member count from fixture.
- Invite expiry state.
- Invite usage state.
- Approval requirement.
- Join action.
- Valid / expired / exhausted / revoked preview scenarios.

The real backend stores an invite code hash, not plaintext invite codes in general lists.

Sample invite codes must be clearly fictitious and must not be mistaken for real secrets.

Use the route solely for UI preview at this stage.

When redeeming locally, update the preview membership state only.

Do not create a fake authenticated session.

## 6. Visual interaction references

Study suitable Aceternity components:

- Card Spotlight.
- Hover Effect.
- Layout Grid.
- Animated Tabs.
- Direction Aware Hover.
- Hover Border Gradient, if appropriate for one primary CTA.

Use restraint.

Suggested:
- Featured community image with elegant hover depth.
- Spotlight or subtle color response on featured community cards.
- Smooth switching between discovery categories.
- Polished modal transitions.
- Dynamic cover preview in Create Community.

Avoid constant particles, background WebGL or motion on every card.

## 7. Typed local data model

Create one coherent community fixture source.

Represent:
- Community.
- Visibility.
- Join policy.
- Membership state.
- Sample members count.
- Cover/icon asset.
- Topic tags as UI discovery metadata.
- Community rules.
- Invite preview.
- Current preview persona.

Use stable community IDs and slugs.

Avoid storing these fixture types as if they were final backend DTOs.

Maintain a clear mapping from future API responses to presentation models.

Use an isolated CommunityPreviewProvider or a similarly lightweight state layer if multiple pages need shared local interactions.

Do not add a heavy global state library unnecessarily.

Newly created sample communities and local join states should remain consistent during client navigation.

In-memory state is enough. Refresh persistence is not required, but clearly document the behavior.

## 8. Asset requirements

Use locally stored or verified images for community covers.

No unstable hotlinked image URLs.

No broken image icons.

No repeated generic cover image across unrelated communities.

Keep an asset manifest with actual existing files.

Verify imagery in desktop and mobile layouts.

Do not generate production user content.

## 9. Navigation and integration boundaries

Preserve the existing GLITCH authenticated App Shell.

Integrate:
- Home → Discover.
- Discover → Community Preview.
- Preview → Join or Open Community.
- Create Community → Demo Community Workspace.
- Invite Link → Community Preview/Workspace.

Do not modify User Profile or Login implementations.

Do not create duplicate navigation shells for each page.

If the Workspace route is not yet implemented, provide a safe placeholder pointing to the future Community Workspace task rather than inventing a real backend destination.

## 10. Performance and future API architecture

Read `nextjs-bff.md`.

When real API integration comes later:
- Next.js App Router acts as BFF.
- Public discovery can be independently loaded.
- Authenticated community metadata and profile hydration can be combined where appropriate.
- TanStack Query already exists and can be used for client-side mutations.
- Permission checks remain authoritative in Community Service.

For now, DO NOT implement fetchers, Route Handlers, network clients, API adapters, caching layers or mock HTTP servers.

Keep UI components cleanly separated from fixtures.

## 11. Tests and visual verification

Verify:
- Discover searching/filtering.
- Featured community selection.
- Community preview.
- Open join.
- Pending approval.
- Invite-only behavior.
- Expired/revoked/exhausted invites.
- Create wizard validation.
- Cover/icon local preview.
- In-memory community creation.
- Navigation coherence.
- Mobile responsive layout.

Capture:
- Desktop Discover.
- Mobile Discover.
- Community Detail.
- Create Wizard.
- Invite Preview.

Run lint, typecheck, build and relevant UI tests.

Do not claim a test passed unless it ran.

## 12. Completion criteria

Success means:
- GLITCH has a beautiful, engaging community discovery experience.
- Each sample community has a clear identity.
- Create Community is intuitive and visually polished.
- Join policies are represented correctly.
- Invite preview is believable.
- All interactions use local state.
- No API requests occur.
- Existing Profile, Auth and Onboarding remain untouched.

At the end, report in Vietnamese:
- Pages implemented.
- Route map.
- Components used.
- Sample data strategy.
- Interactions tested.
- Files modified.
- Screenshots reviewed.
- Backend API mapping for later integration.

Work exclusively within the frontend scope.