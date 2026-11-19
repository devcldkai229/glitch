#!/usr/bin/env node
// End-to-end smoke through the real stack: browser-equivalent calls to the
// Next.js BFF (localhost:3000) → services → PostgreSQL / Redis / LocalStack.
//
// Credentials come from the environment only and are never printed:
//   GLITCH_E2E_EMAIL, GLITCH_E2E_PASSWORDS (one or more, separated by "\n";
//   tried in order, at most 2 attempts to avoid locking the account).
// Usage: node tools/e2e/smoke.mjs   (services + web dev server running)

const BASE = process.env.GLITCH_E2E_BASE ?? "http://localhost:3000";
const email = process.env.GLITCH_E2E_EMAIL ?? "";
const passwords = (process.env.GLITCH_E2E_PASSWORDS ?? "").split("\n").map((s) => s.trim()).filter(Boolean).slice(0, 2);
const jar = new Map();
const results = [];

function cookieHeader() {
  return [...jar.entries()].map(([k, v]) => `${k}=${v}`).join("; ");
}

function keepCookies(res) {
  for (const c of res.headers.getSetCookie?.() ?? []) {
    const [pair] = c.split(";");
    const i = pair.indexOf("=");
    const name = pair.slice(0, i).trim();
    const value = pair.slice(i + 1).trim();
    if (value === "") jar.delete(name);
    else jar.set(name, value);
  }
}

async function call(method, path, body, headers = {}) {
  const res = await fetch(BASE + path, {
    method,
    headers: {
      Accept: "application/json",
      Origin: BASE,
      "Sec-Fetch-Site": "same-origin",
      ...(body !== undefined ? { "Content-Type": "application/json" } : {}),
      ...(jar.size ? { Cookie: cookieHeader() } : {}),
      ...headers,
    },
    body: body === undefined ? undefined : JSON.stringify(body),
    redirect: "manual",
  });
  keepCookies(res);
  let json = null;
  const text = await res.text();
  try {
    json = text ? JSON.parse(text) : null;
  } catch {
    json = null;
  }
  return { status: res.status, json, headers: res.headers };
}

function check(name, ok, detail = "") {
  results.push({ name, ok });
  console.log(`${ok ? "PASS" : "FAIL"}  ${name}${detail ? `  (${detail})` : ""}`);
  return ok;
}

const sleep = (ms) => new Promise((r) => setTimeout(r, ms));

async function main() {
  if (!email || passwords.length === 0) {
    console.error("set GLITCH_E2E_EMAIL and GLITCH_E2E_PASSWORDS");
    process.exit(2);
  }
  // 1. Sign in through the BFF (refresh token stays in the HttpOnly cookie).
  let login;
  for (const pw of passwords) {
    login = await call("POST", "/api/auth/password-login", { email, password: pw });
    if (login.status === 200) break;
    if (login.status !== 401 && login.status !== 400) break;
  }
  if (!check("login via BFF", login.status === 200, `status ${login.status} ${login.json?.reason ?? login.json?.error ?? ""}`)) {
    return;
  }
  const session = await call("GET", "/api/auth/session");
  check("browser session has no access token", session.status === 200 && session.json && !("accessToken" in session.json));

  // 2. Shell aggregate (Identity + Community + Notification + Subscription).
  const shell = await call("GET", "/api/bff/shell");
  check("shell aggregate", shell.status === 200 && shell.json?.me?.id, `errors ${JSON.stringify(shell.json?.errors ?? {})}`);
  const me = shell.json?.me;

  // 3. Layer-1 guards: malformed id → 400 before any lookup.
  const bad = await call("GET", "/api/gw/community/v1/channels/not-a-uuid-123");
  check("gateway rejects malformed id", bad.status === 400);

  // 4. Create a community, hydrate its workspace.
  const slug = `e2e-${Date.now().toString(36)}`;
  const created = await call("POST", "/api/gw/community/v1/communities",
    { name: `E2E ${slug}`, slug, visibility: "PRIVATE", join_policy: "INVITE_ONLY" },
    { "Idempotency-Key": crypto.randomUUID() });
  if (!check("create community", created.status === 201 || created.status === 200, `status ${created.status} ${created.json?.error ?? ""}`)) return;
  const ws = await call("GET", `/api/community/workspaces/${slug}`);
  const general = (ws.json?.channels ?? []).find((c) => c.slug === "general" || c.name === "general") ?? (ws.json?.channels ?? [])[0];
  if (!check("workspace hydrate", ws.status === 200 && general?.id, `channels ${ws.json?.channels?.length ?? 0}`)) return;
  const again = await call("GET", `/api/community/workspaces/${slug}`);
  check("workspace hydrate again (cached path)", again.status === 200);

  // 5. Realtime: ticket → WS → subscribe channel + community.
  const ticket = await call("POST", "/api/realtime/ticket");
  if (!check("realtime ticket", ticket.status === 200 && ticket.json?.ticket, `status ${ticket.status}`)) return;
  const wsBase = ticket.json.wsUrl || process.env.NEXT_PUBLIC_REALTIME_WS_URL || "ws://127.0.0.1:8084/ws";
  const events = [];
  const sock = new WebSocket(`${wsBase}?ticket=${encodeURIComponent(ticket.json.ticket)}`, { headers: { Origin: BASE } });
  const opened = await new Promise((resolve) => {
    const t = setTimeout(() => resolve(false), 5000);
    sock.onmessage = (e) => {
      const f = JSON.parse(e.data);
      events.push(f);
      if (f.op === "hello") {
        sock.send(JSON.stringify({ op: "sub", d: { channel_ids: [general.id], community_ids: [created.json.id ?? ws.json.community?.id] }, ref: "1" }));
      }
      if (f.op === "sub_ok") {
        clearTimeout(t);
        resolve(true);
      }
    };
    sock.onerror = () => resolve(false);
  });
  check("websocket hello + sub_ok", opened, `ops ${events.map((e) => e.op).join(",")}`);

  // 6. Send a message (HTTP), expect message.created over the socket.
  const sent = await call("POST", `/api/messaging/channels/${general.id}/messages`,
    { client_message_id: crypto.randomUUID(), body: `hello from e2e @${me?.handle ?? "me"}`, format: "PLAIN" },
    { "Idempotency-Key": crypto.randomUUID() });
  check("send message", sent.status === 201 || sent.status === 200, `status ${sent.status} ${sent.json?.error ?? ""}`);
  let got = false;
  for (let i = 0; i < 40 && !got; i++) {
    got = events.some((e) => e.op === "ev" && e.d?.type === "message.created" && e.d?.channel_id === general.id);
    if (!got) await sleep(150);
  }
  check("message.created delivered over WebSocket (no polling)", got);
  const history = await call("GET", `/api/messaging/channels/${general.id}/messages?limit=20`);
  check("history page with profiles", history.status === 200 && (history.json?.items?.length ?? 0) > 0 && history.json?.profiles);
  sock.close(1000);

  // 7. Notification + billing + profile aggregates.
  const notif = await call("GET", "/api/bff/notifications?filter=all&limit=10");
  check("notifications aggregate", notif.status === 200, `items ${notif.json?.items?.length ?? 0}`);
  const prefs = await call("GET", "/api/gw/notification/v1/notification-preferences");
  check("notification preferences", prefs.status === 200);
  const billing = await call("GET", "/api/bff/billing?scope=USER");
  check("billing aggregate", billing.status === 200 && billing.json?.overview, `errors ${JSON.stringify(billing.json?.errors ?? {})}`);
  const profile = await call("GET", "/api/bff/profile");
  check("profile aggregate", profile.status === 200 && profile.json?.me?.id);

  // 8. Archive the test community so repeated runs stay tidy.
  if (created.json?.id && created.json?.version) {
    await call("POST", `/api/gw/community/v1/communities/${created.json.id}/archive`, { version: created.json.version }, { "If-Match": `"${created.json.version}"` });
  }
}

main()
  .catch((e) => {
    console.error("smoke crashed:", e?.message ?? e);
    results.push({ name: "crash", ok: false });
  })
  .finally(() => {
    const failed = results.filter((r) => !r.ok).length;
    console.log(`\n${results.length - failed}/${results.length} checks passed`);
    process.exit(failed ? 1 : 0);
  });
