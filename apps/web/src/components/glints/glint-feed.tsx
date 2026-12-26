"use client";

import { useState } from "react";
import { Sparkles } from "lucide-react";

import { CommentsSheet } from "@/components/glints/comments-sheet";
import { GlintCard, type CardManage } from "@/components/glints/glint-card";
import { ComposerButton, type ComposerPreset } from "@/components/glints/glint-composer";
import { CardsSkeleton, EmptyState, ErrorState } from "@/components/common/states";
import { Button } from "@/components/ui/button";
import { useGlintList, type GlintSurface } from "@/hooks/glints/use-glints";
import { useT } from "@/i18n/provider";
import { BffError } from "@/lib/bff/client";
import type { Glint, GlintRefs } from "@/lib/glints/types";

function mergeRefs(pages: GlintRefs[]): GlintRefs {
  return {
    profiles: Object.assign({}, ...pages.map((p) => p.profiles)),
    communities: Object.assign({}, ...pages.map((p) => p.communities)),
    channels: Object.assign({}, ...pages.map((p) => p.channels)),
  };
}

/**
 * One Glint list surface with its pinned row, infinite paging, loading /
 * empty / error states and the comments sheet. Publishing decided what the
 * viewer may see; this only renders it.
 */
export function GlintFeed({
  surface,
  empty,
  composer,
  manage,
  limit,
}: {
  surface: GlintSurface | null;
  empty: { title: string; body: string };
  /** Shows "New Glint" (header + empty state) for this destination. */
  composer?: ComposerPreset;
  manage?: CardManage;
  limit?: number;
}) {
  const t = useT();
  const q = useGlintList(surface, { limit });
  const [comments, setComments] = useState<Glint | null>(null);
  const pages = q.data?.pages ?? [];
  const refs = mergeRefs(pages);
  const pinned = pages[0]?.pinned ?? [];
  const pinnedIds = new Set(pinned.map((g) => g.id));
  const items = pages.flatMap((p) => p.items).filter((g) => !pinnedIds.has(g.id));

  return (
    <section className="space-y-4" aria-busy={q.isLoading}>
      {composer ? (
        <div className="flex justify-end">
          <ComposerButton preset={composer} />
        </div>
      ) : null}
      {q.isLoading ? (
        <CardsSkeleton count={3} />
      ) : q.isError ? (
        q.error instanceof BffError && q.error.status === 404 ? (
          <EmptyState icon={Sparkles} title={t("glints.notFound")} description={t("glints.notFoundBody")} />
        ) : (
          <ErrorState onRetry={() => void q.refetch()} />
        )
      ) : pinned.length + items.length === 0 ? (
        <EmptyState
          icon={Sparkles}
          title={empty.title}
          description={empty.body}
          action={composer ? <ComposerButton preset={composer} label={t("glints.empty.action")} /> : undefined}
        />
      ) : (
        <ul className="space-y-4">
          {[...pinned, ...items].map((g) => (
            <li key={g.id}>
              <GlintCard g={g} refs={refs} manage={manage} onComments={setComments} />
            </li>
          ))}
        </ul>
      )}
      {q.hasNextPage ? (
        <Button variant="outline" className="w-full" onClick={() => void q.fetchNextPage()} disabled={q.isFetchingNextPage}>
          {t("glints.loadMore")}
        </Button>
      ) : null}
      <CommentsSheet glint={comments} onClose={() => setComments(null)} />
    </section>
  );
}
