"use client";

import Link from "next/link";
import { LayoutGrid } from "lucide-react";

import { buttonVariants } from "@/components/ui/button";
import { cn } from "@/lib/utils";
import { useCommunityPreviewStore } from "@/stores/community-preview-store";

export function WorkspacePlaceholder({ idOrSlug }: { idOrSlug: string }) {
  const getBySlug = useCommunityPreviewStore((s) => s.getBySlug);
  const getById = useCommunityPreviewStore((s) => s.getById);
  const community = getBySlug(idOrSlug) ?? getById(idOrSlug);
  if (!community) {
    return (
      <div className="mx-auto flex min-h-[50vh] max-w-md flex-col items-center justify-center px-4 text-center">
        <h1 className="font-display text-xl font-semibold text-glitch-text">
          Workspace not found
        </h1>
        <Link
          href="/app/discover/communities"
          className="mt-4 text-sm text-glitch-accent hover:underline"
        >
          Back to Discover
        </Link>
      </div>
    );
  }

  return (
    <div className="mx-auto flex min-h-[60vh] max-w-lg flex-col items-center justify-center px-4 text-center">
      <LayoutGrid className="mb-4 size-10 text-glitch-accent" aria-hidden />
      <h1 className="font-display text-2xl font-semibold text-glitch-text">
        {community.name} workspace
      </h1>
      <p className="mt-3 text-sm text-glitch-muted">
        Channel navigation and messaging arrive in Community Experience 02. This placeholder keeps
        navigation coherent without inventing a backend destination.
      </p>
      <div className="mt-6 flex flex-wrap justify-center gap-2">
        <Link
          href={`/app/communities/${community.slug}`}
          className={cn(buttonVariants({ variant: "outline" }), "border-glitch-border")}
        >
          Community preview
        </Link>
        <Link
          href="/app/discover/communities"
          className={cn(
            buttonVariants(),
            "bg-glitch-accent text-glitch-bg hover:bg-glitch-accent/90",
          )}
        >
          Back to Discover
        </Link>
      </div>
    </div>
  );
}
