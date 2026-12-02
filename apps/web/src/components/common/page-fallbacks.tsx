"use client";

import Link from "next/link";
import { useEffect } from "react";
import { Compass, Home, RotateCw, SatelliteDish, TriangleAlert } from "lucide-react";

import { buttonVariants } from "@/components/ui/button";
import { useT } from "@/i18n/provider";
import { cn } from "@/lib/utils";

/** 404 for unmatched URLs and notFound(): what happened, two ways out. */
export function NotFoundView() {
  const t = useT();
  return (
    <main className="flex min-h-[70vh] flex-1 items-center justify-center px-4 py-16" data-testid="page-not-found">
      <div className="max-w-md text-center">
        <div className="mx-auto mb-6 grid size-16 place-items-center rounded-2xl border border-glitch-border bg-glitch-surface">
          <SatelliteDish className="size-8 text-glitch-accent" aria-hidden />
        </div>
        <p className="font-mono text-sm tracking-widest text-glitch-muted">{t("pageErrors.notFoundCode")}</p>
        <h1 className="mt-2 font-display text-3xl font-semibold text-glitch-text">{t("pageErrors.notFoundTitle")}</h1>
        <p className="mt-3 text-sm text-glitch-muted">{t("pageErrors.notFoundBody")}</p>
        <div className="mt-8 flex flex-wrap justify-center gap-3">
          <Link href="/app" className={cn(buttonVariants(), "gap-2")}>
            <Home className="size-4" aria-hidden /> {t("pageErrors.goHome")}
          </Link>
          <Link href="/app/discover" className={cn(buttonVariants({ variant: "outline" }), "gap-2")}>
            <Compass className="size-4" aria-hidden /> {t("pageErrors.goDiscover")}
          </Link>
        </div>
      </div>
    </main>
  );
}

/** Error boundary body: the segment failed, the app shell around it still works. */
export function SegmentErrorView({ error, retry }: { error: unknown; retry: () => void }) {
  const t = useT();
  const digest = error instanceof Error && "digest" in error ? String((error as Error & { digest?: string }).digest ?? "") : "";
  useEffect(() => {
    console.error(error);
  }, [error]);
  return (
    <div className="flex min-h-[60vh] flex-1 items-center justify-center px-4 py-16" role="alert" data-testid="page-error">
      <div className="max-w-md text-center">
        <div className="mx-auto mb-6 grid size-16 place-items-center rounded-2xl border border-glitch-danger/40 bg-glitch-danger/10">
          <TriangleAlert className="size-8 text-glitch-danger" aria-hidden />
        </div>
        <h1 className="font-display text-2xl font-semibold text-glitch-text">{t("pageErrors.errorTitle")}</h1>
        <p className="mt-3 text-sm text-glitch-muted">{t("pageErrors.errorBody")}</p>
        <div className="mt-8 flex flex-wrap justify-center gap-3">
          <button type="button" onClick={() => retry()} className={cn(buttonVariants(), "gap-2")}>
            <RotateCw className="size-4" aria-hidden /> {t("pageErrors.retry")}
          </button>
          <Link href="/app" className={cn(buttonVariants({ variant: "outline" }), "gap-2")}>
            <Home className="size-4" aria-hidden /> {t("pageErrors.goHome")}
          </Link>
        </div>
        {digest ? <p className="mt-6 font-mono text-xs text-glitch-muted">{t("pageErrors.reference", { id: digest })}</p> : null}
      </div>
    </div>
  );
}
