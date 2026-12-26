"use client";

import { useQuery } from "@tanstack/react-query";
import { useAppSession } from "@/hooks/use-app-session";
import { useCallback, useEffect, useLayoutEffect, useRef, useState } from "react";
import { createPortal } from "react-dom";

import { UserAvatar } from "@/components/common/user-avatar";
import { Cinematic, useShakeOnce } from "@/components/cosmetics/cinematic";
import { Sprite, useSheet } from "@/components/cosmetics/sprite";
import { cosmeticsKeys, useCosmeticPrefs } from "@/hooks/cosmetics/use-cosmetics";
import { useT } from "@/i18n/provider";
import { bffFetch } from "@/lib/bff/client";
import { memberById } from "@/lib/community/workspace-selectors";
import { pivotTranslate, pixelScale, placement, revealDelays, rotateCss, totalMs } from "@/lib/cosmetics/sprite-math";
import { rememberMyLoadout, useFxStore } from "@/lib/cosmetics/triggers";
import type { Loadout, Trigger } from "@/lib/cosmetics/types";
import { useShell } from "@/hooks/bff/use-shell";
import { cn } from "@/lib/utils";
import { useCommunityWorkspaceStore } from "@/stores/community-workspace-store";
import { useVoiceStore } from "@/stores/voice-store";

/** Keeps the viewer's own loadout available to the trigger helpers. */
function MyLoadoutBridge() {
  const { status } = useAppSession();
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

function useChannelName(communityId: string, channelId: string | undefined) {
  return useCommunityWorkspaceStore((s) => (channelId ? s.bundles[communityId]?.channels.find((c) => c.id === channelId)?.name : undefined));
}

/**
 * Who arrived and how: a voice join says which room; a LEGENDARY entrance
 * with `cinematic` gets the full-screen intro (GL-ADR-036), others the banner.
 */
function Arrival({ t, allowShake }: { t: Trigger; allowShake: boolean }) {
  const tr = useT();
  const member = useMember(t.community_id, t.user_id);
  // The workspace member page may not hold everyone (or yourself): fall back
  // to the voice roster profile, then to your own profile.
  const voiceProfile = useVoiceStore((s) => s.profiles[t.user_id]);
  const me = useShell().data?.me;
  const self = me?.id === t.user_id ? me : undefined;
  const channel = useChannelName(t.community_id, t.channel_id);
  const onDone = useCallback(() => useFxStore.getState().done(t.trigger_id), [t.trigger_id]);
  const name = t.preview_name ?? member?.displayName ?? voiceProfile?.displayName ?? self?.displayName ?? tr("cosmetics.fx.someone");
  const seed = t.preview_seed ?? member?.avatarSeed ?? voiceProfile?.avatarSeed ?? self?.avatarSeed;
  const line =
    t.kind === "voice_join"
      ? channel
        ? tr("cosmetics.fx.joinedVoiceIn", { channel })
        : tr("cosmetics.fx.joinedVoice")
      : tr("cosmetics.fx.arrived");
  return (
    <>
      {t.render.cinematic ? (
        <Cinematic render={t.render} name={name} avatarSeed={seed} line={line} allowShake={allowShake} onDone={onDone} />
      ) : (
        <Entrance t={t} name={name} seed={seed} line={line} allowShake={allowShake} onDone={onDone} />
      )}
      {t.kind === "voice_join" ? <TileBurst t={t} /> : null}
    </>
  );
}

/**
 * Voice join: the burst on the joiner's tile when the room is on screen,
 * sized to the tile and clipped to it, the impact point on the tile centre.
 */
function TileBurst({ t }: { t: Trigger }) {
  const sheet = useSheet(t.render.asset);
  const [rect, setRect] = useState<DOMRect | null>(null);
  useEffect(() => {
    let tries = 0;
    let timer = 0;
    const find = () => {
      const el = document.querySelector<HTMLElement>(`[data-voice-user="${CSS.escape(t.user_id)}"]`);
      if (el) setRect(el.getBoundingClientRect());
      else if (++tries < 15) timer = window.setTimeout(find, 150);
    };
    find();
    return () => window.clearTimeout(timer);
  }, [t.user_id]);
  if (!rect || !sheet) return null;
  const scale = pixelScale(sheet, Math.min(rect.height, rect.width) * 0.9 * (t.render.scale ?? 1));
  const at = placement(t.render.anchor, t.render.offset);
  return createPortal(
    <span
      className="pointer-events-none fixed z-[75] overflow-hidden rounded-xl"
      style={{ left: rect.left, top: rect.top, width: rect.width, height: rect.height }}
      aria-hidden
    >
      <span className="absolute" style={{ left: `${at.left}%`, top: `${at.top}%`, transform: pivotTranslate(sheet, scale) + rotateCss(t.render.rotate) }}>
        <Sprite asset={t.render.asset} mode="once" scale={scale} />
      </span>
    </span>,
    document.body,
  );
}

/** Entrance: a short banner at the top of the screen with the burst over the avatar. */
function Entrance({
  t,
  name,
  seed,
  line,
  allowShake,
  onDone,
}: {
  t: Trigger;
  name: string;
  seed?: string | null;
  line: string;
  allowShake: boolean;
  onDone: () => void;
}) {
  const sheet = useSheet(t.render.asset);
  useShakeOnce(t.render, allowShake, 150);
  const [gone, setGone] = useState(false);
  // Designer-chosen order (GL-ADR-036): effect first, avatar first, or together.
  const [fxOn, setFxOn] = useState(t.render.reveal !== "avatar_first");
  const [personOn, setPersonOn] = useState(t.render.reveal !== "effect_first");
  const effectMs = sheet ? totalMs(sheet) : 1000;
  useEffect(() => {
    const d = revealDelays(t.render.reveal, effectMs, t.render.reveal_ms);
    const a = window.setTimeout(() => setFxOn(true), d.effect);
    const b = window.setTimeout(() => setPersonOn(true), d.avatar);
    return () => {
      window.clearTimeout(a);
      window.clearTimeout(b);
    };
  }, [t.render.reveal, t.render.reveal_ms, effectMs]);
  useEffect(() => {
    const id = window.setTimeout(() => setGone(true), 4200);
    return () => window.clearTimeout(id);
  }, []);
  useEffect(() => {
    if (gone) onDone();
  }, [gone, onDone]);
  const colors = t.render.colors ?? ["#818cf8", "#22d3ee"];
  return (
    <div
      role="status"
      className="pointer-events-none fixed top-28 left-1/2 z-[70] -translate-x-1/2 motion-safe:animate-in motion-safe:fade-in motion-safe:slide-in-from-top-4"
    >
      <div
        className="relative flex items-center gap-3 overflow-visible rounded-2xl py-2.5 pr-5 pl-3 shadow-2xl ring-1 ring-white/15 backdrop-blur"
        style={{ background: `linear-gradient(120deg, color-mix(in oklab, ${colors[0]} 35%, #0b0d10), color-mix(in oklab, ${colors[1] ?? colors[0]} 25%, #0b0d10))` }}
      >
        <span className="relative grid size-11 place-items-center">
          {sheet && fxOn ? (
            <span
              className="absolute z-10"
              style={{
                left: `${placement(t.render.anchor, t.render.offset).left}%`,
                top: `${placement(t.render.anchor, t.render.offset).top}%`,
                transform: pivotTranslate(sheet, pixelScale(sheet, 112 * (t.render.scale ?? 1))) + rotateCss(t.render.rotate),
              }}
            >
              <Sprite asset={t.render.asset} mode="once" scale={pixelScale(sheet, 112 * (t.render.scale ?? 1))} />
            </span>
          ) : null}
          <span className={cn("transition-all duration-500", personOn ? "scale-100 opacity-100" : "scale-75 opacity-0")} data-testid="entrance-avatar">
            <UserAvatar name={name} dicebearSeed={seed} size="md" />
          </span>
        </span>
        <span className={cn("text-sm text-white transition-opacity duration-500", personOn ? "opacity-100" : "opacity-0")}>
          <span className="font-semibold">{name}</span> {line}
        </span>
      </div>
    </div>
  );
}

/** First message: a one-shot burst anchored on the message's avatar. */
function scrollParent(el: HTMLElement): HTMLElement | null {
  for (let p = el.parentElement; p; p = p.parentElement) {
    const o = getComputedStyle(p).overflowY;
    if ((o === "auto" || o === "scroll") && p.scrollHeight > p.clientHeight) return p;
  }
  return null;
}

function FirstMessage({ t }: { t: Trigger }) {
  const onDone = useCallback(() => useFxStore.getState().done(t.trigger_id), [t.trigger_id]);
  const sheet = useSheet(t.render.asset);
  const [target, setTarget] = useState<HTMLElement | null>(null);
  const boxRef = useRef<HTMLSpanElement | null>(null);
  useEffect(() => {
    let tries = 0;
    let timer = 0;
    const find = () => {
      const el = document.getElementById(`msg-${t.message_id}`);
      if (el) {
        const r = el.getBoundingClientRect();
        if (r.bottom > 0 && r.top < window.innerHeight) setTarget(el);
        else onDone();
        return;
      }
      if (++tries > 20) onDone();
      else timer = window.setTimeout(find, 100);
    };
    find();
    return () => window.clearTimeout(timer);
  }, [t.message_id, onDone]);
  // The list may still be scrolling to the new message: follow it every frame.
  useLayoutEffect(() => {
    if (!target) return;
    const listEl = scrollParent(target);
    let raf = 0;
    const follow = () => {
      const box = boxRef.current;
      if (box) {
        const r = target.getBoundingClientRect();
        // Centre on the start of the message text, kept inside the scrolling list
        // so the burst never sits on the composer or the header.
        const list = listEl?.getBoundingClientRect();
        const half = box.offsetHeight / 2;
        let y = r.top + r.height / 2;
        if (list) y = Math.min(Math.max(y, list.top + half), list.bottom - half);
        // Designer offset (GL-ADR-035): a fraction of the burst's own size.
        const [dx, dy] = t.render.offset ?? [0, 0];
        box.style.left = `${r.left + 72 + dx * box.offsetWidth}px`;
        box.style.top = `${y + dy * box.offsetHeight}px`;
      }
      raf = requestAnimationFrame(follow);
    };
    follow();
    return () => cancelAnimationFrame(raf);
  }, [target, sheet, t.render]);
  if (!target || !sheet) return null;
  return createPortal(
    <span
      ref={boxRef}
      className="pointer-events-none fixed z-[70]"
      style={{ transform: "translate(-50%, -50%)" }}
      aria-hidden
    >
      <Sprite asset={t.render.asset} mode="once" scale={pixelScale(sheet, 190 * (t.render.scale ?? 1))} onDone={onDone} />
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
            t.kind === "first_message" ? (
              <FirstMessage key={t.trigger_id} t={t} />
            ) : (
              <Arrival key={t.trigger_id} t={t} allowShake={prefs.allowShake} />
            ),
          )
        : null}
    </>
  );
}
