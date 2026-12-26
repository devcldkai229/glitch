"use client";

import Link from "next/link";
import { AudioLines, BarChart3, Clapperboard, Play } from "lucide-react";

import { Section, SectionHeader, SectionSkeleton, Shelf } from "@/components/discovery/primitives";
import { ErrorState } from "@/components/common/states";
import { useGlintList } from "@/hooks/glints/use-glints";
import { useT } from "@/i18n/provider";
import type { Glint, GlintRefs } from "@/lib/glints/types";

function Tile({ g, refs }: { g: Glint; refs: GlintRefs }) {
  const t = useT();
  const cover = g.media.find((m) => m.kind !== "AUDIO") ?? null;
  const src = cover ? cover.poster_url || cover.urls.thumb || cover.urls.display : "";
  const author = refs.profiles[g.author_user_id]?.displayName ?? t("glints.card.unknownAuthor");
  const where = g.community_id ? refs.communities[g.community_id]?.name : undefined;
  const text = g.title || g.caption;
  return (
    <Link
      href={`/app/glints/${g.id}`}
      className="group flex h-72 flex-col overflow-hidden rounded-2xl bg-glitch-surface ring-1 ring-glitch-border/60 outline-none transition hover:ring-glitch-accent/60 focus-visible:ring-2 focus-visible:ring-glitch-accent"
    >
      <div className="relative min-h-0 flex-1 bg-glitch-surface-2">
        {src ? (
          // eslint-disable-next-line @next/next/no-img-element -- signed, short-lived URL
          <img src={src} alt={cover?.alt_text ?? ""} loading="lazy" className="size-full object-cover" />
        ) : (
          <p className="line-clamp-6 p-4 text-sm whitespace-pre-line text-glitch-text">{text}</p>
        )}
        {g.format === "VIDEO" || g.format === "AUDIO" || g.format === "POLL" ? (
          <span className="absolute top-2 right-2 rounded-full bg-glitch-bg/80 p-1.5 text-glitch-text" aria-hidden>
            {g.format === "VIDEO" ? <Play className="size-3.5" /> : g.format === "AUDIO" ? <AudioLines className="size-3.5" /> : <BarChart3 className="size-3.5" />}
          </span>
        ) : null}
      </div>
      <div className="space-y-0.5 p-3">
        {src && text ? <p className="line-clamp-1 text-sm font-medium text-glitch-text">{text}</p> : null}
        <p className="line-clamp-1 text-xs text-glitch-muted">{where ? `${author} · ${where}` : author}</p>
      </div>
    </Link>
  );
}

/** Home / Discover shelf: the first Flow page as tiles, linking into the Flow. Hidden when empty. */
export function GlintShelf({ id }: { id: string }) {
  const t = useT();
  const q = useGlintList("flow", { limit: 10, mode: "trending" });
  const page = q.data?.pages[0];
  if (q.isPending) return <SectionSkeleton tall />;
  if (q.isError)
    return (
      <Section id={id}>
        <SectionHeader id={id} icon={Clapperboard} title={t("glints.shelf.title")} />
        <ErrorState compact onRetry={() => void q.refetch()} />
      </Section>
    );
  if (!page || page.items.length === 0) return null;
  return (
    <Section id={id}>
      <SectionHeader id={id} icon={Clapperboard} title={t("glints.shelf.title")} subtitle={t("glints.shelf.subtitle")} href="/app/glints" />
      <Shelf label={t("glints.shelf.title")} itemClass="w-[60vw] sm:w-56">
        {page.items.map((g) => (
          <Tile key={g.id} g={g} refs={page} />
        ))}
      </Shelf>
    </Section>
  );
}
