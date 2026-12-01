# GLITCH E2E scenarios (real stack)

Python Playwright scripts that drove each feature end to end on the local
stack while it was built: several real demo accounts, real services, fake
camera / microphone for Live and voice. They are the long-form regression
suite behind the Playwright Test specs in `apps/web/e2e`.

```powershell
pnpm dev:up                                   # whole stack + web on :3000
$env:WS_PASSWORD = "<demo account password>"  # never commit it
uv run --no-project --with playwright python tools/e2e/scenarios/e2e_live_engage.py
```

- Run from the repository root. Screenshots land in `tools/e2e/scenarios/out/` (ignored).
- Every script prints `PASS`/`FAIL` per check and cleans up what it created
  (test broadcasts, gifts, Glints) — keep it that way when adding one.
- Several scripts reuse helpers by `exec` of another script's top half
  (`e2e_glints.py` → login / `gw`; `e2e_live_phase1.py` → create / go live).
- Live scenarios start at most two broadcasts at a time (machine load).

| Area | Scripts |
|---|---|
| Auth, onboarding | `e2e_auth.py`, `e2e_join.py` |
| Chat, DMs, stickers, threads | `e2e_chat.py`, `e2e_composer.py`, `e2e_dm*.py`, `e2e_sticker.py`, `e2e_resume.py`, `e2e_zip.py` |
| Voice / video | `e2e_voice.py`, `e2e_voice_ui.py`, `e2e_voice_tl.py`, `e2e_video.py`, `e2e_wave.py` |
| Glints | `e2e_glints.py`, `e2e_glints_ui.py`, `e2e_m4.py`, `e2e_trending.py` |
| Cosmetics, Designer | `e2e_cosmetics.py`, `e2e_premium.py`, `e2e_designer*.py`, `e2e_packs.py`, `e2e_gizmo.py`, `e2e_drag*.py`, `e2e_studio.py`, `e2e_unpublish.py`, `e2e_svga_*.py`, `e2e_video_gift.py` |
| Live, Flares | `e2e_live.py`, `e2e_live_phase1.py`, `e2e_live_chat.py`, `e2e_live_engage.py`, `e2e_live_social.py`, `e2e_live_banner.py`, `e2e_legendary.py`, `e2e_remove.py`, `e2e_flares.py`, `e2e_coin.py` |
