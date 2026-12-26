/**
 * Role ordering shared by web and mobile. Community keeps @everyone at
 * priority 0 and refuses any other value, and new roles may share a priority,
 * so moving a role means giving the custom roles dense priorities (N..1) and
 * sending only the rows that change.
 */
export type OrderableRole = { id: string; priority: number; version: number; isDefault: boolean };

/** Highest first, @everyone always last; ties keep a stable order by id. */
export function sortRoles<T extends OrderableRole>(roles: readonly T[]): T[] {
  return [...roles].sort((a, b) => Number(a.isDefault) - Number(b.isDefault) || b.priority - a.priority || (a.id < b.id ? -1 : 1));
}

/** The reorder body that moves `roleId` one step, or null when it cannot move. */
export function moveRole(
  roles: readonly OrderableRole[],
  roleId: string,
  dir: "up" | "down",
): { role_id: string; priority: number; version: number }[] | null {
  const custom = sortRoles(roles).filter((r) => !r.isDefault);
  const i = custom.findIndex((r) => r.id === roleId);
  const j = dir === "up" ? i - 1 : i + 1;
  if (i < 0 || j < 0 || j >= custom.length) return null;
  [custom[i], custom[j]] = [custom[j]!, custom[i]!];
  return custom
    .map((r, k) => ({ role: r, priority: custom.length - k }))
    .filter(({ role, priority }) => role.priority !== priority)
    .map(({ role, priority }) => ({ role_id: role.id, priority, version: role.version }));
}

/** Bits that hand out management power: giving one to @everyone asks first. */
export const POWERFUL_BITS: ReadonlySet<string> = new Set([
  "ADMINISTRATOR",
  "MANAGE_COMMUNITY",
  "MANAGE_ROLES",
  "MANAGE_CHANNELS",
  "MANAGE_MEMBERS",
  "MANAGE_MESSAGES",
  "MANAGE_THREADS",
  "MANAGE_INVITES",
  "MANAGE_NICKNAMES",
  "MANAGE_GLINTS",
  "MODERATE_MEMBERS",
  "KICK_MEMBERS",
  "BAN_MEMBERS",
  "MUTE_MEMBERS",
  "DEAFEN_MEMBERS",
  "MOVE_MEMBERS",
  "MENTION_EVERYONE",
  "VIEW_AUDIT_LOG",
]);
