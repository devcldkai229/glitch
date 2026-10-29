"use client";

import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { useFeedUiStore } from "@/stores/feed-ui-store";

export function MediaLightbox() {
  const lightbox = useFeedUiStore((s) => s.lightbox);
  const setLightbox = useFeedUiStore((s) => s.setLightbox);

  return (
    <Dialog
      open={Boolean(lightbox)}
      onOpenChange={(open) => {
        if (!open) setLightbox(null);
      }}
    >
      <DialogContent
        className="max-w-[min(96vw,900px)] overflow-hidden border-0 bg-black/90 p-2 sm:p-3"
        showCloseButton
      >
        <DialogHeader className="sr-only">
          <DialogTitle>Media</DialogTitle>
          <DialogDescription>
            {lightbox?.alt ?? "Enlarged sample image"}
          </DialogDescription>
        </DialogHeader>
        {lightbox ? (
          // eslint-disable-next-line @next/next/no-img-element
          <img
            src={lightbox.src}
            alt={lightbox.alt}
            className="max-h-[80vh] w-full rounded-lg object-contain"
          />
        ) : null}
      </DialogContent>
    </Dialog>
  );
}
