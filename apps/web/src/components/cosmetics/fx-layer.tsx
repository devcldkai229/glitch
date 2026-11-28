"use client";

import { useQuery } from "@tanstack/react-query";
import { useSession } from "next-auth/react";
import { useCallback, useEffect, useState } from "react";
import { createPortal } from "react-dom";

import { UserAvatar } from "@/components/common/user-avatar";
import { Sprite, useSheet } from "@/components/cosmetics/sprite";
import { cosmeticsKeys, useCosmeticPrefs } from "@/hooks/cosmetics/use-cosmetics";
import { useT } from "@/i18n/provider";
import { bffFetch } from "@/lib/bff/client";
import { memberById } from "@/lib/community/workspace-selectors";
import { pixelScale } from "@/lib/cosmetics/sprite-math";
import { rememberMyLoadout, useFxStore } from "@/lib/cosmetics/triggers";
import type { Loadout, Trigger } from "@/lib/cosmetics/types";
import { useCommunityWorkspaceStore } from "@/stores/community-workspace-store";

/** Keeps the viewer's own loadout available to the trigger helpers. */
function MyLoadoutBridge() {
  const { status } = useSession();
  const q = useQuery({
    queryKey: cosmeticsKeys.mine,
    queryFn: ({ signal }) => bffFetch<Loadout>("/api/gw/cosmetics/v1/me/loadout", { signal }),
    enabled: status === "authenticated",
    staleTime: 60_000,
    retry: false,
  });
  useEffect(() => rememberMyLoadout(q.data), [q.data]);
  return null;
}

function useMember(communityId: string, userId: string) {
  return useCommunityWorkspaceStore((s) => {
    const b = s.bundles[communityId];
    return b ? memberById(b, userId) : undefined;
  });
}

/** Entrance: a short banner at the top of the screen with the burst over the avatar. */
function Entrance({ t }: { t: Trigger }) {
  const onDone = useCallback(() => useFxStore.getState().done(t.trigger_id), [t.trigger_id]);
  const tr = useT();
  const member = useMember(t.community_id, t.user_id);
  const sheet = useSheet(t.render.asset);
  const [gone, setGone] = useState(false);
  useEffect(() => {
    const id = window.setTimeout(() => setGone(true), 4200);
    return () => window.clearTimeout(id);
  }, []);
  useEffect(() => {
    if (gone) onDone();
  }, [gone, onDone]);
  const name = member?.displayName ?? tr("cosmetics.fx.someone");
  const colors = t.render.colors ?? ["#818cf8", "#22d3ee"];
  return (
    <div
      role="status"
      className="pointer-events-none fixed top-16 left-1/2 z-[70] -translate-x-1/2 motion-safe:animate-in motion-safe:fade-in motion-safe:slide-in-from-top-4"
    >
      <div
        className="relative flex items-center gap-3 overflow-visible rounded-2xl py-2.5 pr-5 pl-3 shadow-2xl ring-1 ring-white/15 backdrop-blur"
        style={{ background: `linear-gradient(120deg, color-mix(in oklab, ${colors[0]} 35%, #0b0d10), color-mix(in oklab, ${colors[1] ?? colors[0]} 25%, #0b0d10))` }}
      >
        <span className="relative grid size-11 place-items-center">
          {sheet ? (
            <span className="absolute top-1/2 left-1/2 z-10 -translate-x-1/2 -translate-y-1/2">
              <Sprite asset={t.render.asset} mode="once" scale={pixelScale(sheet, 132)} />
            </span>
          ) : null}
          <UserAvatar name={name} dicebearSeed={member?.avatarSeed} size="md" />
        </span>
        <span className="text-sm text-white">
          <span className="font-semibold">{name}</span> {tr("cosmetics.fx.arrived")}
        </span>
      </div>
    </div>
  );
}

/** First message: a one-shot burst anchored on the message's avatar. */
function FirstMessage({ t }: { t: Trigger }) {
  const onDone = useCallback(() => useFxStore.getState().done(t.trigger_id), [t.trigger_id]);
  const sheet = useSheet(t.render.asset);
  const [rect, setRect] = useState<DOMRect | null>(null);
  useEffect(() => {
    let tries = 0;
    let timer = 0;
    const find = () => {
      const el = document.getElementById(`msg-${t.message_id}`);
      if (el) {
        const r = el.getBoundingClientRect();
        if (r.bottom > 0 && r.top < window.innerHeight) setRect(r);
        else onDone();
        return;
      }
      if (++tries > 20) onDone();
      else timer = window.setTimeout(find, 100);
    };
    find();
    return () => window.clearTimeout(timer);
  }, [t.message_id, onDone]);
  if (!rect || !sheet) return null;
  return createPortal(
    <span
      className="pointer-events-none fixed z-[70]"
      style={{ left: rect.left + 36, top: rect.top + 22, transform: "translate(-50%, -50%)" }}
      aria-hidden
    >
      <Sprite asset={t.render.asset} mode="once" scale={pixelScale(sheet, 150)} onDone={onDone} />
    </span>,
    document.body,
  );
}

/** Global layer: the viewer's own loadout bridge plus incoming effect triggers. */
export function CosmeticsFx() {
  const active = useFxStore((s) => s.active);
  const prefs = useCosmeticPrefs();
  return (
    <>
      <MyLoadoutBridge />
      {prefs.playEffects
        ? active.map((t) =>
            t.kind === "entrance" ? (
              <Entrance key={t.trigger_id} t={t} />
            ) : (
              <FirstMessage key={t.trigger_id} t={t} />
            ),
          )
        : null}
    </>
  );
}
