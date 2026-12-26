"use client";

import Link from "next/link";
import { useEffect, useState } from "react";
import { Headphones, Layers, Repeat2, Shuffle, Timer } from "lucide-react";
import { toast } from "sonner";

import { GlintComposer, type ComposerPreset } from "@/components/glints/glint-composer";
import { Button, buttonVariants } from "@/components/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import { useShell } from "@/hooks/bff/use-shell";
import { useCollectionAction, useMyCollections } from "@/hooks/glints/use-glints";
import { useT } from "@/i18n/provider";
import { BffError } from "@/lib/bff/client";
import type { Collection, Glint, GlintRefs } from "@/lib/glints/types";
import { cn } from "@/lib/utils";

/**
 * The Glint this one relays, as the viewer may see it. Publishing embeds the
 * parent only when the viewer can read it; otherwise it says "unavailable"
 * and nothing else (no author, no caption, no count).
 */
export function RelayRef({ g, refs, renderMedia }: { g: Glint; refs: GlintRefs; renderMedia?: (parent: Glint) => React.ReactNode }) {
  const t = useT();
  if (!g.parent_glint_id) return null;
  if (!g.parent || g.parent_unavailable) {
    return (
      <p className="flex items-center gap-1.5 rounded-lg border border-dashed border-glitch-border px-3 py-2 text-xs text-glitch-muted">
        <Repeat2 className="size-3.5" aria-hidden /> {t("glints.relay.unavailable")}
      </p>
    );
  }
  const p = g.parent;
  const name = refs.profiles[p.author_user_id]?.displayName ?? t("glints.card.unknownAuthor");
  const remix = g.relay_kind === "REMIX";
  return (
    <div className="space-y-2 rounded-xl border border-glitch-border bg-glitch-surface-2/40 p-3">
      <Link href={`/app/glints/${p.id}`} className="flex items-center gap-1.5 text-xs text-glitch-muted hover:text-glitch-text">
        {remix ? <Shuffle className="size-3.5" aria-hidden /> : <Repeat2 className="size-3.5" aria-hidden />}
        {remix ? t("glints.relay.remixOf", { name }) : t("glints.relay.relayTo", { name })}
        <span className="sr-only">{t("glints.relay.viewOriginal")}</span>
      </Link>
      {p.title || p.caption ? <p className="line-clamp-2 text-sm text-glitch-text">{p.title || p.caption}</p> : null}
      {remix && renderMedia ? renderMedia(p) : null}
    </div>
  );
}

/** Drop-In: a button to the voice room; Community still decides at the door. */
export function DropIn({ g, refs }: { g: Glint; refs: GlintRefs }) {
  const t = useT();
  const community = g.community_id ? refs.communities[g.community_id] : undefined;
  if (!g.cta || g.cta.type !== "VOICE_CHANNEL" || !community || g.state !== "PUBLISHED") return null;
  return (
    <Link
      href={`/app/communities/${community.slug}/channels/${g.cta.target_id}`}
      className={cn(buttonVariants({ variant: "outline", size: "sm" }), "gap-1.5")}
    >
      <Headphones aria-hidden /> {t("glints.cta.joinRoom")}
    </Link>
  );
}

/** Signal: time left before it disappears. */
export function SignalBadge({ g }: { g: Glint }) {
  const t = useT();
  const [now, setNow] = useState(() => Date.now());
  useEffect(() => {
    if (!g.expires_at) return;
    const id = window.setInterval(() => setNow(Date.now()), 60_000);
    return () => window.clearInterval(id);
  }, [g.expires_at]);
  if (!g.expires_at) return null;
  const hours = Math.floor((new Date(g.expires_at).getTime() - now) / 3_600_000);
  return (
    <span className="inline-flex items-center gap-0.5 rounded-full bg-glitch-accent/10 px-2 py-0.5 text-[11px] text-glitch-accent">
      <Timer className="size-3" aria-hidden />
      {t("glints.signal.label")} · {hours >= 1 ? t("glints.signal.left", { count: hours }) : t("glints.signal.leftSoon")}
    </span>
  );
}

/** Relay / Remix: opens a personal composer linked to g (the server re-checks the author's grants). */
export function RelayButton({ g, refs, compact = false }: { g: Glint; refs: GlintRefs; compact?: boolean }) {
  const t = useT();
  const me = useShell().data?.me;
  const [preset, setPreset] = useState<ComposerPreset | null>(null);
  const mine = me?.id === g.author_user_id;
  if (g.state !== "PUBLISHED" || !(mine || g.allow_relay)) return null;
  const authorName = refs.profiles[g.author_user_id]?.displayName ?? t("glints.card.unknownAuthor");
  const open = (kind: "RELAY" | "REMIX") => setPreset({ origin: "PERSONAL", parent: { id: g.id, kind, authorName } });
  const canRemix = mine || g.allow_remix;
  const trigger = (
    <Button variant="ghost" size={compact ? "icon" : "sm"} aria-label={t("glints.relay.action")} onClick={canRemix ? undefined : () => open("RELAY")}>
      <Repeat2 aria-hidden />
      {compact ? null : <span>{t("glints.relay.action")}</span>}
    </Button>
  );
  return (
    <>
      {canRemix ? (
        <DropdownMenu>
          <DropdownMenuTrigger render={trigger} />
          <DropdownMenuContent align="start">
            <DropdownMenuItem onClick={() => open("RELAY")}>
              <Repeat2 aria-hidden /> {t("glints.relay.action")}
            </DropdownMenuItem>
            <DropdownMenuItem onClick={() => open("REMIX")}>
              <Shuffle aria-hidden /> {t("glints.relay.remix")}
            </DropdownMenuItem>
          </DropdownMenuContent>
        </DropdownMenu>
      ) : (
        trigger
      )}
      {preset ? <GlintComposer open onOpenChange={(o) => !o && setPreset(null)} preset={preset} /> : null}
    </>
  );
}

/** Adds one of the viewer's own published Glints to a Collab or Trail they own or contribute to. */
export function AddToCollectionDialog({ glintId, open, onOpenChange }: { glintId: string; open: boolean; onOpenChange: (o: boolean) => void }) {
  const t = useT();
  const q = useMyCollections(open);
  const act = useCollectionAction();
  const targets: Collection[] = [...(q.data?.owned ?? []), ...(q.data?.joined ?? []).filter((c) => c.kind === "COLLAB")];
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="sm:max-w-md">
        <DialogHeader>
          <DialogTitle>{t("glints.collections.addTo")}</DialogTitle>
          <DialogDescription>{t("glints.collections.subtitle")}</DialogDescription>
        </DialogHeader>
        {q.isLoading ? (
          <p className="text-sm text-glitch-muted">…</p>
        ) : targets.length === 0 ? (
          <div className="space-y-2 text-sm text-glitch-muted">
            <p>{t("glints.collections.empty")}</p>
            <Link href="/app/glints/collections" className={buttonVariants({ size: "sm", variant: "outline" })}>
              {t("glints.collections.create")}
            </Link>
          </div>
        ) : (
          <ul className="space-y-1.5">
            {targets.map((c) => (
              <li key={c.id}>
                <button
                  type="button"
                  disabled={act.isPending}
                  onClick={() =>
                    act.mutate(
                      { method: "POST", path: `/${c.id}/items`, body: { glint_id: glintId } },
                      {
                        onSuccess: () => {
                          toast.success(t("glints.collections.added"));
                          onOpenChange(false);
                        },
                        onError: (err) =>
                          toast.error(err instanceof BffError && err.code === "limit_reached" ? t("glints.card.limit") : t("glints.collections.addFailed")),
                      },
                    )
                  }
                  className="flex w-full items-center gap-2 rounded-lg border border-glitch-border px-3 py-2 text-left text-sm text-glitch-text outline-none hover:border-glitch-accent/60 focus-visible:ring-2 focus-visible:ring-glitch-accent"
                >
                  <Layers className="size-4 text-glitch-accent" aria-hidden />
                  <span className="min-w-0 flex-1 truncate">{c.title}</span>
                  <span className="text-xs text-glitch-muted">{t(`glints.collections.${c.kind}`)}</span>
                </button>
              </li>
            ))}
          </ul>
        )}
      </DialogContent>
    </Dialog>
  );
}
