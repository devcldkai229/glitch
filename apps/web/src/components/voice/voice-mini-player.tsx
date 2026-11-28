"use client";

import { ArrowUpLeft, X } from "lucide-react";
import { usePathname, useRouter } from "next/navigation";
import { useEffect, useRef, useState } from "react";

import { useVideoEntry, VideoControls, VideoView } from "@/components/voice/video-tile";
import { useT } from "@/i18n/provider";
import { watchScreen } from "@/lib/voice/controller";
import { useVoiceStore } from "@/stores/voice-store";

const POS_KEY = "glitch.voice.miniplayer.v1";
const W = 320;
const H = 180;

type Pos = { x: number; y: number };

function loadPos(): Pos | null {
  try {
    const v = JSON.parse(window.localStorage.getItem(POS_KEY) ?? "null") as Pos | null;
    return v && Number.isFinite(v.x) && Number.isFinite(v.y) ? v : null;
  } catch {
    return null;
  }
}

function clamp(p: Pos): Pos {
  const maxX = Math.max(8, window.innerWidth - W - 8);
  const maxY = Math.max(8, window.innerHeight - H - 8);
  return { x: Math.min(Math.max(8, p.x), maxX), y: Math.min(Math.max(8, p.y), maxY) };
}

/**
 * Floating in-app player for the screen share being watched, shown while the
 * user is on any page other than that voice channel (design Rev3 §3: dock /
 * mini-player; native PiP from its controls). Rendered by AppShell: the track
 * lives in the voice controller, so a page change only re-attaches the
 * element. Drag by the video; the position is remembered on this device.
 */
export function VoiceMiniPlayer() {
  const t = useT();
  const router = useRouter();
  const pathname = usePathname();
  const watching = useVoiceStore((s) => s.watching);
  const target = useVoiceStore((s) => s.target);
  const name = useVoiceStore((s) => (s.watching ? s.profiles[s.watching]?.displayName : undefined));
  const entry = useVideoEntry(watching ?? "", "screen");
  const [pos, setPos] = useState<Pos | null>(null);
  const [video, setVideo] = useState<HTMLVideoElement | null>(null);
  const [box, setBox] = useState<HTMLElement | null>(null);
  const drag = useRef<{ dx: number; dy: number } | null>(null);

  const href = target ? `/app/communities/${target.communitySlug}/channels/${target.channelId}` : null;
  const onChannelPage = href !== null && pathname === href;
  const visible = Boolean(watching && entry && target && !onChannelPage);

  useEffect(() => {
    if (!visible || pos) return;
    const saved = loadPos();
    // First show: bottom-right above the dock (state set from a frame callback, not the effect body).
    const id = window.requestAnimationFrame(() =>
      setPos(clamp(saved ?? { x: window.innerWidth - W - 24, y: window.innerHeight - H - 96 })),
    );
    return () => window.cancelAnimationFrame(id);
  }, [visible, pos]);

  if (!visible || !entry || !pos || !href) return null;

  const onPointerDown = (e: React.PointerEvent<HTMLDivElement>) => {
    if ((e.target as HTMLElement).closest("button")) return;
    drag.current = { dx: e.clientX - pos.x, dy: e.clientY - pos.y };
    e.currentTarget.setPointerCapture(e.pointerId);
  };
  const onPointerMove = (e: React.PointerEvent<HTMLDivElement>) => {
    if (!drag.current) return;
    setPos(clamp({ x: e.clientX - drag.current.dx, y: e.clientY - drag.current.dy }));
  };
  const onPointerUp = () => {
    if (!drag.current) return;
    drag.current = null;
    try {
      window.localStorage.setItem(POS_KEY, JSON.stringify(pos));
    } catch {
      /* position is a convenience */
    }
  };

  return (
    <div
      ref={setBox}
      role="region"
      aria-label={t("voice.video.miniPlayer", { name: name ?? "…" })}
      className="group fixed z-50 cursor-grab touch-none overflow-hidden rounded-xl border border-glitch-border bg-black shadow-2xl active:cursor-grabbing"
      style={{ left: pos.x, top: pos.y, width: W, height: H }}
      onPointerDown={onPointerDown}
      onPointerMove={onPointerMove}
      onPointerUp={onPointerUp}
      onPointerCancel={onPointerUp}
    >
      <VideoView entry={entry} fit="contain" onVideo={setVideo} className="pointer-events-none" />
      <div className="absolute inset-x-0 top-0 flex items-center gap-1 bg-gradient-to-b from-black/70 to-transparent p-1.5 opacity-0 transition-opacity group-hover:opacity-100 focus-within:opacity-100">
        <span className="rounded bg-glitch-danger px-1.5 py-0.5 text-[10px] font-bold tracking-wide text-white">LIVE</span>
        <span className="min-w-0 flex-1 truncate text-xs font-medium text-white">{name ?? "…"}</span>
        <button
          type="button"
          aria-label={t("voice.video.backToChannel")}
          title={t("voice.video.backToChannel")}
          onClick={() => router.push(href)}
          className="inline-flex size-7 items-center justify-center rounded-md bg-black/60 text-white outline-none hover:bg-black/80 focus-visible:ring-2 focus-visible:ring-glitch-accent"
        >
          <ArrowUpLeft className="size-4" aria-hidden />
        </button>
        <button
          type="button"
          aria-label={t("voice.video.stopWatching")}
          title={t("voice.video.stopWatching")}
          onClick={() => watchScreen(null)}
          className="inline-flex size-7 items-center justify-center rounded-md bg-black/60 text-white outline-none hover:bg-black/80 focus-visible:ring-2 focus-visible:ring-glitch-accent"
        >
          <X className="size-4" aria-hidden />
        </button>
      </div>
      <VideoControls video={video} container={box} className="absolute right-1.5 bottom-1.5 opacity-0 transition-opacity group-hover:opacity-100" />
    </div>
  );
}
