"use client";

import Link from "next/link";
import { useState } from "react";
import { Brush, Gift, Layers, Library, Lock, Store, Wand2 } from "lucide-react";

import { ErrorState } from "@/components/common/states";
import { useMe } from "@/components/cosmetics/shop-view";
import { CollectionsTab } from "@/components/designer/collections-tab";
import { PackComposer } from "@/components/designer/pack-composer";
import { EffectsTab } from "@/components/designer/effects-tab";
import { GiftsTab } from "@/components/designer/gifts-tab";
import { LibraryTab } from "@/components/designer/library-tab";
import { buttonVariants } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import { useDesignerMe, useWorkspace } from "@/hooks/cosmetics/use-designer";
import { useT } from "@/i18n/provider";
import { cn } from "@/lib/utils";

type Tab = "compose" | "library" | "effects" | "collections" | "gifts";

/**
 * Designer Studio (GL-ADR-035): import sprite sheets, build effects with
 * live placement, group them into themed collections and priced packs, and
 * publish to the Shop. The role is checked by Cosmetics on every request;
 * this page only hides itself for everyone else.
 */
export function DesignerStudio() {
  const t = useT();
  const me = useMe();
  const role = useDesignerMe();
  const ws = useWorkspace(role.data === true);
  const [tab, setTab] = useState<Tab>("compose");
  const [seed, setSeed] = useState<string | undefined>();

  if (role.isLoading) {
    return (
      <div className="mx-auto w-full max-w-[1600px] space-y-4 px-4 py-8 sm:px-6 lg:px-10">
        <Skeleton className="h-10 w-72" />
        <Skeleton className="h-64 w-full" />
      </div>
    );
  }
  if (role.data !== true) {
    return (
      <div className="grid min-h-[60vh] place-items-center px-6 text-center">
        <div className="max-w-sm">
          <div className="mx-auto grid size-14 place-items-center rounded-full bg-glitch-surface-2 text-glitch-muted ring-1 ring-glitch-border">
            <Lock className="size-6" aria-hidden />
          </div>
          <h1 className="mt-4 font-display text-xl font-semibold text-glitch-text">{t("designer.locked.title")}</h1>
          <p className="mt-1.5 text-sm text-glitch-muted">{t("designer.locked.body")}</p>
          <Link href="/app/shop" className={cn(buttonVariants({ variant: "outline", size: "sm" }), "mt-4 gap-1.5")}>
            <Store className="size-4" aria-hidden /> {t("designer.toShop")}
          </Link>
        </div>
      </div>
    );
  }

  const tabs: { key: Tab; icon: typeof Library; label: string }[] = [
    { key: "compose", icon: Wand2, label: t("designer.tabs.compose") },
    { key: "library", icon: Library, label: t("designer.tabs.library") },
    { key: "effects", icon: Brush, label: t("designer.tabs.effects") },
    { key: "collections", icon: Layers, label: t("designer.tabs.collections") },
    { key: "gifts", icon: Gift, label: t("designer.tabs.gifts") },
  ];

  return (
    <main className="relative min-w-0 flex-1 overflow-y-auto">
      <div className="mx-auto w-full max-w-[1600px] px-4 py-6 sm:px-6 lg:px-10 lg:py-8">
        <header className="mb-6 flex flex-col gap-4 sm:flex-row sm:items-end sm:justify-between">
          <div>
            <p className="text-xs font-semibold tracking-[0.2em] text-glitch-accent uppercase">{t("designer.kicker")}</p>
            <h1 className="font-display text-3xl font-bold tracking-tight text-glitch-text">{t("designer.title")}</h1>
            <p className="mt-1 max-w-2xl text-glitch-muted">{t("designer.subtitle")}</p>
          </div>
          <div role="tablist" aria-label={t("designer.title")} className="flex gap-1 rounded-xl bg-glitch-surface p-1 ring-1 ring-glitch-border">
            {tabs.map(({ key, icon: Icon, label }) => (
              <button
                key={key}
                type="button"
                role="tab"
                aria-selected={tab === key}
                onClick={() => {
                  setTab(key);
                  setSeed(undefined);
                }}
                className={cn(
                  "flex items-center gap-1.5 rounded-lg px-3.5 py-2 text-sm font-medium transition",
                  tab === key ? "bg-glitch-accent text-glitch-bg" : "text-glitch-muted hover:text-glitch-text",
                )}
              >
                <Icon className="size-4" aria-hidden /> {label}
              </button>
            ))}
          </div>
        </header>

        {tab === "gifts" ? (
          <GiftsTab me={me} />
        ) : tab === "library" ? (
          <LibraryTab
            onMakeEffect={(key) => {
              setSeed(key);
              setTab("effects");
            }}
          />
        ) : ws.isError ? (
          <ErrorState title={t("designer.errors.load")} description={t("states.errorBody")} onRetry={() => void ws.refetch()} />
        ) : !ws.data ? (
          <Skeleton className="h-96 w-full" />
        ) : tab === "compose" ? (
          <PackComposer ws={ws.data} me={me} />
        ) : tab === "effects" ? (
          <EffectsTab key={seed ?? "editor"} ws={ws.data} me={me} seedAsset={seed} />
        ) : (
          <CollectionsTab ws={ws.data} me={me} />
        )}
      </div>
    </main>
  );
}
