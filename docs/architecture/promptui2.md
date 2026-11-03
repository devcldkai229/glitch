GLITCH — EXPERIENCE 05 / MEMBERSHIP, SUBSCRIPTIONS & ENTITLEMENT
Full Cursor implementation prompt • UI-only / no API • Premium non-generic art direction • 03 Nov 2026
Act as GLITCH's Principal Product Designer, Art Director, Subscription Domain Product Architect, and Senior Next.js App Router Engineer. DESIGN AND IMPLEMENT the entire beautifully crafted personal + community Subscription experience. Treat subscription as a meaningful extension of GLITCH's community-first product, not a generic pricing SaaS template. The product owner is explicitly dissatisfied with stereotypical AI-generated subscription UIs. This brief's visual standard is a core acceptance criterion.
0. Evidence and mandatory audit
BEFORE writing code:
1. Read subscription-api-plan.md dated 2026-11-02 thoroughly — plan catalog, §2 feature keys, §3 APIs, S1/S2/S3 phases, transitions, GRACE, invoice simulator, ownership and unresolved decisions. It is marked PROPOSED, not a guarantee of deployed endpoints.
2. Read GLITCH FR/NFR specification E11 / FR-100…FR-110 and database Master Entity Dictionary §04 (all 12 entities, enum definitions, relationships). Resolve plan-versus-schema discrepancies in a small Design assumptions note, do not silently invent fields.
3. Read community-api-plan.md (community owner, MANAGE_COMMUNITY, navigation, member limits), messaging-api-plan.md (attachment limits and storage), nextjs-bff.md (later integration only), and GLITCH ADRs.
4. Inspect the actual Next.js app's established app shell, typography, colors, spacing, user profile Settings, community-specific settings navigation, route naming and existing shadcn/Aceternity components. Reuse existing shared components, never introduce a second navigation shell.
5. Find and READ the installed make-ui-not-ai/equivalent design skill if available. Actually use its design critique procedure. Identify which installed skill was used.
6. Before implementation, give a short route inventory, design thesis, existing component inventory, and a decision log for fixture-only illustrative values. Then IMPLEMENT every page described below.
1. Absolute execution boundary
THIS REQUEST IS FRONTEND UI + TYPED DETERMINISTIC LOCAL SAMPLE DATA ONLY.

DO NOT:
- fetch API or introduce any network call; no Axios, TanStack fetch query, new BFF handlers, fake API server/MSW, fake OAuth, real payment gateway, browser payment SDK, Stripe, credit card forms, S3, backend writes, SQL migrations, Cognito, LocalStack/Terraform changes, or deploys;
- alter actual Identity-powered User Profile or Community permission implementation;
- invent a real billing provider, real receipts, tax compliance, price approval, storage entitlement, feature availability, production success messages, or payment completed claims;
- implement a production plan CRUD / pricing admin dashboard. The plan says feature keys are seed-defined and explicitly no admin UI in v1.
Use one isolated SubscriptionPreviewProvider with typed fixtures/selectors/actions. Local actions update ONLY in-memory demo state and reset on refresh. All material status copies say Preview / Simulated where needed. The sole purpose is to validate product experience and component architecture before real API integration. Do not make fake API calls just to show loaders.
2. Product/domain truth — DO NOT BREAK THIS
THERE ARE TWO DISTINCT BILLING SCOPES:
- USER: FREE (effective default without requiring a subscription DB row) and PLUS (USER scope). community.owned_max: FREE 5, PLUS 50 (placeholder quotas). Personal AI token allowance is proposed, not currently live AI entitlement.
- COMMUNITY: FREE default for individual community and COMMUNITY_PRO (COMMUNITY scope). community.member_limit: FREE 500, COMMUNITY_PRO 50,000; community.channel_max: 100 / 500; message.attachment_max_mb: 10 / 100; upload.storage_mb_month: 1,024 / 51,200; media.live_minutes_month: 0 / 3,000. ai.tokens_month USER/COMMUNITY is a future feature and belongs in a distinct availability state.
These values, plus any sample price, trial days or tax examples are ILLUSTRATIVE PRODUCT PLACEHOLDERS in the API plan; never present them as released pricing. If sample prices are used for visual review, mark them DEMO PRICING — NOT FINAL everywhere they appear, keep currencies consistent and typed, and show an explicit non-commercial preview disclaimer. Prefer price-neutral benefit exploration until owner approves price points.

PERSONAL PLUS CANNOT UNLOCK COMMUNITY_PRO LIMITS. Buying COMMUNITY_PRO does not automatically grant personal PLUS. Community subscriptions are owned/managed by authorized community owners, not ordinary members. No row for FREE does NOT mean trial expired or subscription canceled. Product entitlements are separate from Community roles: a moderator permission cannot override an expired paid entitlement.

Plan state: FREE default / TRIALING / ACTIVE / PAST_DUE / GRACE / CANCELED / EXPIRED; scheduled cancellation at period end; upgrade effective now; downgrade scheduled for period end. GRACE, grace_until, scheduled_plan_version_id, next_transition_at may differ between the original blueprint and proposed 00007 migration; CHECK actual migrations, mark any preview-only state and do not assume changes have been deployed. NEVER show GRACE and PAST_DUE as equally successful/fully paid.

Subscription API plan explicitly separates S1 (catalog + entitlement) from S2 (simulated lifecycle, invoice) and S3 (metered usage). UI can preview S2/S3 but must not imply backend functionality is ready. The current backend was reported PARTIAL. All billing/invoices are FAKE/SIMULATED TEST DATA, with NO card data.
3. Art direction: "GLITCH MEMBERSHIP STUDIO — A space worth growing"
3A. Experience thesis
Membership should feel like investing in your creative life and community, not subscribing to a corporate CRM. Design an editorial product experience: more like a beautifully curated digital membership publication and a thoughtful creator control surface than Stripe dashboard, GitHub billing clone or a random AI-generated Pro / Business / Enterprise pricing screen.

Visual metaphor: membership as capability, not status jewelry. “Make room for more.” / “Your space has room to grow.” See how more channels, people, uploads and live sessions become possible. The product still feels GLITCH: creative, technical, conversational and community-centered.
3B. Concrete art direction (must implement, not merely describe)
- Shell: GLITCH graphite/near-black with off-white typography, quiet cold-slate separators, restrained electric/periwinkle accent. No pure black monotony; use layered tonal surfaces, tactile detail and confident hierarchy.
- Main headline: editorial, large but controlled, expressive type scale, disciplined 12-column asymmetry, striking white space only where it has purpose. Include small section eyebrow and strong messaging, not generic Manage your subscription top-left on every screen.
- Instead of standard equal-width FREE | PRO | ENTERPRISE cards: create two separately curated experiences. Personal = more intimate typographic/story treatment and compact vertical comparison. Community = identity-rich header using THAT community's banner, icon and accent, benefits integrated with an accurate capacity/usage composition.
- High-quality membership selector: one selected plan occupies a visually confident horizontal editorial feature area. Alternative plan may appear as restrained comparison rows or a compact switch; avoid three identical boxes with glowing borders, giant checkmark lists and omnipresent gradients.
- Controlled details: fine-line rules, oversized plan wordmark where it reinforces identity, small pill labels, feature glyphs, meaningful imagery, soft responsive lighting within one hero ONLY. Use Card Spotlight at most once in a featured membership surface; maybe an Animated Tabs treatment for Personal / Community, Timeline for subscription lifecycle, Expandable Cards for benefits, and very restrained Animated Modal for upgrade confirmation. Functional tools use shadcn Tabs, Progress, Sheet, AlertDialog, ScrollArea, Table, Badge, Tooltip, Drawer, Separator, Skeleton.
- Never use: generic colorful SaaS metric tiles, 3 oversized pricing cards, endless checkmark matrix, purple-to-blue full-screen gradient, giant blurred neon halos, decorative credit card with fake numbers, coin/diamond/NFT graphic, AI-generated fake testimonials, pie charts just to fill space, pricing before explaining user/community scope, "most popular" badge without evidence.
- Every screen should look intentionally related but have its own information hierarchy. Use community banner/logo from existing fixture assets where permitted; fallback to a deliberately art-directed texture, not one random stock photo used repeatedly. Verify real asset files, avoid broken image hotlinks.
- Motion: purposeful tab underline, plan-state transitions, usage-meter interpolation, selected plan crossfade, quiet page enter, subtle hover. Honor reduced motion. No perpetual orbiting particles or confetti for fake purchase.
3C. Originality checkpoint
Before coding render or describe TWO distinct compositions for the key Membership page and choose one based on GLITCH brand constraints. Judge them against: originality, legibility, usefulness, correct scope, visual rhythm, UI density, responsive feasibility. Don't simply select Aceternity's pricing block wholesale. The chosen visual system must remain legible at 390px and when the copy is twice as long.
4. Complete page/route map — implement all as connected local preview UX
Routes below are suggestions. Inspect current repo route structure and preserve existing apps/web conventions; existing route wins. Ensure deep navigation works and breadcrumb/back returns are coherent.
PAGE 1 — Membership gateway / discovery
Suggested /membership (or aligned existing navigation destination).
- Hero: More room for what matters. or similarly specific GLITCH copy. Two entry paths side-by-side but visually unequal, NOT two generic marketing cards:
  - For you → FREE vs PLUS personal features, personal usage, number of owned communities.
  - For your community → choose from accessible OWNED/MANAGE_COMMUNITY communities, then compare FREE vs COMMUNITY_PRO for that community.
- A restrained explanation of user vs community billing; the same person can manage multiple communities each with different plan states. Illustrate capabilities with a few meaningful examples rather than fabricated personal stats.
- Small How membership works / FAQ, helpful links to current billing. Honest notices for preview-only pricing, AI/live not yet available. No fake countdown, scarcity, or upsell guilt.
PAGE 2 — Personal plan exploration / comparison
Suggested /membership/personal.
- FREE vs PLUS only. Distinct, editorial comparison of owned-community limit, AI credits (planned), and actually supported entitlement keys. No Community Pro in personal plan switcher.
- A fixed, readable selected-plan feature hero, not equally weighted pricing cards. Explore benefit narrative and capability difference; Current plan versus Explore PLUS state; itemized differences, accessible switcher, caveats and next action.
- Any billing period / currency UI is meaningful only if sample plan versions provide it; use consistent illustrative prices with a clear Preview pricing label, or omit prices entirely.
- Select PLUS opens the local-only Plan Change / Checkout Preview flow (PAGE 7), not a real payment.
PAGE 3 — Personal membership account hub
Suggested /settings/billing or existing user Settings > Membership.
- Current tier, effective source (FREE_DEFAULT vs SNAPSHOT) in dev details only, trial/renewal/downgrade/cancel status as applicable; time remaining / renewal date if fixture has one.
- One elegant standout benefit/capacity composition, not 6 colorful KPI tiles. Current community.owned_max usage; optional AI credits marked planned/unavailable when necessary; concise status/cost transparency.
- Primary actions change with state: Explore, Change Plan, Cancel at Period End, Resume, View Usage, View History, Invoices. Display only coherent actions (no cancel button when Free).
- A meaningful timeline showing upcoming renewal or plan change when scheduled; account membership must not look like a community membership.
PAGE 4 — Community membership account hub
Suggested /communities/[idOrSlug]/settings/membership.
- Scope header explicitly names this community and uses its banner/icon/accent. The owner sees an inviting Grow [Community Name] experience; an ordinary member gets appropriate restricted view/no owner billing details. This page must be in the existing Community Settings shell, not a standalone second app.
- Current community tier (FREE or COMMUNITY_PRO), capacity visualization for member limit, channel count, maximum attachment size, storage, live minutes (future availability), AI pool (future availability). Show only actually seeded usage with consistent limits; for features not measured in plan, display Not yet metered in this preview, don't fabricate quantities.
- One beautiful capacity panel: elegantly stacked thin horizontal segments or rail-based usage readings with used / allowed, remaining, reset date where applicable. Text always conveys exact units. Status near limit, exhausted, grace, pending downgrade.
- Owner actions: compare plans, change, cancellation/resume, view community usage, billing records. On a community switcher, preserve independent subscription statuses and never silently apply a user plan to the community.
- No production-worthy MANAGE_COMMUNITY check is implemented in frontend; role-aware preview only, backed by backend in future.
PAGE 5 — Community plan exploration & comparison
Suggested /communities/[idOrSlug]/settings/membership/plans.
- FREE vs COMMUNITY_PRO only; preview uses the current community's name/banner, not generic "enterprise business" art.
- Side-by-side benefit display is permitted only as a restrained editorial table/feature rail, NOT giant templated pricing cards. Specific important capabilities: member capacity, channels, attachment max MB, storage MB/month, AI tokens/month (future), live minutes/month (future). Clearly separate feature availability from entitlement numbers.
- Plan detail drawer or inline expandable capability stories, e.g. “Give a growing discussion more rooms,” “Keep shared visual work organized,” “Go live when the capability ships.” No false AI/OME buttons.
- Community owner can launch local preview change flow; members cannot. Display consequences of downgrade when existing membership/channel usage exceeds lower tier, and present the state as decision preview, not an actual enforcement claim.
PAGE 6 — Usage & Limits studio (personal and community)
Suggested /settings/billing/usage and /communities/[idOrSlug]/settings/membership/usage, sharing components but NOT conflating scopes.
- Elegant usage readings grouped by resources: capacity (owned communities/members/channels), uploads (size/storage), intelligence/live (future or plan-enabled), recent usage events where S3/AI metering will be available.
- Distinguish consumed, reserved, hard_limit, remaining and reset period as exact concepts. unlimited / not metered / no allowance / unavailable are DIFFERENT states. Do not equate null hard limit to zero or 0 credits to unlimited.
- Over-quota warnings and contextual upgrade routes. Show accurate units and a small timeline/usage breakdown only if the sample supports it. For S3 storage, use MB/GB conversion explicitly and consistently.
- Contextual help: why a specific upload might be blocked, how trial expiration affects ability to start a new live session, who to contact as a member.
- Include near-limit and quota-exhausted variants (button disabled where required). Avoid flat traffic-light status pills everywhere.
PAGE 7 — Plan change / simulated checkout flow
Use existing route or an accessible multi-step Dialog/Sheet rather than duplicating a giant checkout application.
- First show who is paying: self (USER) or specific community (COMMUNITY), current plan vs proposed plan, trial, effective date, billable period; ensure wrong-scope selection cannot proceed.
- Preview confirmation for upgrade NOW, downgrade at period end, subscribe from FREE, trial start, and cancel. Explicit description of consequence and effective moment.
- If plan has an illustrative price, calculate illustrative difference/proration in local fixture only, labeled Simulated estimate — not a charge. Do NOT collect card number, bank details, billing address or payment method.
- On confirming, update fixture subscription and transition history, optional invoice when simulation scenario says issued, plus entitlement/usage projections locally. Success copy must say Preview updated locally, not "Payment successful" or "Your card was charged".
- Show reversible confirmation where appropriate. Duplicate click should not create double simulated invoices/transitions.
PAGE 8 — Subscription lifecycle / status history
Suggested /settings/billing/activity and community equivalent.
- A beautiful, compact lifecycle timeline: trial begun, activated, upgraded, downgrade scheduled, billing failed, entered grace, canceled, expired, resumed, as relevant to the selected subscriber.
- Source mapping is subscription_transitions (from_status, to_status, effective_at, cause, event_id) with an explicit display-state map. Don't show technical billing_epoch publicly; keep it inside optional dev inspector.
- Current/previous state cards and upcoming effective date. Resolved, non-conflicting labels for Canceled at period end versus Already canceled.
PAGE 9 — Invoices list (SIMULATION ONLY)
Suggested /settings/billing/invoices, community equivalent.
- Elegant, mostly typographic receipt ledger table; headers Invoice, Period, Issued, Amount, Status, and View (whatever actual DTO supports). Not fake legal tax documents.
- Statuses DRAFT, ISSUED, PAID, VOID. Date range / filters and empty state with local data. Currency from invoices.currency, minor units formatted correctly.
- Scope isolation (USER invoices cannot mix with unrelated COMMUNITY invoices). Do not display raw provider IDs, personal card last four or made-up bank branding.
PAGE 10 — Invoice detail / receipt preview
Suggested /settings/billing/invoices/[invoiceId], community equivalent.
- Printable-feeling restrained layout inside dark app shell, optionally light paper-like content surface only if visually harmonious. Clearly mark DEMO INVOICE — NOT A TAX RECEIPT.
- Render invoice_number, status, period_start/end, issued_at, due_at, paid_at when present, subtotal_minor, tax_minor, total_minor, currency; line items from invoice_lines (description, quantity, unit_price_minor, amount_minor). Sum correctly.
- Copy invoice number, optional browser print if safe, back-to-list; no imaginary downloadable PDF unless actually generated client-side and tested, and no fake compliance statements.
PAGE 11 — Cancellation, recovery and restricted states
Accessible modal/drawer flows integrated from account hubs:
- Cancel at end of period: show remaining time and what stays accessible until period end; confirm/cancel; local cancel_at_period_end scenario.
- Resume: reverse scheduled cancellation if eligible; update local timeline.
- PAST_DUE: visible, non-alarmist remediation copy, explain simulated invoice failure, no real payment method form.
- GRACE: rights/expiry status shown accurately; preview of what happens after expiry, new media sessions denied when entitlement is no longer valid.
- EXPIRED: effective FREE default; no phantom paid features, no remaining paid quota entitlement.
- Pending downgrade: show next tier and date; explain consequences if current usage exceeds lower cap.
- Disabled button, unavailable plan, access denied, no invoices, no usage, no plan row scenarios.
PAGE 12 — Contextual entitlements in other product surfaces (preview-only)
- On community create wizard, show correct user owned-community limit; if exhausted, link to USER PLUS exploration. Do not sell COMMUNITY_PRO for this USER-scoped limit.
- On channel create, show community channel limit and link to COMMUNITY plan exploration if authorized.
- On attachment picker, show max MB from this community, no real subscription API call.
- A future AI/live feature card should show Planned / gated if unavailable, not active because plan catalog has a number.
- Do not modify feature implementations or auth; small presentational wrappers and links only, and only if existing UI integration is safe.
5. Typed local fixture model — exact API/database nomenclature
Base the fixture contracts on the docs, not fantasy types:
- plans: id, code, name, scope, tier_rank, state, billing_period, price_minor, currency, trial_days, effective_from/to, version.
- plan_versions: plan_id, revision, validity; plan_entitlements: plan_version_id, feature_key, is_enabled, quota_limit, quota_period, dimension, overage_policy.
- subscriptions: subscriber_type, subscriber_id, plan_version_id, status, started_at, current_period_start/end, cancel_at_period_end, canceled_at, trial_end, billing_epoch, version. GRACE, grace_until, next_transition_at, scheduled_plan_version_id only as future-preview extras if actual schema/plan supports them; document discrepancies rather than mutating backend.
- entitlement_snapshots: feature_key, allowed, hard_limit, effective_from, expires_at, policy_version, source_subscription_id.
- usage_periods: feature_key, period_start/end, consumed, reserved, hard_limit and counter_version; usage_reservations, usage_events are technical data, do not expose UUIDs as consumer content.
- subscription_transitions: from_status, to_status, effective_at, cause, event_id.
- invoices: invoice_number, status, subtotal_minor, tax_minor, total_minor, currency, issued_at, due_at, paid_at; invoice_lines: description, quantity, unit_price_minor, amount_minor; payment_simulator_events dev-only.
- Never create or imply a real card/payment-method entity. FREE effective entitlements must be returned by preview selector when subscription=null.
- Distinguish USER, COMMUNITY and local UI scope context. subscriber_id is a cross-context logical identity, NOT Identity profile or Community FK in Subscription DB.
Required sample stories, all within ONE consistent fixture engine:
1. New USER on FREE with no subscription row, 1 of 5 owned communities.
2. USER on PLUS ACTIVE with 8 of 50 owned communities and illustrative AI credits marked future.
3. USER on PLUS TRIALING, trial end clearly shown.
4. COMMUNITY_PRO ACTIVE at moderate usage and a distinctive community identity.
5. Another COMMUNITY on FREE approaching channel/member limit (but note caps are illustrative).
6. COMMUNITY_PRO with downgrade scheduled at end of period, usage that would exceed the lower cap.
7. PAST_DUE and GRACE scenario, plus an EXPIRED scenario that falls back to FREE.
8. Local invoice ledger with ISSUED/PAID/VOID examples and matching amounts/transitions.
All seed data refer to actual matching fixture user_id or community_id; avoid loose IDs or incoherent invoice math. Confirm FREE = zero current-subscription rows; users must still see correct free benefits.
6. Component architecture & meaningful interactions
- Reuse existing app shell and typography. Shared core components: MembershipScopeSwitcher, MembershipEditorialHero, CurrentPlanRail, EntitlementComparison, BenefitStory, UsageMeter, StatusTimeline, PlanChangeSheet, InvoiceLedger, InvoiceDetail, CancellationDialog, PreviewNotice. Names optional: match current repo conventions.
- Feature local folder with fixtures, types, pure selectors, previewStore/provider, UI presentation components, route pages. NO fake service layer that calls HTTP.
- Pure state transitions: subscribe, trial, activate, immediate upgrade, scheduled downgrade, cancel at end, resume, simulated fail -> PAST_DUE -> GRACE -> EXPIRED, refresh entitlements/usage, issue invoice only when business scenario supports; show results across ALL relevant pages. Local-only, opt-in interactions.
- Separate limited availability states and paid entitlements. Mark planned features and sample values; don't auto-enable future AI/live just because plans list quota keys.
- Disclose that privilege grants come from Community service in real integration; UI does not authorize managing others' billing. Do not allow changing a community not owned by fixture persona.
- Formatting utilities for locale-safe currency minor units (ISO 4217), storage units, reset dates, number grouping and pluralization. Period-relative labels should not rely on stale fixed dates; use a deterministic scenario clock provided by preview store, configurable from Dev Lab. No arbitrary recurring timers.
7. Responsiveness, accessibility, visual validation
- Desktop 1440×900: no narrow center pricing column floating in darkness; strong editorial layout and accurate content density.
- 1024px: scope selector and compare rail still readable. 768px: community cover and usage stack. 390×844 + 320px: full-width composed layout, actions never hidden or clipped, no horizontal pricing tables unless intentionally scrollable with affordance.
- WCAG-oriented contrast and focus, keyboard accessible scope toggle/comparison, ARIA semantics, high-contrast status cues with text (not only color), screen-reader progress, reduced-motion, locale/long-copy resilience.
- No blank remote assets. Check real images render. No accidental hidden overlay on tab/select/dialog. At least one full-page desktop and one mobile visual inspection for the membership gateway AND community membership hub; iterate rather than stopping at first compile.
8. Final Definition of Done (not just pages that render)
1. All 12 numbered experiences implemented as navigable screens, drawers, dialogs or contextual integrations; action states change coherently in local memory.
2. Design is distinctively GLITCH, not a pricing template; USER vs COMMUNITY scope is unmistakable. Include a brief design rationale explaining actual visual choices and exactly what AI-template anti-patterns were avoided.
3. All 7 core feature keys accurately mapped to the correct scope, future features labeled; current plan, usage, entitlement, history and invoices stay in sync.
4. FREE-without-row, TRIAL, ACTIVE, PAST_DUE, GRACE, EXPIRED, pending downgrade, cancel and resume are demonstrated without real payment. Demo money and invoices unmistakably simulated.
5. No production admin catalog editor, real payments, network requests, backend changes, Cognito changes or newly created cloud resources.
6. Run existing lint/typecheck/build and any preview store unit tests; report actual commands/results. Validate empty/restricted/mobile/reduced motion visual QA; don't assert testing that was not performed.
7. Provide the changed-file list, route map, scenario matrix, shared fixtures, copy/visual QA decisions and exact points where API adapters can be integrated later without implementing them now.
SUCCESS = a cohesive, art-directed, alive Membership Studio that GLITCH's community users would enjoy using, with strict domain correctness and zero fake production billing. Prioritize original composition, precise copy and real local interactions over quantity of decorative components.