"use client";

import { useState } from "react";
import { RotateCcw } from "lucide-react";

import { UserAvatar } from "@/components/common/user-avatar";
import { ItemPreview, type Me } from "@/components/cosmetics/item-preview";
import { Sprite, useSheet } from "@/components/cosmetics/sprite";
import { buttonVariants } from "@/components/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { useT } from "@/i18n/provider";
import { pixelScale } from "@/lib/cosmetics/sprite-math";
import type { Bilingual, CatalogCollection, CatalogItem } from "@/lib/cosmetics/types";
import { previewTrigger } from "@/lib/cosmetics/triggers";
import { cn } from "@/lib/utils";

/** The one-shot burst, drawn over (in front of) the avatar it sits on. */
function Shot({ asset, target }: { asset: string; target: number }) {
  const sheet = useSheet(asset);
  if (!sheet) return null;
  return (
    <span className="pointer-events-none absolute top-1/2 left-1/2 z-20 -translate-x-1/2 -translate-y-1/2" aria-hidden>
      <Sprite asset={asset} mode="once" scale={pixelScale(sheet, target)} />
    </span>
  );
}

/** How a one-shot effect looks where it really plays: the entrance banner or a chat message. */
function InContext({ item, me, n }: { item: CatalogItem; me: Me; n: number }) {
  const t = useT();
  const colors = item.render.colors ?? ["#818cf8", "#22d3ee"];
  if (item.slots[0] === "community.entrance") {
    return (
      <div
        className="relative mx-auto flex w-fit items-center gap-3 rounded-2xl py-2.5 pr-5 pl-3 ring-1 ring-white/15"
        style={{ background: `linear-gradient(120deg, color-mix(in oklab, ${colors[0]} 35%, #0b0d10), color-mix(in oklab, ${colors[1] ?? colors[0]} 25%, #0b0d10))` }}
      >
        <span className="relative grid size-11 place-items-center">
          <UserAvatar name={me.name} dicebearSeed={me.seed} size="md" />
          <Shot key={n} asset={item.render.asset} target={132} />
        </span>
        <span className="text-sm text-white">
          <span className="font-semibold">{me.name}</span> {t("cosmetics.fx.arrived")}
        </span>
      </div>
    );
  }
  return (
    <div className="flex gap-3 rounded-xl bg-glitch-bg/60 p-3">
      <span className="relative grid size-10 shrink-0 place-items-center">
        <UserAvatar name={me.name} dicebearSeed={me.seed} size="md" />
        <Shot key={n} asset={item.render.asset} target={150} />
      </span>
      <div className="min-w-0">
        <p className="text-sm font-semibold text-glitch-text">{me.name}</p>
        <p className="text-sm text-glitch-text/85">{t("cosmetics.studio.sampleMessage")}</p>
      </div>
    </div>
  );
}

/**
 * Large preview of one catalog item on the viewer's own avatar, opened by
 * clicking any item. Loops the artwork; one-shot effects also replay in the
 * place they really appear (entrance banner, chat message).
 */
export function EffectPreviewDialog({
  item,
  me,
  collection,
  name,
  onOpenChange,
}: {
  item: CatalogItem | null;
  me: Me;
  collection?: CatalogCollection;
  name: (b: Bilingual) => string;
  onOpenChange: (open: boolean) => void;
}) {
  const t = useT();
  const [n, setN] = useState(0);
  const oneShot = item?.slots[0] === "community.entrance" || item?.slots[0] === "message.first";
  const [a, b] = collection?.colors?.length ? collection.colors : ["#818cf8", "#22d3ee"];
  return (
    <Dialog open={item !== null} onOpenChange={onOpenChange}>
      <DialogContent className="max-w-lg overflow-hidden p-0 sm:max-w-lg">
        {item ? (
          <>
            <div
              className="relative h-80 overflow-hidden"
              style={{
                background: `radial-gradient(120% 90% at 20% 0%, color-mix(in oklab, ${a} 34%, transparent), transparent 60%), radial-gradient(90% 80% at 100% 100%, color-mix(in oklab, ${b ?? a} 22%, transparent), transparent 60%), var(--glitch-surface)`,
              }}
            >
              {/* Integer 2x zoom keeps the pixel art crisp (sprites render pixelated). */}
              <div className="absolute inset-0 grid scale-200 place-items-center">
                <div className="h-40 w-64">
                  <ItemPreview key={n} item={item} me={me} playing compact />
                </div>
              </div>
            </div>
            <div className="space-y-4 p-5">
              <DialogHeader>
                <DialogTitle className="font-display text-xl">{name(item.name)}</DialogTitle>
                <DialogDescription>
                  {t(`cosmetics.slot.${item.slots[0]}`)} · {t(`cosmetics.rarity.${item.rarity}`)}
                  {collection ? ` · ${name(collection.name)}` : ""}
                  {item.render.cinematic ? ` · ${t("cosmetics.premiumBadge")}` : ""}
                </DialogDescription>
              </DialogHeader>
              {oneShot ? <InContext item={item} me={me} n={n} /> : null}
              <button
                type="button"
                onClick={() => {
                  setN((x) => x + 1);
                  // Premium entrances (GL-ADR-036) replay their real full-screen intro.
                  if (item.render.cinematic || item.render.shake) {
                    previewTrigger({ kind: "entrance", user_id: me.id, community_id: "preview", render: item.render, preview_name: me.name, preview_seed: me.seed });
                  }
                }}
                className={cn(buttonVariants({ size: "sm", variant: "outline" }), "gap-1.5")}
              >
                <RotateCcw className="size-3.5" aria-hidden /> {t("cosmetics.replay")}
              </button>
            </div>
          </>
        ) : null}
      </DialogContent>
    </Dialog>
  );
}
