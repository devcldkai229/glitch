#!/usr/bin/env node
/**
 * PreToolUse guard for the Bash and PowerShell tools.
 *
 * Blocks commands that can mutate real AWS / Terraform state, destroy persistent
 * local data, rewrite shared Git history, or print secret files. Exit code 2
 * blocks the call and shows stderr to Claude. Anything not matched falls through
 * to the normal permission rules in .claude/settings.json.
 *
 * This is a guardrail, not a sandbox: it pattern-matches command text and can be
 * evaded by indirection. The human runs any blocked command themselves after
 * reviewing it.
 *
 * Runtime: Node >= 18, no dependencies. Fails open on unreadable input so a
 * malformed payload cannot wedge the session.
 */
import { readFileSync } from "node:fs";
import { pathToFileURL } from "node:url";

const SECRET_FILE =
  /(?:^|[\s"'=/\\])(?:\.env|\.env\.local|\.env\.cognito-dev|[\w.-]*\.tfstate(?:\.backup)?|terraform\.tfvars|[\w.-]+\.(?:pem|key|p12|pfx))(?=$|[\s"';|&)])/i;

// Commands that may name a secret file without reading its contents.
const SECRET_SAFE_VERBS = new Set([
  "ls",
  "dir",
  "test",
  "[",
  "test-path",
]);

const AWS_READONLY_OP =
  /^(get|list|describe|head|ls|help|presign|tail|filter|lookup|validate|simulate|wait)(-|$)/;
const AWS_VALUE_OPTS = new Set([
  "--profile",
  "--region",
  "--endpoint-url",
  "--output",
  "--query",
  "--color",
  "--cli-read-timeout",
  "--cli-connect-timeout",
  "--ca-bundle",
]);
const KUBECTL_VALUE_OPTS = new Set([
  "-n",
  "--namespace",
  "--context",
  "--kubeconfig",
  "--cluster",
  "--user",
  "-l",
  "--selector",
  "-o",
  "--output",
]);
const KUBECTL_MUTATING = new Set([
  "apply",
  "create",
  "delete",
  "replace",
  "patch",
  "edit",
  "scale",
  "autoscale",
  "rollout",
  "drain",
  "cordon",
  "uncordon",
  "taint",
  "label",
  "annotate",
  "set",
  "expose",
  "run",
  "cp",
]);
const HELM_MUTATING = new Set([
  "install",
  "upgrade",
  "uninstall",
  "delete",
  "rollback",
  "push",
]);

// Top-level repo directories and other paths that must never be recursively deleted.
const PROTECTED_RM_TARGETS = new Set([
  "/",
  "/*",
  "~",
  "~/*",
  ".",
  "./*",
  "..",
  "*",
  "$home",
  "%userprofile%",
  ".git",
  ".claude",
  ".cursor",
  ".github",
  "apps",
  "services",
  "infra",
  "deploy",
  "docs",
  "contracts",
  "tools",
]);

const REGEX_RULES = [
  {
    re: /\b(?:terraform|tofu)\b(?:\s+-chdir=\S+)?\s+(?:apply|destroy|import|taint|untaint|force-unlock|refresh|state\s+(?:rm|mv|push|pull|replace-provider)|workspace\s+(?:delete|new|select))\b/i,
    why: "Terraform state/resource mutation (apply/destroy/import/state/refresh). live/dev manages real AWS Cognito; live/local state is still owned by the human. Prepare the plan and ask the user to run it.",
  },
  {
    re: /\b(?:terraform|tofu)\b.*\binit\b.*(?:-migrate-state|-force-copy)\b/i,
    why: "terraform init with state migration moves Terraform state. Ask the user.",
  },
  {
    re: /-auto-approve\b/i,
    why: "-auto-approve skips human plan review. Never used in GLITCH.",
  },
  {
    re: /tf-dev\.ps1\b.*\s(?:apply|destroy|import|state|refresh|force-unlock)\b/i,
    why: "tf-dev.ps1 mutation against real AWS live/dev. Only the user runs this, after reviewing a saved plan.",
  },
  {
    re: /\bdocker\s+volume\s+(?:rm|remove|prune)\b/i,
    why: "Deletes Docker volumes (Postgres/Redis/LocalStack data).",
  },
  {
    re: /\bdocker\s+system\s+prune\b/i,
    why: "docker system prune can delete local data and images.",
  },
  {
    re: /\bdocker(?:\s+|-)compose\b.*\bdown\b.*(?:\s-v\b|\s--volumes\b)/i,
    why: "compose down -v deletes postgres_data / redis_data / localstack_data volumes.",
  },
  {
    re: /\bgit\b.*\bpush\b.*(?:\s--force(?:-with-lease|-if-includes)?\b|\s-f\b|\s\+[\w./-]+)/i,
    why: "Force-push rewrites shared history.",
  },
  {
    re: /\bgit\b.*\breset\b.*--hard\b/i,
    why: "git reset --hard discards uncommitted work (possibly another agent's).",
  },
  {
    re: /\bgit\b.*\bclean\b.*\s-[a-z]*f/i,
    why: "git clean -f deletes untracked files (possibly another agent's).",
  },
  {
    re: /\bgit\b.*\bcheckout\b.*(?:\s--\s|\s\.(?:\s|$)|\s-f\b|\s--force\b)/i,
    why: "git checkout -- / . / -f discards working-tree changes.",
  },
  {
    re: /\bgit\b.*\bstash\s+(?:drop|clear)\b/i,
    why: "Drops stashed work.",
  },
  {
    re: /\bgit\b.*\bbranch\b.*(?:\s-D\b|--delete\s+--force|--force\s+--delete)/,
    why: "Force-deletes a branch that may hold unmerged work.",
  },
  {
    re: /\bgit\b.*\bworktree\s+remove\b.*(?:\s-f\b|\s--force\b)/i,
    why: "Force-removes a worktree with possibly uncommitted work.",
  },
  {
    re: /\bgit\b.*\b(?:filter-branch|filter-repo)\b/i,
    why: "History rewrite.",
  },
  {
    re: /\bgit\b.*\b(?:commit|push|merge|rebase)\b.*--no-verify\b/i,
    why: "Skipping Git hooks is not allowed unless the user runs it.",
  },
  {
    re: /\bgh\s+(?:pr\s+merge|release\s+create|workflow\s+run|repo\s+delete|secret\s+(?:set|delete|remove))\b/i,
    why: "Merges, releases, workflow dispatch and secret changes are the user's decision.",
  },
  {
    re: /cmd[/\\]migrate\b.*\s(?:down|down-to|reset|redo)\b/i,
    why: "Down/reset migrations drop schema objects and data. Use forward-only migrations; the user runs rollbacks.",
  },
  {
    re: /\bbin[/\\]migrate(?:\.exe)?\s+(?:down|down-to|reset|redo)\b/i,
    why: "Down/reset migrations drop schema objects and data.",
  },
  {
    re: /\bgoose\b.*\s(?:down|down-to|reset|redo)\b/i,
    why: "Down/reset migrations drop schema objects and data.",
  },
  {
    re: /\b(?:psql|pgcli)\b.*\b(?:drop\s+(?:table|schema|database|role|owned)|truncate)\b/i,
    why: "Destructive SQL (DROP/TRUNCATE).",
  },
  {
    re: /\b(?:psql|pgcli)\b.*\bdelete\s+from\s+[\w."]+\s*(?:;|"|'|$)/i,
    why: "DELETE without WHERE.",
  },
  {
    re: /\bdropdb\b/i,
    why: "Drops a database.",
  },
  {
    re: /\.glitch[/\\]tfstate/i,
    why: "Touches the out-of-repo live/dev Terraform state directory.",
  },
];

/** Split a command line into rough segments on shell control operators. */
export function segments(command) {
  return command
    .split(/&&|\|\||;|\||\r?\n/)
    .map((s) => s.trim())
    .filter(Boolean);
}

/** Whitespace tokens with surrounding quotes stripped. */
function tokens(segment) {
  return segment
    .split(/\s+/)
    .map((t) => t.replace(/^["'`(]+|["'`)]+$/g, ""))
    .filter(Boolean);
}

/** First real command word, skipping env assignments and call/exec wrappers. */
function verb(toks) {
  let i = 0;
  while (
    i < toks.length &&
    (/^[A-Za-z_][A-Za-z0-9_]*=/.test(toks[i]) ||
      ["&", "sudo", "exec", "command"].includes(toks[i]))
  ) {
    i++;
  }
  return { word: (toks[i] ?? "").toLowerCase(), rest: toks.slice(i + 1) };
}

// Tokens after which the next word is itself a command (wrappers / shells).
const COMMAND_PREFIX = /^(?:-command|-c|\/c|npx|exec|&|call|xargs|sudo|command)$/i;

/**
 * Positional arguments after `tool` when it is in command position, skipping
 * options and their values. Returns null when `tool` is only an argument
 * (e.g. `grep -r aws .`).
 */
function positionalsAfter(toks, tool, valueOpts) {
  const idx = toks.findIndex(
    (t, i) =>
      t.toLowerCase() === tool &&
      (i === 0 || COMMAND_PREFIX.test(toks[i - 1]) || /^[A-Za-z_][A-Za-z0-9_]*=/.test(toks[i - 1])),
  );
  if (idx < 0) return null;
  const out = [];
  for (let i = idx + 1; i < toks.length; i++) {
    const t = toks[i];
    if (t.startsWith("-")) {
      if (!t.includes("=") && valueOpts.has(t)) i++;
      continue;
    }
    out.push(t.toLowerCase());
  }
  return out;
}

function checkAws(toks) {
  for (const tool of ["aws", "awslocal"]) {
    const pos = positionalsAfter(toks, tool, AWS_VALUE_OPTS);
    if (!pos || pos.length === 0) continue;
    const [service, op = ""] = pos;
    if (service === "help" || op === "help") continue;
    if (service === "configure" && /^(list|get)/.test(op)) continue;
    if (AWS_READONLY_OP.test(op)) continue;
    return `AWS CLI '${service} ${op}' is not on the read-only allowlist (get/list/describe/...). This applies to LocalStack endpoints too. Ask the user for explicit approval and let them run it.`;
  }
  return null;
}

function checkKube(toks) {
  const k = positionalsAfter(toks, "kubectl", KUBECTL_VALUE_OPTS);
  if (k && k.length && KUBECTL_MUTATING.has(k[0])) {
    return `kubectl ${k[0]} mutates a cluster. GLITCH has no approved Kubernetes target yet.`;
  }
  const h = positionalsAfter(toks, "helm", KUBECTL_VALUE_OPTS);
  if (h && h.length && HELM_MUTATING.has(h[0])) {
    return `helm ${h[0]} mutates a cluster.`;
  }
  return null;
}

function checkRemove(toks) {
  const { word, rest } = verb(toks);
  const isRm = ["rm", "rmdir", "del", "erase", "ri", "remove-item", "rd"].includes(word);
  if (!isRm) return null;
  const flags = rest.filter((t) => t.startsWith("-")).map((t) => t.toLowerCase());
  const targets = rest
    .filter((t) => !t.startsWith("-"))
    .map((t) => t.replace(/[/\\]+$/, "").toLowerCase() || "/");
  const recursive = flags.some(
    (f) => /^-[a-z]*r/.test(f) || f === "--recursive" || f.startsWith("-rec"),
  );
  for (const t of targets) {
    if (/\.tfstate/.test(t)) {
      return `Deleting Terraform state (${t}) is never automatic.`;
    }
    if (recursive && (PROTECTED_RM_TARGETS.has(t) || /^[a-z]:$/.test(t))) {
      return `Recursive delete of protected path '${t}'.`;
    }
  }
  return null;
}

function checkSecretRead(segment, toks) {
  if (!SECRET_FILE.test(segment)) return null;
  const { word, rest } = verb(toks);
  if (SECRET_SAFE_VERBS.has(word)) return null;
  if (word === "git" && ["check-ignore", "status", "ls-files"].includes((rest[0] ?? "").toLowerCase())) {
    return null;
  }
  // `cp .env.example .env` creates a local file from a template.
  if (["cp", "copy", "copy-item"].includes(word) && /\.example\b/i.test(segment)) {
    return null;
  }
  return "Command references a secret file (.env, *.tfstate, terraform.tfvars, keys). Read the matching *.example template instead; never print secret values.";
}

/**
 * Evaluate one shell command. Returns a block reason, or null to allow.
 * @param {string} command
 */
export function evaluate(command) {
  if (typeof command !== "string" || !command.trim()) return null;
  for (const seg of segments(command)) {
    for (const rule of REGEX_RULES) {
      if (rule.re.test(seg)) return rule.why;
    }
    const toks = tokens(seg);
    const reason =
      checkAws(toks) ??
      checkKube(toks) ??
      checkRemove(toks) ??
      checkGitRestore(seg) ??
      checkSecretRead(seg, toks);
    if (reason) return reason;
  }
  return null;
}

function checkGitRestore(segment) {
  if (!/\bgit\s+(?:-C\s+\S+\s+)?restore\b/i.test(segment)) return null;
  const staged = /--staged|\s-S\b/.test(segment);
  const worktree = /--worktree|\s-W\b/.test(segment);
  return !staged || worktree
    ? "git restore (without --staged) discards working-tree changes."
    : null;
}

function main() {
  let payload;
  try {
    payload = JSON.parse(readFileSync(0, "utf8"));
  } catch {
    process.exit(0);
  }
  const reason = evaluate(payload?.tool_input?.command ?? "");
  if (reason) {
    process.stderr.write(
      `GLITCH guard blocked this command: ${reason}\n` +
        "See .claude/README.md (Safety). If the user explicitly approves, they run it in their own terminal.\n",
    );
    process.exit(2);
  }
  process.exit(0);
}

if (import.meta.url === pathToFileURL(process.argv[1] ?? "").href) {
  main();
}
