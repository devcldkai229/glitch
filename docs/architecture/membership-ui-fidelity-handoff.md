# Membership UI Fidelity — Handoff (promptui3)

Fixture-only Membership Studio gap-closure. Không HTTP Subscription / Stripe / Go.

## 1. Art direction

Editorial graphite / satin, không ba thẻ giá bằng nhau, không purple glow / “most popular”. Personal = membership pass (identity-forward). Community = cover-led hero + accent lettermark. DEMO MONTHLY only; Planned rõ ràng cho AI / live.

## 2. Routes / views

| Route | View |
|---|---|
| `/app/membership` | Gateway — tabs For You / For Your Community |
| `/app/membership/personal` | Personal explore + OwnedSpaces + EntitlementComparison |
| `/app/profile/settings/membership/**` | Personal hub / usage / activity / invoices (cần session cho profile shell) |
| `/app/communities/[slug]/settings/membership/**` | Community hub / plans / usage / invoices |
| `/ui-preview/membership-lab` | Scenario Lab (DEV) |

## 3. Membership design concept

Hai scope tách biệt: **Personal Plus** (owned communities) ≠ **Community Pro** (capacity một community). Overview đổi câu chuyện toàn phần qua tabs, không dual-panel ngang bằng nhau.

## 4. Components dùng

shadcn Tabs (segmented), Button, Dialog (PlanChoice / cancel), Image covers, `EntitlementComparison`, `MembershipPass`, `OwnedSpacesPreview`, `CommunityCapacityPreview`, `PreviewBanner`, Dev Lab.

## 5. Fixtures

Zustand `subscription-preview-store` + `data/subscription/*`. Worlds: Signal Lab / Pixel Forge / Orbit AI / Type Atelier. Scenario Lab 12 scenarios; Dev Lab User FREE…EXPIRED.

## 6. Behaviors

Plan preview Free↔Plus / Free↔Pro; Plan Choice Dialog MONTHLY sample; cancel / resume / schedule Free; invoice ledger; near-cap usage (Pixel Forge 460/500); GRACE/EXPIRED qua lab. Không thu card / không gọi API billing.

## 7. Screenshots (§23)

Captured in browser (local temp `cursor/screenshots/`): overview For You / Community; personal FREE & PLUS; community Pro plans + comparison; near-limit usage; grace/expired lab; change-plan & cancel dialogs; invoice ledger; mobile overview + community billing @390.

## 8. A11y / performance

Tabs `role=tab` / tabpanel; `prefers-reduced-motion` via `motion-safe:*`; trust banner luôn hiện. Cover images `priority` trên heroes. Invoice store selector ổn định (tránh getSnapshot loop).

## 9. Files changed (chính)

- `gateway-view.tsx`, `membership-editorial-hero.tsx`, `membership-pass.tsx` (mới)
- `personal-explore-view.tsx`, `community-plans-view.tsx`, `entitlement-comparison.tsx` (fix `_mb`)
- community + profile `membership/invoices/page.tsx` (selector ổn định)
- `docs/architecture/current-repository-map.md` §5c

## 10. Future API map (không wire)

Theo `subscription-api-plan.md`: plan catalog / entitlements, USER & COMMUNITY subscriptions, usage periods, invoice read, transitions. UI đã map feature keys catalog; BFF/HTTP vẫn PLANNED.

## Verify

- `nx run web:lint|typecheck|build` — pass (warnings sẵn có ngoài phạm vi)
- `node --test` `lib/subscription/mutations.test.ts` + `lab-mutations.test.ts` — 11 pass
- Cognito E2E / Subscription HTTP — không chạy
