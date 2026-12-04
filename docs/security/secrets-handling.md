# GLITCH — Secrets & configuration handling

> **Rule:** real secrets never enter git. Examples and docs may describe *names* of variables, never live values.

## 1. What may be committed

| Allowed | Forbidden |
|---|---|
| `.env.example`, `.env.*.example` with placeholders only | `.env`, `.env.local`, `.env.production`, any file with real secrets |
| Docs naming `AUTH_CLIENT_ID`, `GOOGLE_CLIENT_ID` etc. | Pasting client secrets, JWTs, private keys into docs/PRs/issues |
| CI using GitHub Actions `secrets.*` (injected at runtime) | Hardcoding secrets in workflow YAML |
| Public app IDs that are intentionally non-secret (rare; prefer still via env) | AWS access keys, OAuth client secrets, the token signing key, DB passwords, TLS private keys |

Placeholder style in examples:

```bash
NEXTAUTH_SECRET=<generate-locally-openssl-rand-hex-32>
GOOGLE_CLIENT_SECRET=<set-locally-never-commit>
```

## 2. Local developer workflow

1. Copy the example file next to the app/service:
   - Web: `cp apps/web/.env.example apps/web/.env.local`
   - Go service: `cp services/<name>/.env.example services/<name>/.env` (optional until the binary reads env files)
2. Fill values **only** in the ignored local file.
3. Generate secrets locally, e.g. `openssl rand -hex 32` — do not reuse CI placeholders.
4. Never `git add -f` a secret file. If a secret is committed by mistake: **rotate first**, then remove from history / open an incident (see `.cursor/skills/devsecops-review/references/incident-and-secrets.md`).

## 3. Layers of protection

```text
Developer machine          Repository
─────────────────          ──────────
.env.local (ignored)  -->  .env.example only
secrets/ (ignored)         .gitignore rules
manual discipline          security-standards rule
```

- **Prevent:** `.gitignore` + clear examples + review before push.
- **Respond:** revoke/rotate before rewriting git history.

Optional: enable GitHub native Secret scanning / Push protection on the remote when you want platform-level detection (not required by this repo's CI).

## 4. Token signing key and OAuth secrets (GL-ADR-065)

- Identity signs access tokens with an RSA key that lives **outside the repo** (`%USERPROFILE%\.glitch\auth\signing-*.pem`, created by `go run ./cmd/auth-keygen` or `pnpm services:env`, mode 0600). `AUTH_SIGNING_KEY_FILE` holds only its path. Never read, print, paste or commit the key; whoever has it can mint tokens for any user.
- Rotation: create a new key, point `AUTH_SIGNING_KEY_FILE` at it and list the old file in `AUTH_PREVIOUS_KEY_FILES` until its tokens expire (15 min). A leaked key: rotate with the old key **not** listed (every session signs in again).
- `GOOGLE_CLIENT_SECRET`, `SMTP_PASSWORD` and `RESEND_API_KEY` live only in the untracked `services/identity/.env`.
- AWS (GL-ADR-006): Cognito is retired; the remaining `live/dev` resources follow the same rule: no cloud credentials in the repo, short-lived OIDC for CI if cloud CD is ever approved.

## 5. Application runtime

- Load secrets from environment (or an approved secret manager later) — not from committed files.
- Do not log secrets, JWTs, private message bodies, or unnecessary PII.
- Test JWKS/JWT fixtures stay in test packages only; never trust test keys in production runtime.

## 6. Checklist before every push

- [ ] `git status` does not list `.env.local`, `*.pem`, `*.tfstate`, or `secrets/`
- [ ] `git diff` has no token/password/client_secret values
- [ ] New config vars have an updated `.env.example` with placeholders and a README note
