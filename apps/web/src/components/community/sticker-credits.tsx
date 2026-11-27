"use client";

import { AppShell } from "@/components/app-shell/app-shell";
import { ErrorState, ListSkeleton } from "@/components/common/states";
import { useFormat, useLocale, useT } from "@/i18n/provider";
import { stickerSrc, useStickerPacks } from "@/lib/stickers/stickers";

/** Attribution for every sticker pack, read from the live catalog (one row per pack). */
export function StickerCredits() {
  const t = useT();
  const fmt = useFormat();
  const locale = useLocale();
  const q = useStickerPacks(true);
  return (
    <AppShell title={t("stickers.legalTitle")}>
      <div className="mx-auto w-full max-w-3xl px-4 py-8 sm:px-6">
        <h1 className="font-display text-2xl font-semibold text-glitch-text">{t("stickers.legalTitle")}</h1>
        <p className="mt-2 text-sm leading-relaxed text-glitch-muted">{t("stickers.legalIntro")}</p>
        {q.isLoading ? (
          <div className="mt-6">
            <ListSkeleton rows={6} />
          </div>
        ) : q.isError ? (
          <ErrorState title={t("common.somethingWrong")} onRetry={() => void q.refetch()} />
        ) : (
          <ul className="mt-6 divide-y divide-glitch-border/60 rounded-2xl bg-glitch-surface/50 ring-1 ring-glitch-border/70">
            {(q.data?.items ?? []).map((p) => (
              <li key={p.id} className="flex gap-4 p-4">
                {p.tray_sticker_id ? (
                  // eslint-disable-next-line @next/next/no-img-element
                  <img src={stickerSrc(p.tray_sticker_id, true)} alt="" className="size-12 shrink-0 object-contain" loading="lazy" />
                ) : null}
                <div className="min-w-0 text-sm">
                  <p className="font-semibold text-glitch-text">
                    {locale === "vi" ? p.name_vi : p.name}{" "}
                    <span className="font-normal text-glitch-muted">· {t("stickers.legalCount", { n: fmt.number(p.sticker_count) })}</span>
                  </p>
                  <p className="mt-1 text-glitch-text/85">{p.attribution}</p>
                  <p className="mt-1 text-glitch-muted">
                    {t("stickers.legalLicense")}: {t(`stickers.licenses.${p.license}`)}
                  </p>
                  <a
                    href={p.source_url}
                    target="_blank"
                    rel="noopener noreferrer"
                    className="mt-1 inline-block break-all text-glitch-accent underline-offset-2 hover:underline"
                  >
                    {t("stickers.legalSource")}: {p.source_url}
                  </a>
                </div>
              </li>
            ))}
          </ul>
        )}
      </div>
    </AppShell>
  );
}
