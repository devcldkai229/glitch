# GLITCH — Design a World-Class Membership, Subscription & Billing Experience

Act as a World-Class Product Design Director, Premium Consumer App Designer, Creative Interaction Designer, Subscription UX Specialist, and Principal Next.js Engineer.

You are designing the complete GLITCH Subscription & Entitlements frontend.

READ `subscription-api-plan.md` and the actual GLITCH product architecture and design system before implementation.

**This is a FRONTEND-ONLY, LOCAL-SAMPLE-DATA task.**

Do not fetch real APIs.

Do not mock HTTP APIs.

Do not implement real payment processing.

Do not modify Go services, PostgreSQL, Cognito, LocalStack or Terraform.

---

# 1. CRITICAL — Reject generic AI/SaaS subscription design

The most important requirement is VISUAL IDENTITY.

GLITCH is a premium real-time community platform.

It is NOT:
- An AI chatbot subscription product.
- A generic productivity SaaS.
- A B2B admin billing console.
- A cloud hosting price calculator.
- A fintech wallet.
- A cryptocurrency dashboard.

DO NOT build the typical AI-generated pricing page with:

- Three identical Free / Pro / Enterprise cards.
- Giant purple glowing backgrounds.
- "Unlock your potential" copy.
- Sparkle icons everywhere.
- Random geometric gradients.
- Overloaded feature checkmark lists.
- Fake customer testimonials.
- Corporate analytics charts.
- Massive KPI counters.
- A generic "most popular" badge with no product justification.
- Hidden cancellation links.
- Payment-card input forms.

This is a community product with personality.

Subscription should feel like extending your identity, creativity and community possibilities.

**Make it feel collectible, crafted, expressive and premium — while remaining extremely clear about plans, limits, costs and lifecycle actions.**

---

# 2. Mandatory audit and design skill

Before implementation:

1. Read `subscription-api-plan.md` completely.
2. Read GLITCH architecture and feature requirements, especially FR-100 to FR-110.
3. Inspect existing Profile, Settings, Community Workspace, Home and App Shell.
4. Locate and read `make-ui-not-ai` or the closest available frontend-design skill.
5. Inspect design tokens and available shadcn/Aceternity components.
6. Examine existing route structure and frontend data conventions.
7. Prepare an art direction for both personal membership and community upgrades.

Do not claim a skill was used if unavailable.

Do not create a second visual design system.

---

# 3. Understand the TWO subscription contexts

This is fundamental.

GLITCH has two different subscriber scopes.

## A. USER Membership

Example plans:
- FREE
- PLUS

Subscriber:
An individual GLITCH user.

Purpose:
Personal benefits and account-level entitlements.

## B. COMMUNITY Membership

Example plans:
- FREE community entitlements
- COMMUNITY_PRO

Subscriber:
A specific community.

Purpose:
More capacity and capabilities for that community.

A user's PLUS plan does NOT automatically mean every community they belong to is COMMUNITY_PRO.

A COMMUNITY_PRO subscription does NOT automatically grant each member a personal PLUS subscription.

Keep these states, features and navigation distinct.

Do not merge them into a generic `premium: true` flag.

---

# 4. Complete page inventory

Implement these screens using existing route conventions:

### Membership discovery
1. Membership Overview.
2. Personal Plans & Benefits.
3. Community Plans & Benefits.
4. Plan Feature Comparison.

### Personal billing
5. My Membership / Personal Billing.
6. Personal Usage & Benefits.
7. Personal Subscription History.

### Community billing
8. Community Billing Overview.
9. Community Capacity & Usage.
10. Community Plan Management.

### Lifecycle and billing records
11. Upgrade/Change Plan Flow.
12. Cancel/Resume Flow.
13. Subscription Status and Grace States.
14. Invoice List.
15. Invoice Detail.
16. Local-only Payment Simulation Preview.

These can be composed into a smaller number of real routes with tabs, sheets and dialogs.

Do not create 16 unnecessary top-level routes.

Each experience must still be reachable, usable and visually complete.

---

# 5. Creative concept — GLITCH / More Room to Belong

Membership should feel like an extension of a living community space.

Art direction:

**Digital club culture + expressive community identity + editorial product design + refined interactive objects.**

### For USER PLUS

The visual story is PERSONAL EXPRESSION.

Possible headline:

**More room for what matters.**

Supporting copy:

**Make more space for the communities, ideas, and people you care about.**

Create an elegant personal membership visual.

This may resemble a premium GLITCH identity object or digital membership pass.

However:

- Do not make it look like a bank card.
- Do not make it look like an NFT.
- Do not add a fake membership number.
- Do not add a fake rank or achievement level.

It should feel like a beautifully designed extension of the user's identity.

### For COMMUNITY PRO

The visual story is COMMUNITY GROWTH.

Possible headline:

**Built for communities going further.**

Supporting copy:

**More room for your members. More ways to bring ideas together.**

Create a distinct hero composition using:

- A real community cover/identity.
- Community avatar.
- Relevant community imagery.
- A subtle membership emblem.
- A visually compelling benefits summary.
- Controlled community-specific accents.

The presentation should feel like upgrading a beloved community space, not purchasing a software license.

---

# 6. Art direction and layout

Preserve GLITCH's dark-first palette.

Use:
- Rich graphite surfaces.
- Controlled light contrast.
- Refined typography.
- Restrained periwinkle/blue accents.
- Community-derived secondary colors.
- Subtle metallic or satin-like visual finishes where tasteful.
- Beautiful localized accent lighting.

Choose one or two memorable signature compositions rather than animating everything.

### Typography

- Editorial display heading.
- Strong benefit titles.
- Clear numerical quota information.
- Readable body text.
- Carefully controlled uppercase labels.

Do not use giant price numbers as the only focal point.

### Visual motifs

Explore:
- Community cover art.
- Member avatar clusters using fictional fixtures.
- Structured channel motifs.
- Layered material surfaces.
- Soft directional lighting.
- Fine architectural lines.
- Subtle interaction depth.

Do not create a sci-fi AI interface.

### Use of images

Use verified local sample artwork where possible.

The imagery should represent communities, creativity, communication and identity.

Do not hotlink unstable stock images.

No broken image placeholders.

---

# 7. Membership Overview

This is the primary entry point.

Do NOT render three same-sized pricing boxes.

Build an editorial split experience.

### Header

Title:
**Make more of your space.**

Subtitle:
**A membership for you. More possibilities for your community.**

### Scope selector

Two clear choices:

**For You**

**For Your Community**

Use elegant animated tabs or segmented navigation.

Switching changes the entire story and benefits content, not only a few prices.

### Personal membership view

Show:
- The user's current plan.
- A crafted PLUS membership showcase.
- Key unlocked benefits.
- Relevant feature comparison.
- A clear action to view full plan details.
- A path to My Membership.

### Community membership view

Allow selecting a community the sample user owns or manages.

Show:
- Community cover and branding.
- Current community plan.
- Member/channel/storage capacity.
- Benefits of COMMUNITY_PRO.
- A clear path to Community Billing.

Do not show community billing actions to an ordinary member fixture without management permission.

---

# 8. Plan Catalog and Feature Comparison

Use the exact conceptual plan model from the API plan:

- FREE.
- PLUS, scope USER.
- COMMUNITY_PRO, scope COMMUNITY.

Keep personal and community comparisons separate.

### Sample feature keys

Use these API-plan features:

USER:
- `community.owned_max`
- `ai.tokens_month` where planned/available

COMMUNITY:
- `community.member_limit`
- `community.channel_max`
- `message.attachment_max_mb`
- `upload.storage_mb_month`
- `ai.tokens_month`
- `media.live_minutes_month`

### Reference sample quotas

The supplied plan contains these PROPOSED example values:

FREE:
- Owned communities: 5.
- Community members: 500.
- Channels: 100.
- Attachment size: 10 MB.
- Monthly storage: 1,024 MB.

PLUS USER:
- Owned communities: 50.
- AI token allowance: 200K monthly (future capability).

COMMUNITY_PRO:
- Members: 50,000.
- Channels: 500.
- Attachment size: 100 MB.
- Monthly storage: 51,200 MB.
- AI token allowance: 2M monthly (future capability).
- Live minutes: 3,000 monthly (future capability).

CRITICAL:

These numbers are planning placeholders, NOT approved commercial promises.

All displayed demo quota values must be labeled as sample/illustrative in the UI preview.

Do not invent real product pricing.

If monetary samples are needed for layout, define clearly labeled `samplePrice` fixture fields and show a prominent "Demo pricing — not an offer" explanation.

Do not imply planned AI or Media features are currently available.

Show a clear distinction between:
- Available now.
- Included when the capability launches.
- Not included.

Do not represent future AI/media benefits as active features unless project code confirms them.

### Visual presentation

Prefer:
- One expressive featured membership panel.
- A clear side-by-side feature comparison below.
- Expandable benefit explanations.
- Compact difference highlighting.
- Community-specific benefit storytelling.

Avoid a wall of identical checkmark cards.

---

# 9. Personal Billing — My Membership

Create an elegant account-level membership screen.

Header:
**Your membership**

Show:

- Current plan.
- Subscription status.
- Renewal/period information where provided by the fixture.
- Next scheduled change.
- Benefits.
- Usage.
- Recent billing activity.
- Manage subscription actions.

### Status presentations

Support fixtures for:

- FREE default (no subscription row).
- TRIALING.
- ACTIVE.
- PAST_DUE.
- GRACE.
- CANCELLATION SCHEDULED.
- EXPIRED.
- CANCELED.

The backend plan may represent cancellation-at-period-end as a pending cancellation flag/status. Adapt UI to actual documented semantics.

Do not invent contradictory state values.

### No-subscription behavior

FREE should be represented as a normal default entitlement state, not as a fake active subscription object.

The API plan explicitly states:

**Free = no subscription row.**

The UI must support this without fabricating a subscription ID or payment history.

---

# 10. Community Billing — A very important page

Create a visually distinctive community-level billing experience.

Example sample community:

**The Workshop**

Show:

- Community identity/banner.
- Current plan.
- Membership state.
- Member usage.
- Channel usage.
- Attachment size limit.
- Monthly storage.
- Relevant community benefits.
- Renewal/expiry state.
- Owner/manager actions.

### Suggested hero

A large community-cover composition with information integrated thoughtfully:

**Give The Workshop room to grow.**

Supporting text:

**More members, more possibilities, the same community spirit.**

Show compact capacity information below the hero.

Do not build a conventional enterprise billing dashboard with large charts and KPIs.

The purpose is to understand community capabilities and make a confident membership decision.

### Permission states

Fixtures should include:

- Community owner.
- Community manager with required permission.
- Ordinary member.
- User who does not belong to the community.

Only approved billing actors should see manage actions.

In a local preview, this is a demonstration of UI permissions, not real authorization.

---

# 11. Usage & Benefits

This page should be particularly polished.

Use clear, elegant usage meters.

Examples:

**Communities created**
3 / 5

**Community members**
342 / 500

**Channels**
68 / 100

**Storage**
420 MB / 1,024 MB

Use these numbers as SAMPLE DATA ONLY.

### Usage visual design

Prefer:

- Thin precise progress bars.
- Clear labels.
- Units.
- Reset information where applicable.
- Calm colored thresholds.
- Compact supporting explanations.

Avoid giant dashboard analytics charts.

Use muted progress color for healthy usage.

Use a warmer warning accent near limits.

Use a clear caution state when quota is exhausted.

Do not use alarming red for ordinary utilization.

### Quota states

Support:
- Healthy.
- Near limit.
- Exhausted.
- Unlimited.
- Not applicable.
- Future feature.
- Temporarily restricted.
- Grace period.

Do not show a generic zero limit when the benefit is not applicable to the current subscriber scope.

Use the correct units and period boundaries.

An exhausted quota must explain the restriction and provide an appropriate next action without dark patterns.

---

# 12. Upgrade and Change Plan Flow

Design a high-quality plan-change interaction.

Use a modal, drawer or focused secondary page based on the existing application pattern.

### Upgrade

Show:
- Current plan.
- Target plan.
- Benefits added.
- Effective timing.
- Demo pricing difference if available.
- Clear confirmation.

Do not imply backend persistence.

### Downgrade

Show:
- Target lower plan.
- Benefits that would change.
- Scheduled effective date at the end of the current period.
- Relevant quota impact.
- Clear confirmation.

Do not misleadingly present a scheduled downgrade as already applied.

### Cancellation

Show:
- Current plan.
- End-of-period effect.
- Date access changes.
- What happens to quotas.
- A clear cancel action.
- A visible way to dismiss the dialog.

Never hide cancellation behind multiple persuasive screens.

### Resume

If cancellation is scheduled and still reversible under the fixture policy, show:

**Keep my membership**

Use clear copy.

### State transitions

Use frontend-local state to demonstrate:

TRIALING → ACTIVE.

ACTIVE → PAST_DUE → GRACE → EXPIRED.

ACTIVE → cancellation scheduled → EXPIRED.

ACTIVE → scheduled downgrade → lower plan at period end.

The backend state machine is authoritative later; this task only visualizes the documented transitions.

Do not represent a frontend click as a successful real billing transaction.

---

# 13. Invoices

Implement an invoice list and invoice detail view.

### Invoice list

Show:
- Invoice reference.
- Subscriber context.
- Issue date.
- Status.
- Illustrative amount.
- View details action.

Use a clear list/table with tasteful typography.

No unnecessary 3D effects.

### Invoice detail

Show:
- GLITCH branding.
- Invoice reference.
- Subscriber.
- Plan and version context.
- Service period.
- Line items.
- Amounts.
- Payment status.
- Relevant notes.
- Navigation back to billing.

The plan requires simulation only.

**All invoices in this UI are fictional sample invoices.**

Do not imply they are legal tax invoices or official receipts.

Do not collect payment card details.

Do not create a real payment processor integration.

Do not offer a fake PDF download button unless a clearly marked sample document can actually be generated.

Do not invent real company billing addresses or tax registration details.

---

# 14. Subscription History

Build a refined subscription lifecycle timeline.

Display sample transitions such as:

- Trial started.
- Membership activated.
- Plan upgraded.
- Renewal scheduled.
- Cancellation requested.
- Cancellation resumed.
- Grace period entered.
- Plan expired.

Use event data consistent with subscription fixture history.

Suggested visual:
A compact vertical timeline with meaningful iconography, dates and status descriptions.

You may adapt Aceternity Timeline as a visual reference, but do not make it a huge marketing timeline.

Avoid pretending frontend sample events are audited server events.

---

# 15. Development-Only Payment Simulator Preview

The API plan includes a development simulator endpoint.

This frontend task must NOT call it.

Provide a small, clearly isolated development-only preview view to demonstrate UI responses to:

- Payment succeeded.
- Payment failed.
- Duplicate event.
- Out-of-order event.
- Trial ended.
- Grace period.
- Subscription expiry.

Prefer a local state selector within a dedicated UI-preview route.

Never place a real-looking "Pay now" card collection form in the main GLITCH app.

Never store card numbers.

Never call real billing APIs.

Never present simulator success as a real payment.

Do not expose simulator controls in production-facing user navigation.

---

# 16. Shared Subscription Fixture Architecture

Create typed fixture models that preserve:

- subscriber_type: USER or COMMUNITY.
- subscriber_id.
- plan code.
- plan version.
- entitlement features.
- subscription status.
- current period.
- trial period.
- scheduled downgrade.
- cancellation state.
- grace period.
- usage period.
- usage quotas.
- invoice records.
- lifecycle transitions.
- sample billing epoch/version when useful for future integration.

Use the same community IDs and user identities already present in the frontend fixtures.

Keep the sample state coherent across pages.

Example:

If The Workshop has COMMUNITY_PRO, the Community Billing view, capacity bars and its sample invoice must all agree.

If the user has PLUS, this must not silently upgrade Pixel Arcade's community features.

Never mix current plan entitlements with hypothetical target-plan benefits.

Preserve scope boundaries in types.

---

# 17. Aceternity and shadcn component guidance

Carefully study:

Aceternity:
- Card Spotlight.
- Expandable Card.
- Hover Border Gradient.
- Tabs.
- Timeline.
- Comet Card, only if a tasteful membership object benefits from it.

shadcn:
- Tabs.
- Progress.
- Dialog.
- Sheet.
- Select.
- Tooltip.
- Separator.
- Alert Dialog.
- Table/Data Table.
- Collapsible.
- Badge.
- Switch.

Use components as building blocks, not as the primary design concept.

### Special motion treatment

Allowed:

- Subtle plan-switch transitions.
- Gentle membership-object tilt.
- Soft cursor-responsive highlights within ONE hero panel.
- Smooth expansion of benefit details.
- Beautiful but restrained meter changes.
- Clear confirmation modal transitions.

Not allowed:

- Constant neon rotation.
- Glitter or particles everywhere.
- Big AI-style glowing pricing cards.
- Animated giant numbers.
- Excessive parallax.
- Heavy WebGL merely for decoration.
- Motion that hides contract terms.

The most memorable Subscription effect should be the membership presentation, not a wall of moving gradients.

---

# 18. UX trust and transparency

This is extremely important for subscriptions.

The UI must clearly distinguish:

- Current plan.
- Available plan.
- Scheduled plan.
- Expired plan.
- Free defaults.
- Demo prices.
- Sample invoices.
- Simulated payments.

Explain:
- When an upgrade takes effect.
- When a downgrade takes effect.
- When cancellation takes effect.
- What happens to existing usage.
- What remains available in GRACE.
- What happens after expiry.

Do not use misleading urgency, fake countdown timers, invented discounts or fabricated scarcity.

Do not use language such as:
- "Unlock the power of AI".
- "10x your productivity".
- "Supercharge your workflow".
- "Enterprise-grade everything".

Use GLITCH language centered on identity, community and creativity.

---

# 19. Frontend-only implementation rules

Use deterministic TypeScript fixtures and local React state.

NO:

- fetch.
- axios.
- TanStack Query requests.
- HTTP mock server.
- MSW.
- Cognito calls.
- Payment provider integration.
- S3 requests.
- Go service edits.
- Database migrations.
- Terraform.
- AWS resource operations.
- Fake authenticated-session bypasses.

All preview interactions must be explicit UI demonstrations.

Do not show false success messages such as "Your real subscription is now active".

Use copy such as:

**Preview updated — no billing changes were made.**

Keep the actual action points and future API mapping ready for integration.

---

# 20. Route and component architecture

Reuse the current App Shell and Settings navigation.

Conceptual structure:

- MembershipOverviewPage.
- PersonalPlansView.
- CommunityPlansView.
- MembershipShowcase.
- PlanComparison.
- PersonalBillingPage.
- CommunityBillingPage.
- UsageAndBenefits.
- SubscriptionStatus.
- PlanChangeDialog.
- CancellationDialog.
- InvoiceList.
- InvoiceDetail.
- SubscriptionTimeline.
- DevPaymentStatePreview.

Adapt this decomposition to the actual repository.

Do not create components for every minor text label.

Centralize fixture models and plan capability definitions.

Keep presentation independent from future API transport.

---

# 21. Empty, restricted and failure states

Design all important states:

- User on FREE.
- User on PLUS.
- Community on FREE.
- Community on COMMUNITY_PRO.
- Community has no billing history.
- No usage yet.
- Near limit.
- Quota exhausted.
- Trial active.
- Payment past due.
- GRACE.
- Cancellation scheduled.
- Downgrade scheduled.
- Expired subscription.
- Access denied to community billing.
- Unsupported future benefit.
- Invoice unavailable.
- Demo checkout rejected.

Do not show a blank analytics dashboard for Free users.

The FREE experience must still feel polished and respected.

---

# 22. Responsive design

Desktop:
- Rich membership composition.
- Clear comparison.
- Spacious but not empty layouts.
- Legible usage and invoice sections.

Tablet:
- Condensed navigation.
- Benefit panels stack naturally.

Mobile:
- No horizontal overflow.
- Elegant single-column membership showcase.
- Plan switch accessible by touch.
- Readable entitlement comparisons.
- Accessible payment-status dialogs.
- Compact invoice details.
- No critical information hidden behind hover.

Test 1440px, 1024px, 768px, 390px and 320px.

---

# 23. Mandatory visual verification

Render actual pages in the browser.

Capture:

1. Membership Overview — For You.
2. Membership Overview — For Your Community.
3. Personal Billing — FREE.
4. Personal Billing — PLUS.
5. Community Billing — COMMUNITY_PRO.
6. Plan Comparison.
7. Usage Near Limit.
8. GRACE / PAST_DUE.
9. Change Plan dialog.
10. Cancellation dialog.
11. Invoice Detail.
12. Mobile Membership Overview.
13. Mobile Community Billing.

Review every screenshot.

Ask:

- Does it resemble a premium community membership experience?
- Is it unmistakably GLITCH?
- Does it look like an AI SaaS pricing template?
- Is the distinction between USER and COMMUNITY scopes obvious?
- Is the membership hero aesthetically memorable?
- Are benefits easier to understand than in a pricing table?
- Are quotas and dates actually readable?
- Are planned features clearly marked?
- Are cancellation and downgrade terms transparent?
- Does mobile retain the design quality?
- Are all visuals and sample states coherent?

If it looks like three conventional pricing cards with violet gradients, REJECT and redesign.

If it looks like an enterprise finance dashboard, REJECT and redesign.

If it looks like a cryptocurrency membership card, REJECT and redesign.

If the design is beautiful but hides quota/expiry/plan information, REJECT and redesign.

---

# 24. Testing and handoff

Run:
- ESLint.
- TypeScript typecheck.
- Next.js build.
- Existing component tests.
- Local interaction tests.

Verify:
- USER/COMMUNITY scope switching.
- Plan selection.
- Usage meter states.
- Plan upgrade preview.
- Scheduled downgrade preview.
- Cancellation preview.
- Resume preview.
- Invoice detail navigation.
- Transition history.
- Payment simulator preview isolation.
- No real API requests.
- No payment data collection.
- No backend or infrastructure changes.

Deliver in Vietnamese:

1. Art direction.
2. Implemented routes/views.
3. Membership design concept.
4. Aceternity/shadcn components used.
5. Fixture architecture.
6. Interactive behaviors.
7. Screenshots reviewed.
8. Accessibility/performance checks.
9. Files changed.
10. Future API integration map.

## FINAL SUCCESS CRITERION

**GLITCH Subscription must feel like a beautiful extension of the community experience, not a generic subscription checkout page.**

Personal PLUS and Community PRO must have distinct narratives, visuals, capabilities and billing contexts.

The result should feel premium, recognizable, trustworthy and enjoyable — without sacrificing clarity or inventing real pricing/payment capabilities.