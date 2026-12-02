---
paths:
  - "apps/web/**"
---

# apps/web — Next.js UI + BFF

- **Next.js 16.4 / React 19.3 with `cacheComponents` and `partialPrefetching`.** Read `apps/web/AGENTS.md` and the relevant guide in `apps/web/node_modules/next/dist/docs/` before using a Next API you are unsure of. Do not remove the generated block in `apps/web/AGENTS.md`.
- BFF pattern (GL-ADR-026, [nextjs-bff.md](../../docs/architecture/nextjs-bff.md)): independent upstream calls start together (`Promise.all`), each with a timeout (existing calls use `AbortSignal.timeout(15_000)`); shape DTOs for the UI; stream slow parts behind `<Suspense>`/`loading.tsx`. A serial await of independent calls is a regression.
- Server-side calls to Identity use `identityUrl()` from `src/lib/identity-url.ts` (`IDENTITY_INTERNAL_URL` → direct :8081, else Traefik). Browser calls go through `src/lib/axios.ts` (`NEXT_PUBLIC_API_URL`) only for public auth endpoints or with the session access token.
- Client state: TanStack Query for server data (provider in `src/providers/app-providers.tsx`; `staleTime` 60s default), zustand stores in `src/stores/` for UI-only state. Never cache permissions as truth.
- Forms: react-hook-form + zod 4 schemas in `src/lib/validations/`. Server errors map to user messages in one place (see `src/lib/api/login.ts`, `errors.ts`).
- Live only: every screen reads the services through the BFF; there is no fixture/mock mode (removed 2026-11-20). Running the web needs the local stack (`deploy/docker` Compose + `pnpm services:run`). Never ship fake auth, fake tokens or a client-side "logged in" flag as authentication.
- Copy: every user-visible string goes through `useT()` / `getT()` / `tNow()` with keys in `src/i18n/messages/{en,vi}.ts` (parity checked by `messages.test.ts`); format dates and numbers with `useFormat()`.
- `/app/*` and onboarding are gated by `src/middleware.ts`; a client call that gets 401 sends the user to `/login` (`bffFetch`).

## Design system

- Components: `src/components/ui/` (shadcn `base-nova` on `@base-ui/react`, plus Aceternity registry pieces), feature folders `src/components/{auth,onboarding,home,profile,app-shell,landing}/`. Extend these before adding a new primitive; check `components.json` aliases (`@/components`, `@/lib`).
- Tokens live in `src/app/globals.css` (`--glitch-bg/surface/text/muted/accent/border`, fonts Manrope `--font-sans`, Syne `--font-display`, Geist Mono). Use tokens and Tailwind v4 utilities, not hard-coded hex values.
- Icons: `lucide-react` (shadcn default) and `@tabler/icons-react` as already used; motion via `motion`/`framer-motion` with reduced-motion respected.
- Every data view has loading, empty and error states; error states offer a retry and never blank the whole page.
- Accessibility: semantic elements, labelled inputs (`Label`), visible focus, keyboard-operable dialogs/sheets (base-ui handles focus traps), sufficient contrast on the dark theme, alt text for topic images.
- Responsive: mobile navigation exists in `app-shell/mobile-navigation.tsx`; check narrow widths.

## Verify

`pnpm exec nx run web:lint`, `web:typecheck`, `web:test-unit`, `web:build` (build uses placeholder env from `apps/web/project.json`). One test file: `cd apps/web && node --test --experimental-strip-types src/lib/<file>.test.ts` (imports need explicit `.ts`, no `@/` aliases). For visual checks, `.cursor/skills/webapp-testing` documents a Playwright flow.
