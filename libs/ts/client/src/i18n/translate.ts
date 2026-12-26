/**
 * Message lookup without a runtime dependency:
 *   - keys are dot paths into a nested dictionary ("billing.pay.title");
 *   - `{name}` placeholders are replaced from vars;
 *   - plurals use sibling keys `<key>_one` / `<key>_other` (Intl.PluralRules),
 *     chosen when vars.count is a number;
 *   - a key missing in the active locale falls back to English, and a key
 *     missing everywhere renders the key itself (visible, never a crash).
 * Leaf module (types only from ./config) so node --test runs it directly.
 */

import type { Locale } from "./config.ts";

export type Dictionary = { [key: string]: string | Dictionary };
export type Vars = Record<string, string | number>;

/**
 * Resolves a dot path. A key may itself contain dots (plan feature keys such
 * as "community.owned_max"), so at each level the whole remaining path is
 * tried first, then one segment deeper.
 */
function lookup(dict: Dictionary | undefined, key: string): string | undefined {
  const walk = (node: Dictionary, parts: string[]): string | undefined => {
    for (let i = parts.length; i >= 1; i--) {
      const child = node[parts.slice(0, i).join(".")];
      if (child === undefined) continue;
      if (i === parts.length) return typeof child === "string" ? child : undefined;
      if (typeof child !== "string") {
        const found = walk(child, parts.slice(i));
        if (found !== undefined) return found;
      }
    }
    return undefined;
  };
  return dict ? walk(dict, key.split(".")) : undefined;
}

const pluralCache = new Map<string, Intl.PluralRules>();
function plural(locale: Locale, n: number): Intl.LDMLPluralRule {
  let rules = pluralCache.get(locale);
  if (!rules) {
    rules = new Intl.PluralRules(locale);
    pluralCache.set(locale, rules);
  }
  return rules.select(n);
}

export function interpolate(template: string, vars?: Vars): string {
  if (!vars) return template;
  return template.replace(/\{(\w+)\}/g, (m, name: string) => (name in vars ? String(vars[name]) : m));
}

export function translate(
  locale: Locale,
  messages: Dictionary,
  fallback: Dictionary,
  key: string,
  vars?: Vars,
): string {
  const resolve = (k: string) => lookup(messages, k) ?? lookup(fallback, k);
  let template: string | undefined;
  if (vars && typeof vars.count === "number") {
    const form = plural(locale, vars.count);
    template = resolve(`${key}_${form}`) ?? resolve(`${key}_other`);
  }
  template ??= resolve(key);
  return template === undefined ? key : interpolate(template, vars);
}
