"use client";

import { Maximize2, PictureInPicture2 } from "lucide-react";
import { useEffect, useRef, useState } from "react";

import { useT } from "@/i18n/provider";
import { getVideo, type VideoEntry, type VideoSource } from "@/lib/voice/controller";
import { cn } from "@/lib/utils";
import { useVoiceStore } from "@/stores/voice-store";

/** The current video track of one person and source (re-reads on registry changes). */
export function useVideoEntry(userId: string, source: VideoSource): VideoEntry | null {
  useVoiceStore((s) => s.videoVersion);
  return getVideo(userId, source);
}

/**
 * Renders one LiveKit video track. Attaching the element lets adaptiveStream
 * pick the layer for the element's size and pause the track while it is not
 * visible; detaching on unmount stops the decode.
 */
export function VideoView({
  entry,
  fit = "cover",
  className,
  onVideo,
}: {
  entry: VideoEntry;
  fit?: "cover" | "contain";
  className?: string;
  onVideo?: (el: HTMLVideoElement | null) => void;
}) {
  const ref = useRef<HTMLVideoElement>(null);
  useEffect(() => {
    const el = ref.current;
    if (!el) return;
    entry.track.attach(el);
    onVideo?.(el);
    return () => {
      entry.track.detach(el);
      onVideo?.(null);
    };
  }, [entry.track, onVideo]);
  const mirror = entry.local && entry.source === "camera";
  return (
    <video
      ref={ref}
      autoPlay
      playsInline
      muted
      className={cn(
        "size-full bg-black",
        fit === "cover" ? "object-cover" : "object-contain",
        mirror && "-scale-x-100",
        className,
      )}
    />
  );
}

/** Actual received resolution / fps (not the requested tier), sampled every 2s. */
function useActualQuality(video: HTMLVideoElement | null): string | null {
  const [label, setLabel] = useState<string | null>(null);
  useEffect(() => {
    if (!video) return;
    let frames = video.getVideoPlaybackQuality?.().totalVideoFrames ?? 0;
    let at = performance.now();
    const id = window.setInterval(() => {
      const q = video.getVideoPlaybackQuality?.();
      const now = performance.now();
      const fps = q ? Math.round(((q.totalVideoFrames - frames) * 1000) / (now - at)) : null;
      frames = q?.totalVideoFrames ?? 0;
      at = now;
      if (video.videoHeight > 0) setLabel(`${video.videoHeight}p${fps !== null ? ` · ${fps}fps` : ""}`);
    }, 2_000);
    return () => window.clearInterval(id);
  }, [video]);
  return label;
}

/** Fullscreen + Picture-in-Picture controls for a playing video (shown on hover). */
export function VideoControls({ video, container, className }: { video: HTMLVideoElement | null; container: HTMLElement | null; className?: string }) {
  const t = useT();
  const quality = useActualQuality(video);
  const pipSupported = typeof document !== "undefined" && "pictureInPictureEnabled" in document && document.pictureInPictureEnabled;
  return (
    <div className={cn("flex items-center gap-1", className)}>
      {quality ? (
        <span className="rounded bg-black/60 px-1.5 py-0.5 text-[10px] font-medium tabular-nums text-white/90">{quality}</span>
      ) : null}
      {video && pipSupported ? (
        <button
          type="button"
          aria-label={t("voice.video.pip")}
          title={t("voice.video.pip")}
          onClick={(e) => {
            e.stopPropagation();
            if (document.pictureInPictureElement === video) void document.exitPictureInPicture();
            else void video.requestPictureInPicture().catch(() => undefined);
          }}
          className="inline-flex size-7 items-center justify-center rounded-md bg-black/60 text-white outline-none hover:bg-black/80 focus-visible:ring-2 focus-visible:ring-glitch-accent"
        >
          <PictureInPicture2 className="size-4" aria-hidden />
        </button>
      ) : null}
      {container ? (
        <button
          type="button"
          aria-label={t("voice.video.fullscreen")}
          title={t("voice.video.fullscreen")}
          onClick={(e) => {
            e.stopPropagation();
            if (document.fullscreenElement) void document.exitFullscreen();
            else void container.requestFullscreen?.().catch(() => undefined);
          }}
          className="inline-flex size-7 items-center justify-center rounded-md bg-black/60 text-white outline-none hover:bg-black/80 focus-visible:ring-2 focus-visible:ring-glitch-accent"
        >
          <Maximize2 className="size-4" aria-hidden />
        </button>
      ) : null}
    </div>
  );
}
