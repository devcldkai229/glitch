---
name: frontend-feature
description: Build or change a screen, component, form or BFF route in GLITCH apps/web (Next.js 16 App Router, React 19, Tailwind v4, shadcn base-nova, TanStack Query, NextAuth). Use for UI work on landing, auth, onboarding, home, profile/settings, app shell, or when wiring a screen to Identity through the BFF.
---

# Frontend feature in apps/web

Conventions: `.claude/rules/frontend.md` (+ `.claude/rules/security-auth.md` for auth/BFF files). Visual direction: `.cursor/skills/frontend-design/SKILL.md`. BFF pattern: `docs/architecture/nextjs-bff.md`.

## 1. Before coding

1. `git status` and `git worktree list`. Frontend is often Cursor's lane; confirm nobody else is editing the same files (`docs/development/agent-workflow.md`).
2. Read `apps/web/AGENTS.md`; when touching routing, caching, `cacheComponents`, server actions or middleware, read the matching guide under `apps/web/node_modules/next/dist/docs/`.
3. Find the closest existing screen and reuse its pieces: `src/components/ui/*`, the feature folder, `ProfileShell`/`AppShell`, form patterns in `src/components/auth/*`.
4. If data comes from a backend: read the Go route and DTO (e.g. `services/identity/internal/adapters/inbound/http/me.go`) and the TS types in `src/lib/api/identity-types.ts`. Do not invent fields; if the API lacks one, stop and raise it as a backend task.

## 2. Build

- Server vs client: keep pages/layouts as Server Components where possible; mark the smallest interactive leaf `"use client"`. Do not fetch in a client `useEffect` when a server load or TanStack Query fits.
- Data: list the upstream calls; start independent ones together; set timeouts; shape the response for the view. Mutations invalidate the affected query keys.
- Mock/live: extend `IdentityClient` (both `fakeIdentityClient` and `liveIdentityClient`) rather than branching inside components.
- States: skeleton/loading, empty, error with retry, optimistic update rollback where used, 401 → `/login`.
- Design: tokens from `globals.css`, existing typography (Syne display, Manrope body), existing radii/spacing. No new color literals or UI kit.
- Accessibility: labels, roles, focus order, keyboard paths for dialogs/sheets/menus, `aria-live` for async form errors, alt text.
- Responsive: verify at ~375px, ~768px and desktop.

## 3. Verify

```bash
pnpm exec nx run web:lint
pnpm exec nx run web:typecheck
pnpm exec nx run web:build
cd apps/web && node --test --experimental-strip-types src/lib/<changed>.test.ts   # if logic changed
```

For a visual check, run `pnpm dev` in `apps/web` (the user may already have it running on :3000) and use the Playwright flow in `.cursor/skills/webapp-testing/SKILL.md`. If you could not look at the page, say so.

## 4. Report

Screens/routes changed, components added or reused, API calls (mock or live), states covered, checks run, what was not verified visually, and any backend gap found.
