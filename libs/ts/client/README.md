# @glitch/client

Shared TypeScript for `apps/web` and `apps/mobile` (GL-ADR-069). Pure modules only: no React, no Next.js, no React Native, no network calls.

- `api/`: Identity and Community wire types.
- `community/`: presentation types shared by both apps.
- `messaging/`: Messaging wire types, mappers and query keys.
- `realtime/`: Realtime protocol frames, routing, backoff and close actions.
- `i18n/`: locale config and the `translate` helper. Each app keeps its own dictionaries.

Rules: imports between files use relative paths with the `.ts` extension, so `node --test --experimental-strip-types` runs every test directly. The web keeps one-line re-export shims at the old paths.
