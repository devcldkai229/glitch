# Web E2E (Playwright Test)

| Project | What it checks | Needs |
|---|---|---|
| `smoke` | Landing, login (Google + email), register, the sign-in gate keeps the target URL, the 404 page and status, security headers, Vietnamese copy | Only the web server. CI runs it on `next start` with no services |
| `app` | Signs in once, then sweeps every main screen: no failed API call, no runtime error, no raw i18n key or `undefined`/`NaN`, a heading, no sideways scroll at 390 px; the in-app 404; a community's screens | The real stack (`pnpm dev:up`) and a demo account |

```powershell
pnpm --filter web exec playwright install chromium   # once

pnpm --filter web e2e:smoke                          # against http://localhost:3000

$env:E2E_EMAIL = "<demo account>"; $env:E2E_PASSWORD = "<its password>"   # never commit
pnpm --filter web e2e                                 # smoke + signed-in sweep
```

- `E2E_BASE_URL` points the suite at another server; `E2E_START_SERVER=1` with `E2E_PORT` starts `next start` itself (needs `pnpm build` first), as CI does.
- Files missing from LocalStack S3 after a restart (stickers, attachments, designer sheets, Glint media) are ignored by the sweep: restore them with `pnpm stickers:restore` / `pnpm s3:restore`.
- The long multi-account scenarios (Live, voice, gifts, Designer) are in `tools/e2e/scenarios`.
