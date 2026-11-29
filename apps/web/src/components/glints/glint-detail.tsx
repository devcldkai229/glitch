"use client";

import { useState } from "react";
import { Sparkles } from "lucide-react";

import { CommentsSheet } from "@/components/glints/comments-sheet";
import { GlintCard } from "@/components/glints/glint-card";
import { CardsSkeleton, EmptyState, ErrorState } from "@/components/common/states";
import { useGlint } from "@/hooks/glints/use-glints";
import { useT } from "@/i18n/provider";
import { BffError } from "@/lib/bff/client";
import type { Glint } from "@/lib/glints/types";

/** A shared Glint link: Publishing checks the viewer again; 404 never says why. */
export function GlintDetail({ id }: { id: string }) {
  const t = useT();
  const q = useGlint(id);
  const [comments, setComments] = useState<Glint | null>(null);
  return (
    <div className="mx-auto w-full max-w-2xl px-4 py-6">
      {q.isLoading ? (
        <CardsSkeleton count={1} />
      ) : q.isError ? (
        q.error instanceof BffError && q.error.status === 404 ? (
          <EmptyState icon={Sparkles} title={t("glints.notFound")} description={t("glints.notFoundBody")} />
        ) : (
          <ErrorState onRetry={() => void q.refetch()} />
        )
      ) : q.data ? (
        <GlintCard g={q.data.glint} refs={q.data} onComments={setComments} />
      ) : null}
      <CommentsSheet glint={comments} onClose={() => setComments(null)} />
    </div>
  );
}
