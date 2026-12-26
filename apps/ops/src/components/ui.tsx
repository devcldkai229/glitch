"use client";

import { AlertTriangle, Check, CheckCircle2, Circle, Copy, Lock, RefreshCw, XCircle } from "lucide-react";
import Link from "next/link";
import { usePathname, useRouter, useSearchParams } from "next/navigation";
import { useEffect, useId, useRef, useState, type ButtonHTMLAttributes, type ReactNode } from "react";

import { useT } from "@/i18n";
import type { ApiError, Row } from "@/lib/api";
import { usePerms } from "@/lib/session";

// --- buttons

const VARIANT = {
  default: "border border-line bg-surface-2 hover:border-muted",
  primary: "bg-accent text-on-accent font-semibold hover:opacity-90",
  danger: "border border-bad text-bad font-semibold hover:bg-bad/10",
  ghost: "text-muted hover:bg-surface-2 hover:text-ink",
};

export function Button({ variant = "default", className = "", ...p }: ButtonHTMLAttributes<HTMLButtonElement> & { variant?: keyof typeof VARIANT }) {
  return (
    <button
      type="button"
      className={`inline-flex h-8 items-center justify-center gap-1.5 rounded-md px-3 text-[13px] whitespace-nowrap disabled:opacity-50 ${VARIANT[variant]} ${className}`}
      {...p}
    />
  );
}

// --- states

export const Center = ({ children }: { children: ReactNode }) => <div className="grid min-h-dvh place-items-center p-6">{children}</div>;

export function Loading() {
  const { t } = useT();
  return (
    <div role="status" aria-label={t("loading")} className="w-full min-w-40 space-y-2 p-4">
      {[0, 1, 2].map((i) => (
        <div key={i} className="h-4 animate-pulse rounded bg-surface-2" style={{ width: `${100 - i * 18}%` }} />
      ))}
    </div>
  );
}

export function useErrorText() {
  const { t, has } = useT();
  return (e: unknown) => {
    const code = (e as ApiError | null)?.code ?? "error";
    return has(`err.${code}`) ? t(`err.${code}`) : t("err.error", { code });
  };
}

export function ErrorState({ error, retry }: { error: unknown; retry?: () => void }) {
  const { t } = useT();
  const text = useErrorText();
  return (
    <div role="alert" className="flex flex-wrap items-center gap-3 p-4 text-[13px]">
      <AlertTriangle className="size-4 shrink-0 text-warn" aria-hidden />
      <span>{text(error)}</span>
      {retry && (
        <Button onClick={retry}>
          <RefreshCw className="size-3.5" aria-hidden /> {t("retry")}
        </Button>
      )}
    </div>
  );
}

export const Empty = ({ children }: { children: ReactNode }) => <p className="p-6 text-center text-[13px] text-muted">{children}</p>;

/** A query's three states; one panel's failure never blanks the page. */
export function Query<D>({ q, children }: { q: { data?: D; error: unknown; isPending: boolean; refetch: () => unknown }; children: (d: D) => ReactNode }) {
  if (q.data !== undefined) return <>{children(q.data)}</>;
  if (q.error) return <ErrorState error={q.error} retry={() => void q.refetch()} />;
  return <Loading />;
}

/** A page or a panel the operator's roles do not cover. The server refuses too. */
export function Need({ any, children }: { any: readonly string[]; children: ReactNode }) {
  const { t } = useT();
  const p = usePerms();
  if (p.any(any)) return <>{children}</>;
  return (
    <div className="flex items-center gap-2 p-6 text-muted">
      <Lock className="size-4" aria-hidden /> {t("forbidden")}
    </div>
  );
}

// --- layout

export function PageHeader({ title, badge, sub, children }: { title: ReactNode; badge?: ReactNode; sub?: ReactNode; children?: ReactNode }) {
  return (
    <header className="mb-4 flex flex-wrap items-start justify-between gap-3">
      <div className="min-w-0">
        <div className="flex flex-wrap items-center gap-2">
          <h1 className="truncate text-lg font-bold">{title}</h1>
          {badge}
        </div>
        {sub && <div className="mt-0.5 text-[13px] text-muted">{sub}</div>}
      </div>
      {children && <div className="flex flex-wrap gap-2">{children}</div>}
    </header>
  );
}

export function Panel({ title, actions, children, className = "" }: { title?: ReactNode; actions?: ReactNode; children: ReactNode; className?: string }) {
  return (
    <section className={`mb-4 min-w-0 rounded-lg border bg-surface ${className}`}>
      {(title || actions) && (
        <div className="flex flex-wrap items-center justify-between gap-2 border-b px-4 py-2.5">
          <h2 className="text-[13px] font-semibold">{title}</h2>
          {actions && <div className="flex flex-wrap gap-2">{actions}</div>}
        </div>
      )}
      {children}
    </section>
  );
}

/** Tabs whose selection lives in ?tab=, so a link keeps it. */
export function Tabs({ tabs }: { tabs: { id: string; label: string; show?: boolean; content: () => ReactNode }[] }) {
  const pathname = usePathname();
  const params = useSearchParams();
  const router = useRouter();
  const uid = useId();
  const shown = tabs.filter((x) => x.show !== false);
  const { t } = useT();
  const active = shown.find((x) => x.id === params.get("tab")) ?? shown[0];
  if (!active) return <Empty>{t("forbidden")}</Empty>;
  const go = (id: string) => router.replace(`${pathname}?tab=${id}`, { scroll: false });
  return (
    <>
      <div
        role="tablist"
        className="mb-4 flex gap-1 overflow-x-auto border-b"
        onKeyDown={(e) => {
          const step = e.key === "ArrowRight" ? 1 : e.key === "ArrowLeft" ? -1 : 0;
          if (!step) return;
          const next = shown[(shown.indexOf(active) + step + shown.length) % shown.length];
          go(next.id);
          document.getElementById(`${uid}-${next.id}`)?.focus();
        }}
      >
        {shown.map((x) => (
          <button
            key={x.id}
            id={`${uid}-${x.id}`}
            type="button"
            role="tab"
            aria-selected={x === active}
            aria-controls={`${uid}-panel`}
            tabIndex={x === active ? 0 : -1}
            onClick={() => go(x.id)}
            className={`-mb-px border-b-2 px-3 py-2 text-[13px] whitespace-nowrap ${x === active ? "border-accent font-semibold text-ink" : "border-transparent text-muted hover:text-ink"}`}
          >
            {x.label}
          </button>
        ))}
      </div>
      <div role="tabpanel" id={`${uid}-panel`} aria-labelledby={`${uid}-${active.id}`} key={active.id}>
        {active.content()}
      </div>
    </>
  );
}

export function Modal({ open, onClose, title, children, wide }: { open: boolean; onClose: () => void; title: ReactNode; children: ReactNode; wide?: boolean }) {
  const ref = useRef<HTMLDialogElement>(null);
  const id = useId();
  useEffect(() => {
    const d = ref.current;
    if (open && d && !d.open) d.showModal();
  }, [open]);
  if (!open) return null;
  return (
    <dialog
      ref={ref}
      aria-labelledby={id}
      onCancel={(e) => {
        e.preventDefault();
        onClose();
      }}
      className={`m-auto max-h-[90dvh] w-[calc(100%-2rem)] overflow-y-auto rounded-xl border bg-surface p-0 text-ink ${wide ? "max-w-2xl" : "max-w-lg"}`}
    >
      <div className="p-5">
        <h2 id={id} className="mb-3 text-base font-bold">
          {title}
        </h2>
        {children}
      </div>
    </dialog>
  );
}

// --- values

const TONES: Record<string, "ok" | "warn" | "bad"> = {};
const tone = (list: string, v: "ok" | "warn" | "bad") => list.split(" ").forEach((k) => (TONES[k] = v));
tone("ACTIVE LIVE UP SUCCEEDED PAID PUBLISHED APPROVED EXECUTED RESOLVED OPEN_OK ON CONNECTED POSTED SENT TRIALING", "ok");
tone("PENDING OPEN IN_PROGRESS WAITING EXECUTING STARTING RECONNECTING ENDING GRACE PAST_DUE INVITED REVIEW_PENDING PROCESSING ISSUED DENIED P2 ARCHIVED", "warn");
tone("SUSPENDED DEACTIVATED DISABLED FAILED REMOVED REJECTED EXECUTION_FAILED UNREACHABLE ERROR OFF DELETED FAILED_PROCESSING P1", "bad");

const TONE = {
  ok: { cls: "border-ok/50 text-ok", Icon: CheckCircle2 },
  warn: { cls: "border-warn/50 text-warn", Icon: AlertTriangle },
  bad: { cls: "border-bad/50 text-bad", Icon: XCircle },
  none: { cls: "border-line text-muted", Icon: Circle },
};

export function Badge({ value, label }: { value: string; label?: string }) {
  const { t, has } = useT();
  const { cls, Icon } = TONE[TONES[value] ?? "none"];
  return (
    <span className={`inline-flex items-center gap-1 rounded-full border px-2 py-px text-xs whitespace-nowrap ${cls}`}>
      <Icon className="size-3 shrink-0" aria-hidden />
      {label ?? (has(`s.${value}`) ? t(`s.${value}`) : value)}
    </span>
  );
}

export function Id({ value, href }: { value: string; href?: string }) {
  const { t } = useT();
  const [done, setDone] = useState(false);
  const short = value.length > 16 ? `${value.slice(0, 8)}…${value.slice(-4)}` : value;
  return (
    <span className="inline-flex items-center gap-1 font-mono text-xs whitespace-nowrap" title={value}>
      {href ? (
        <Link href={href} className="text-accent hover:underline">
          {short}
        </Link>
      ) : (
        short
      )}
      <button
        type="button"
        aria-label={t("copy")}
        className="text-muted hover:text-ink"
        onClick={() => {
          void navigator.clipboard.writeText(value).then(() => {
            setDone(true);
            setTimeout(() => setDone(false), 1200);
          });
        }}
      >
        {done ? <Check className="size-3 text-ok" aria-hidden /> : <Copy className="size-3" aria-hidden />}
      </button>
    </span>
  );
}

export function Time({ value }: { value: string }) {
  const { locale } = useT();
  const d = new Date(value);
  if (Number.isNaN(d.getTime())) return <>{value}</>;
  return (
    <time dateTime={value} title={d.toISOString()} className="whitespace-nowrap tabular-nums">
      {d.toLocaleString(locale === "vi" ? "vi-VN" : "en-GB", { dateStyle: "short", timeStyle: "short" })}
    </time>
  );
}

export const money = (minor: number, currency: string, locale: string) => {
  try {
    const f = new Intl.NumberFormat(locale, { style: "currency", currency: currency.trim() });
    return f.format(minor / 10 ** (f.resolvedOptions().maximumFractionDigits ?? 2));
  } catch {
    return `${minor} ${currency}`;
  }
};

const UUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;
const STATES = new Set(["state", "status", "outcome", "priority", "message_status", "link_state", "moderation_state", "from_state", "to_state"]);

/** Where an id column leads. */
const LINKS: Record<string, string> = {
  user_id: "/users/", payer_id: "/users/", author_user_id: "/users/", host_user_id: "/users/", owner_user_id: "/users/", reporter_id: "/users/",
  sender_id: "/users/", recipient_id: "/users/", actor_user_id: "/users/", target_user_id: "/users/",
  community_id: "/communities/", intent_id: "/billing/intents/", broadcast_id: "/live/", case_id: "/support/cases/", approval_id: "/access/approvals/",
};

/** One field of an API row, shown by what its name and value say it is. */
export function Value({ name, row }: { name: string; row: Row }): ReactNode {
  const { t, locale } = useT();
  const v = row[name];
  if (v === null || v === undefined || v === "") return <span className="text-muted">—</span>;
  if (typeof v === "boolean") return v ? t("yes") : t("no");
  if (typeof v === "number") {
    if (name.endsWith("_minor") && typeof row.currency === "string") return <span className="tabular-nums">{money(v, row.currency, locale)}</span>;
    return <span className="tabular-nums">{v.toLocaleString(locale)}</span>;
  }
  if (Array.isArray(v)) return v.length && v.every((x) => typeof x !== "object") ? v.join(", ") : <code className="text-xs break-all">{JSON.stringify(v)}</code>;
  if (typeof v === "object") return Object.keys(v).length ? <code className="text-xs break-all">{JSON.stringify(v)}</code> : <span className="text-muted">—</span>;
  const s = String(v);
  if (STATES.has(name)) return <Badge value={s} />;
  if (/(^|_)(at|until|start|end)$/.test(name) && /^\d{4}-/.test(s)) return <Time value={s} />;
  if (UUID.test(s)) {
    const href = name === "subscriber_id" ? (row.subscriber_type === "COMMUNITY" ? "/communities/" : "/users/") : LINKS[name];
    return <Id value={s} href={href ? href + s : undefined} />;
  }
  return <span className="break-words">{s}</span>;
}

export function useFieldLabel() {
  const { t, has } = useT();
  return (name: string) => (has(`f.${name}`) ? t(`f.${name}`) : name);
}

export function Details({ row, fields }: { row: Row; fields: string[] }) {
  const label = useFieldLabel();
  return (
    <dl className="grid gap-x-6 gap-y-3 p-4 sm:grid-cols-2 lg:grid-cols-3">
      {fields.map((f) => (
        <div key={f} className="min-w-0">
          <dt className="text-xs text-muted">{label(f)}</dt>
          <dd className="text-[13px]">
            <Value name={f} row={row} />
          </dd>
        </div>
      ))}
    </dl>
  );
}

export type Column = string | { f: string; href?: (r: Row) => string; render?: (r: Row) => ReactNode };

export function Table({ rows, cols, actions, empty }: { rows: Row[]; cols: Column[]; actions?: (r: Row) => ReactNode; empty?: string }) {
  const { t } = useT();
  const label = useFieldLabel();
  if (rows.length === 0) return <Empty>{empty ?? t("empty")}</Empty>;
  return (
    <div className="overflow-x-auto" tabIndex={0} role="region" aria-label={t("table")}>
      <table className="w-full text-left text-[13px]">
        <thead>
          <tr className="border-b text-xs text-muted">
            {cols.map((c) => (
              <th key={typeof c === "string" ? c : c.f} scope="col" className="px-4 py-2 font-medium whitespace-nowrap">
                {label(typeof c === "string" ? c : c.f)}
              </th>
            ))}
            {actions && (
              <th scope="col" className="px-4 py-2 text-right font-medium">
                {t("actions")}
              </th>
            )}
          </tr>
        </thead>
        <tbody>
          {rows.map((r, i) => (
            <tr key={String(r.id ?? r.event_id ?? r.user_id ?? i)} className="h-10 border-b last:border-0 hover:bg-surface-2">
              {cols.map((c) => {
                const col = typeof c === "string" ? { f: c } : c;
                const inner = col.render ? col.render(r) : <Value name={col.f} row={r} />;
                return (
                  <td key={col.f} className="max-w-72 px-4 py-1.5 align-middle">
                    {col.href ? (
                      UUID.test(String(r[col.f])) ? (
                        <Id value={String(r[col.f])} href={col.href(r)} />
                      ) : (
                        <Link href={col.href(r)} className="text-accent hover:underline">
                          {inner}
                        </Link>
                      )
                    ) : (
                      inner
                    )}
                  </td>
                );
              })}
              {actions && (
                <td className="px-4 py-1.5">
                  <div className="flex justify-end gap-1.5">{actions(r)}</div>
                </td>
              )}
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

export function Tile({ label, value, sub, href, tone: tn }: { label: string; value: ReactNode; sub?: ReactNode; href?: string; tone?: "ok" | "warn" | "bad" }) {
  const Icon = tn ? TONE[tn].Icon : null;
  const body = (
    <>
      <div className="flex items-center gap-1.5 text-xs text-muted">
        {Icon && <Icon className={`size-3.5 ${tn === "ok" ? "text-ok" : tn === "warn" ? "text-warn" : "text-bad"}`} aria-hidden />}
        {label}
      </div>
      <div className="mt-1 text-2xl font-bold">{value}</div>
      {sub && <div className="text-xs text-muted">{sub}</div>}
    </>
  );
  const cls = "block min-w-0 rounded-lg border bg-surface p-4";
  return href ? (
    <Link href={href} className={`${cls} hover:border-accent`}>
      {body}
    </Link>
  ) : (
    <div className={cls}>{body}</div>
  );
}
