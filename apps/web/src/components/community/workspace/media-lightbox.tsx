"use client";

import Image from "next/image";
import { useEffect } from "react";
import { X } from "lucide-react";

import { useCommunityWorkspaceStore } from "@/stores/community-workspace-store";
import { useT } from "@/i18n/provider";

export function MediaLightbox() {
  const t = useT();
  const src = useCommunityWorkspaceStore((s) => s.lightboxSrc);
  const setSrc = useCommunityWorkspaceStore((s) => s.setLightboxSrc);

  useEffect(() => {
    if (!src) return;
    function onKey(e: KeyboardEvent) {
      if (e.key === "Escape") setSrc(null);
    }
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [src, setSrc]);

  if (!src) return null;

  return (
    <button
      type="button"
      className="fixed inset-0 z-[60] flex items-center justify-center bg-black/85 p-4 motion-safe:animate-in motion-safe:fade-in-0"
      onClick={() => setSrc(null)}
      aria-label={t("workspace.closeImage")}
    >
      <span
        className="absolute right-4 top-4 rounded-lg border border-white/20 bg-black/40 p-2 text-white"
        aria-hidden
      >
        <X className="size-5" />
      </span>
      <span
        className="relative h-[min(80vh,720px)] w-full max-w-4xl"
        onClick={(e) => e.stopPropagation()}
      >
        <Image
          src={src}
          alt=""
          fill
          className="object-contain"
          sizes="100vw"
          priority
        />
      </span>
    </button>
  );
}
