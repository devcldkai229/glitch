/** Live gift goal math (pure, unit-tested). */
export type GoalParts = { target_coins: number | null; progress_coins: number; items: { quantity: number; progress: number }[] };

/** Overall progress in percent: the mean of every part, each capped at 100 % (same as the web). */
export function goalPercent(goal: GoalParts): number {
  const parts: number[] = [];
  if (goal.target_coins) parts.push(goal.progress_coins / goal.target_coins);
  for (const it of goal.items) if (it.quantity > 0) parts.push(it.progress / it.quantity);
  if (!parts.length) return 0;
  return Math.round((parts.reduce((x, p) => x + Math.min(1, p), 0) / parts.length) * 100);
}
