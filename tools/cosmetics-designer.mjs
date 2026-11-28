#!/usr/bin/env node
/**
 * Designer role admin (GL-ADR-035), local Compose only.
 *
 *   pnpm cosmetics:designer list
 *   pnpm cosmetics:designer grant <handle>
 *   pnpm cosmetics:designer revoke <handle>
 *
 * The designer role is owned by Cosmetics (cosmetics.designers). This
 * operator tool resolves a handle to the Identity user id (read only) and
 * writes the grant through psql inside the local glitch-postgres container.
 * It never runs against anything but that container.
 */
import { spawnSync } from "node:child_process";

const CONTAINER = process.env.GLITCH_PG_CONTAINER ?? "glitch-postgres";
const USER = process.env.POSTGRES_USER ?? "glitch";
const DB = process.env.POSTGRES_DB ?? "glitch";
const HANDLE = /^[a-z0-9_.]{2,32}$/;

function psql(sql) {
  const r = spawnSync("docker", ["exec", "-i", CONTAINER, "psql", "-q", "-X", "-A", "-t", "-v", "ON_ERROR_STOP=1", "-U", USER, "-d", DB], {
    input: sql,
    encoding: "utf8",
  });
  if (r.status !== 0) {
    console.error((r.stderr || r.error?.message || "psql failed").trim());
    process.exit(1);
  }
  return r.stdout.trim();
}

const [cmd, raw] = process.argv.slice(2);
if (cmd === "list") {
  const ids = psql(`SELECT user_id || '|' || to_char(created_at, 'YYYY-MM-DD') FROM cosmetics.designers WHERE revoked_at IS NULL ORDER BY created_at;`);
  if (!ids) {
    console.log("No designers yet.");
    process.exit(0);
  }
  for (const line of ids.split("\n")) {
    const [id, since] = line.split("|");
    const handle = psql(`SELECT handle FROM identity.user_profiles WHERE id = '${id}'::uuid;`) || "?";
    console.log(`@${handle}  ${id}  since ${since}`);
  }
  process.exit(0);
}

if ((cmd !== "grant" && cmd !== "revoke") || !raw) {
  console.error("usage: pnpm cosmetics:designer list | grant <handle> | revoke <handle>");
  process.exit(2);
}
const handle = raw.replace(/^@/, "").toLowerCase();
if (!HANDLE.test(handle)) {
  console.error("That does not look like a GLITCH handle.");
  process.exit(2);
}
// The handle is validated above and also bound as a psql variable (:'h'), never spliced raw.
const id = psql(`\\set h '${handle}'\nSELECT id FROM identity.user_profiles WHERE handle_normalized = :'h' AND status = 'ACTIVE' LIMIT 1;`);
if (!id) {
  console.error(`No active user @${handle}.`);
  process.exit(1);
}
if (cmd === "grant") {
  psql(`INSERT INTO cosmetics.designers (user_id, granted_by) VALUES ('${id}'::uuid, 'tools/cosmetics-designer')
        ON CONFLICT (user_id) DO UPDATE SET revoked_at = NULL;`);
  console.log(`@${handle} is now a designer (${id}). They see Designer Studio after a page reload.`);
} else {
  psql(`UPDATE cosmetics.designers SET revoked_at = now() WHERE user_id = '${id}'::uuid AND revoked_at IS NULL;`);
  console.log(`@${handle} is no longer a designer.`);
}
