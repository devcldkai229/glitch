"use client";

import { Clock, LogOut, Menu, Moon, Search, ShieldCheck, ShieldOff, Sun } from "lucide-react";
import Link from "next/link";
import { usePathname, useRouter } from "next/navigation";
import { Suspense, useEffect, useId, useState, useSyncExternalStore, type ReactNode } from "react";

import { ActionDialog } from "./action";
import { Button, Loading, Modal } from "./ui";
import { usePref, useT } from "@/i18n";
import type { Vars } from "@/lib/actions";
import { call, idleFor } from "@/lib/api";
import { GROUPS, NAV } from "@/lib/nav";
import { IDLE_MS, signOut, usePerms, useSession } from "@/lib/session";

// A clock that ticks every 10 seconds.
let now = 0;
function subscribeClock(fn: () => void) {
  now = Date.now();
  fn();
  const t = setInterval(() => {
    now = Date.now();
    fn();
  }, 10_000);
  return () => clearInterval(t);
}
const useNow = () => useSyncExternalStore(subscribeClock, () => now, () => 0);

const ENV_CLASS: Record<string, string> = { LOCAL: "bg-surface-2 text-ink", DEV: "bg-accent text-on-accent", PROD: "bg-bad text-bg" };

export function Shell({ children }: { children: ReactNode }) {
  const { t, locale, setLocale } = useT();
  const { env, me, expires_at } = useSession();
  const { any } = usePerms();
  const pathname = usePathname();
  const [menu, setMenu] = useState(false);
  const [palette, setPalette] = useState(false);
  const [theme, setTheme] = usePref("ops.theme", "dark");
  const [undo, setUndo] = useState<{ name: string; vars: Vars; subject?: string } | null>(null);
  const clock = useNow();

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === "k") {
        e.preventDefault();
        setPalette((v) => !v);
      }
    };
    const onAction = (e: Event) => setUndo((e as CustomEvent).detail);
    window.addEventListener("keydown", onKey);
    window.addEventListener("ops:action", onAction);
    return () => {
      window.removeEventListener("keydown", onKey);
      window.removeEventListener("ops:action", onAction);
    };
  }, []);

  const left = clock ? Math.max(0, Math.min(IDLE_MS - idleFor(), expires_at * 1000 - clock)) : IDLE_MS;
  const mfaFresh = clock > 0 && clock / 1000 - me.mfa_at < 300;
  const active = (href: string) => (href === "/" ? pathname === "/" : pathname.startsWith(href));

  return (
    <div className="flex min-h-dvh">
      <a href="#main" className="sr-only focus:not-sr-only focus:absolute focus:z-50 focus:bg-surface focus:p-2">
        {t("skip")}
      </a>
      <nav aria-label={t("nav")} className={`${menu ? "fixed inset-y-0 left-0 z-40" : "hidden"} w-56 shrink-0 overflow-y-auto border-r bg-surface p-3 lg:sticky lg:top-0 lg:block lg:h-dvh`}>
        <div className="mb-4 flex items-center gap-2 px-2 font-bold">
          GLITCH Ops
          <span className={`rounded px-1.5 text-[11px] font-bold ${ENV_CLASS[env] ?? ENV_CLASS.PROD}`}>{env}</span>
        </div>
        {GROUPS.map((g) => {
          const items = NAV.filter((n) => n.group === g && any(n.any));
          return items.length === 0 ? null : (
            <div key={g} className="mb-4">
              <div className="mb-1 px-2 text-xs text-muted">{t(`nav.${g}`)}</div>
              {items.map(({ href, key, icon: Icon }) => (
                <Link
                  key={href}
                  href={href}
                  aria-current={active(href) ? "page" : undefined}
                  onClick={() => setMenu(false)}
                  className={`flex h-8 items-center gap-2 rounded-md px-2 text-[13px] ${active(href) ? "bg-surface-2 font-semibold text-ink" : "text-muted hover:text-ink"}`}
                >
                  <Icon className="size-4 shrink-0" aria-hidden /> {t(`p.${key}`)}
                </Link>
              ))}
            </div>
          );
        })}
      </nav>
      {menu && <button type="button" aria-label={t("close")} className="fixed inset-0 z-30 bg-black/50 lg:hidden" onClick={() => setMenu(false)} />}
      <div className="flex min-w-0 flex-1 flex-col">
        <header className="sticky top-0 z-20 flex h-12 items-center gap-2 border-b bg-surface px-3">
          <Button variant="ghost" className="px-2 lg:hidden" aria-label={t("menu")} onClick={() => setMenu(true)}>
            <Menu className="size-4" aria-hidden />
          </Button>
          <button type="button" onClick={() => setPalette(true)} className="flex h-8 max-w-96 min-w-0 flex-1 items-center gap-2 rounded-md border bg-bg px-2.5 text-[13px] text-muted hover:border-muted">
            <Search className="size-3.5 shrink-0" aria-hidden />
            <span className="truncate">{t("palette.hint")}</span>
            <kbd className="ml-auto hidden text-xs sm:inline">Ctrl K</kbd>
          </button>
          <div className="ml-auto flex items-center gap-1.5 text-xs text-muted">
            <span className="hidden items-center gap-1 sm:flex" title={t("session.left")}>
              <Clock className="size-3.5" aria-hidden /> {Math.ceil(left / 60_000)}′
            </span>
            <span className="hidden items-center gap-1 sm:flex" title={mfaFresh ? t("mfa.fresh") : t("mfa.stale")}>
              {mfaFresh ? <ShieldCheck className="size-3.5 text-ok" aria-hidden /> : <ShieldOff className="size-3.5" aria-hidden />} MFA
            </span>
            <span className="hidden max-w-40 truncate px-1 text-ink md:inline" title={me.roles.map((r) => t(`role.${r}`)).join(", ")}>
              {me.display_name}
            </span>
            <Button variant="ghost" className="px-2" onClick={() => setLocale(locale === "vi" ? "en" : "vi")} aria-label={t("language")}>
              {locale.toUpperCase()}
            </Button>
            <Button variant="ghost" className="px-2" onClick={() => setTheme(theme === "dark" ? "light" : "dark")} aria-label={t("theme")}>
              {theme === "dark" ? <Sun className="size-4" aria-hidden /> : <Moon className="size-4" aria-hidden />}
            </Button>
            <Button variant="ghost" className="px-2" onClick={() => void signOut("out")} aria-label={t("signout")}>
              <LogOut className="size-4" aria-hidden />
            </Button>
          </div>
        </header>
        <main id="main" className="mx-auto w-full max-w-[1600px] min-w-0 flex-1 p-4 lg:p-6">
          <Suspense fallback={<Loading />}>{children}</Suspense>
        </main>
      </div>
      {palette && <Palette onClose={() => setPalette(false)} />}
      {undo && <ActionDialog {...undo} onClose={() => setUndo(null)} />}
    </div>
  );
}

type Hit = { id: string; label: string; href: string };

/** Ctrl+K: go to an area, or straight to a user, community, payment or case by id, handle or email. */
function Palette({ onClose }: { onClose: () => void }) {
  const { t } = useT();
  const { any, can } = usePerms();
  const router = useRouter();
  const uid = useId();
  const [q, setQ] = useState("");
  const [i, setI] = useState(0);
  const [found, setFound] = useState<Hit[]>([]);

  const s = q.trim();
  const canUsers = can("identity.user.read");
  useEffect(() => {
    if (s.length < 3) return;
    let stop = false;
    const timer = setTimeout(async () => {
      const hits: Hit[] = [];
      if (canUsers) {
        const r = await call<{ items: { id: string; handle: string; display_name: string }[] }>(`/api/ops/identity/users?q=${encodeURIComponent(s)}`).catch(() => null);
        for (const u of r?.body.items ?? []) hits.push({ id: `u${u.id}`, label: `${t("p.users")}: @${u.handle} · ${u.display_name}`, href: `/users/${u.id}` });
      }
      if (!stop) setFound(hits);
    }, 300);
    return () => {
      stop = true;
      clearTimeout(timer);
    };
  }, [s, canUsers, t]);

  const isId = /^[0-9a-f-]{36}$/i.test(s);
  const objects: [string, string, string][] = [
    ["community.community.read", "communities", "/communities/"],
    ["payment.intent.read", "billing", "/billing/intents/"],
    ["case.case.read", "cases", "/support/cases/"],
    ["broadcast.live.read", "live", "/live/"],
  ];
  const hits: Hit[] = [
    ...(s.length >= 3 ? found : []),
    ...(isId ? objects.filter(([p]) => can(p)).map(([, key, base]) => ({ id: base, label: `${t(`p.${key}`)}: ${s}`, href: base + s })) : []),
    ...(!isId && s.length >= 2 && can("community.community.read") ? [{ id: "cq", label: t("palette.community", { q: s }), href: `/communities?q=${encodeURIComponent(s)}` }] : []),
    ...NAV.filter((n) => any(n.any) && t(`p.${n.key}`).toLowerCase().includes(s.toLowerCase())).map((n) => ({ id: n.href, label: t(`p.${n.key}`), href: n.href })),
  ];
  const at = Math.min(i, Math.max(0, hits.length - 1));
  const go = (h?: Hit) => {
    if (!h) return;
    onClose();
    router.push(h.href);
  };

  return (
    <Modal open onClose={onClose} title={t("palette")}>
      <input
        autoFocus
        role="combobox"
        aria-expanded="true"
        aria-controls={`${uid}-list`}
        aria-activedescendant={hits[at] ? `${uid}-${at}` : undefined}
        aria-label={t("palette")}
        className="field"
        placeholder={t("palette.hint")}
        value={q}
        onChange={(e) => {
          setQ(e.target.value);
          setI(0);
        }}
        onKeyDown={(e) => {
          if (e.key === "ArrowDown" || e.key === "ArrowUp") {
            e.preventDefault();
            setI((at + (e.key === "ArrowDown" ? 1 : -1) + hits.length) % Math.max(1, hits.length));
          } else if (e.key === "Enter") go(hits[at]);
        }}
      />
      <ul id={`${uid}-list`} role="listbox" aria-label={t("palette")} className="mt-2 max-h-80 overflow-y-auto">
        {hits.map((h, n) => (
          <li
            key={h.id}
            id={`${uid}-${n}`}
            role="option"
            aria-selected={n === at}
            onPointerMove={() => setI(n)}
            onClick={() => go(h)}
            className={`cursor-pointer truncate rounded-md px-2.5 py-2 text-[13px] ${n === at ? "bg-surface-2" : ""}`}
          >
            {h.label}
          </li>
        ))}
      </ul>
    </Modal>
  );
}
