"use client";

import { Search } from "lucide-react";
import { usePathname, useRouter, useSearchParams } from "next/navigation";
import type { ReactNode } from "react";

import { Button, Panel, Query, Table, useFieldLabel, type Column } from "./ui";
import { useT } from "@/i18n";
import { useOpsList, type Row } from "@/lib/api";

export type Filter = { name: string; options?: readonly string[]; placeholder?: string };

/**
 * A page of a service's list: filters in the URL, keyset paging, one row per
 * object. A select filter's first option is the default and is not sent.
 */
export function List({ service, path, query, filters = [], cols, actions, title, toolbar, empty, every, requireFilter }: {
  service: string;
  path: string;
  /** Fixed query parameters. */
  query?: Record<string, string>;
  filters?: Filter[];
  cols: Column[];
  actions?: (r: Row) => ReactNode;
  title?: ReactNode;
  toolbar?: ReactNode;
  empty?: string;
  every?: number;
  /** Ask for this filter before fetching anything. */
  requireFilter?: string;
}) {
  const { t, has } = useT();
  const label = useFieldLabel();
  const params = useSearchParams();
  const pathname = usePathname();
  const router = useRouter();

  const q = new URLSearchParams(query);
  for (const f of filters) {
    const v = params.get(f.name);
    if (v) q.set(f.name, v);
  }
  const ready = !requireFilter || q.has(requireFilter);
  const list = useOpsList(service, q.size ? `${path}?${q}` : path, { every, enabled: ready });
  const rows = list.data?.pages.flatMap((p) => p.items) ?? [];

  const set = (name: string, v: string) => {
    const next = new URLSearchParams(params);
    if (v) next.set(name, v);
    else next.delete(name);
    router.replace(`${pathname}?${next}`, { scroll: false });
  };

  return (
    <Panel title={title} actions={toolbar}>
      {filters.length > 0 && (
        <div className="flex flex-wrap items-end gap-3 border-b px-4 py-3">
          {filters.map((f) =>
            f.options ? (
              <label key={f.name} className="text-xs text-muted">
                {label(f.name)}
                <select className="field mt-1 min-w-32" value={params.get(f.name) ?? ""} onChange={(e) => set(f.name, e.target.value)}>
                  {f.options.map((o, i) => (
                    <option key={o} value={i === 0 ? "" : o}>
                      {has(`s.${o}`) ? t(`s.${o}`) : o}
                    </option>
                  ))}
                </select>
              </label>
            ) : (
              <form
                key={f.name}
                className="min-w-56 grow text-xs text-muted sm:max-w-sm"
                onSubmit={(e) => {
                  e.preventDefault();
                  set(f.name, String(new FormData(e.currentTarget).get("v") ?? "").trim());
                }}
              >
                <label>
                  {label(f.name)}
                  <span className="mt-1 flex gap-1.5">
                    <input key={params.get(f.name) ?? ""} name="v" type="search" className="field" defaultValue={params.get(f.name) ?? ""} placeholder={f.placeholder} autoComplete="off" />
                    <Button type="submit" className="h-9" aria-label={t("search")}>
                      <Search className="size-4" aria-hidden />
                    </Button>
                  </span>
                </label>
              </form>
            ),
          )}
        </div>
      )}
      {!ready ? (
        <p className="p-6 text-center text-[13px] text-muted">{t("search.first")}</p>
      ) : (
        <Query q={list}>
          {() => (
            <>
              <Table rows={rows} cols={cols} actions={actions} empty={empty} />
              {list.hasNextPage && (
                <div className="border-t p-3 text-center">
                  <Button onClick={() => void list.fetchNextPage()} disabled={list.isFetchingNextPage}>
                    {t("more")}
                  </Button>
                </div>
              )}
            </>
          )}
        </Query>
      )}
    </Panel>
  );
}
